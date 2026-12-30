package adapters

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// argsPadrao são as opções de execução não assistida de cada CLI (ADR 0006).
// As CLIs rodam com aprovação automática dentro do worktree da story: o isolamento
// vem do worktree e, em produção, do container ou da VM do worker.
// CHRONOS_ARGS_<CLI> substitui estas opções (ex.: CHRONOS_ARGS_CODEX="--sandbox read-only").
var argsPadrao = map[string][]string{
	"claude": {"--dangerously-skip-permissions"},
	"codex":  {"--sandbox", "workspace-write"},
	"gemini": {"--approval-mode", "yolo"},
}

// ComandoCLI monta a chamada não interativa de uma CLI de IA. O prompt vai pela entrada padrão
// quando a CLI aceita, para não esbarrar no limite de tamanho da linha de comando.
func ComandoCLI(cli, prompt string) (nome string, args []string, stdin string, err error) {
	extras := argsPadrao[cli]
	if v, ok := os.LookupEnv("CHRONOS_ARGS_" + strings.ToUpper(cli)); ok {
		extras = strings.Fields(v)
	}
	switch cli {
	case "claude":
		return "claude", append([]string{"-p", "--output-format", "json"}, extras...), prompt, nil
	case "codex":
		return "codex", append(append([]string{"exec", "--json"}, extras...), "-"), prompt, nil
	case "gemini":
		return "gemini", append([]string{"--output-format", "json", "--skip-trust"}, append(extras, "-p", prompt)...), "", nil
	}
	return "", nil, "", fmt.Errorf("CLI %q desconhecida", cli)
}

// Existe informa se um executável está no PATH.
func Existe(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

// ErroSemSoLeitura indica uma CLI sem modo somente leitura validado.
var ErroSemSoLeitura = errors.New("a CLI gemini não tem modo somente leitura validado: use uma fila ia-claude ou ia-codex")

// ComandoSoLeitura monta a chamada para prompts com conteúdo de terceiros: a CLI só lê a pasta atual.
// Não escreve, não roda comandos no Claude (no Codex, só na sandbox read-only, sem rede) e não carrega
// configuração nem servidores MCP do usuário. CHRONOS_ARGS_<CLI> não vale aqui: ela poderia reabrir o acesso.
func ComandoSoLeitura(cli, prompt string) (nome string, args []string, stdin string, err error) {
	switch cli {
	case "claude":
		return "claude", []string{"-p", "--output-format", "json", "--restricted", "--strict-mcp-config", "--tools=Read,Grep,Glob"}, prompt, nil
	case "codex":
		return "codex", []string{"exec", "--json", "--sandbox", "read-only", "--ignore-user-config", "--skip-git-repo-check", "-"}, prompt, nil
	case "gemini":
		return "", nil, "", ErroSemSoLeitura
	}
	return "", nil, "", fmt.Errorf("CLI %q desconhecida", cli)
}

// TextoFinal extrai a última mensagem do agente da saída JSON da CLI; "" se não houver.
func TextoFinal(cli, saida string) string {
	switch cli {
	case "claude":
		var texto string
		decodificarChave(saida, "result", &texto)
		return texto
	case "codex":
		linhas := strings.Split(saida, "\n")
		for i := len(linhas) - 1; i >= 0; i-- {
			var ev struct {
				Type string `json:"type"`
				Item struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"item"`
			}
			if strings.Contains(linhas[i], `"agent_message"`) && json.Unmarshal([]byte(strings.TrimSpace(linhas[i])), &ev) == nil &&
				ev.Type == "item.completed" && ev.Item.Type == "agent_message" {
				return ev.Item.Text
			}
		}
	}
	return ""
}
