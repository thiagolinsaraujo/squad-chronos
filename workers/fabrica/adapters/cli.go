package adapters

import (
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
