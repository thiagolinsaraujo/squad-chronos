package activities

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"

	"squad-chronos/comum/i18n"
	"squad-chronos/workers/fabrica/domain"
)

const componenteValido = `  - id: api
    caminho: api
    ecossistema: go
    arquitetura: hexagonal
    comandos:
      instalar: "echo rodou >> ../gates.log"
      formatar: "echo rodou >> ../gates.log"
      lint: "echo rodou >> ../gates.log"
      build: "echo rodou >> ../gates.log"
      testar: "echo rodou >> ../gates.log"
      seguranca: "echo rodou >> ../gates.log"
`

const componenteSemPacote = `  - id: web
    caminho: web
    ecossistema: nao-existe
    arquitetura: hexagonal
`

// verificar roda os gates reais de um perfil e diz se algum comando chegou a executar.
func verificar(t *testing.T, componentes, politicas string, pedidos ...string) (domain.SaidaVerificacoes, bool) {
	t.Helper()
	a, repo := ambiente(t, false)
	escrever(t, repo, ".chronos/projeto.yaml", "versao: 1\nprojeto: loja\ncomponentes:\n"+componentes+politicas)
	v, err := a.ExecutarVerificacoes(context.Background(), domain.EntradaVerificacoes{Worktree: repo, Componentes: pedidos})
	if err != nil {
		t.Fatalf("configuração incompleta é gate vermelho, não erro da activity: %v", err)
	}
	return v, existe(repo + "/gates.log")
}

func exigirReprovacao(t *testing.T, v domain.SaidaVerificacoes, executou bool, causa string) {
	t.Helper()
	if v.Aprovado {
		t.Errorf("deveria reprovar: %+v", v)
	}
	if executou {
		t.Error("não deveria executar gate com plano incompleto")
	}
	achou := false
	for _, g := range v.Gates {
		achou = achou || g.Status == domain.GateFalhou && g.Obrigatorio && strings.Contains(g.Saida, causa)
	}
	if !achou {
		t.Errorf("o problema %q deveria aparecer no resultado: %+v", causa, v.Gates)
	}
	if !strings.Contains(domain.ContextoGates(v), causa) {
		t.Errorf("o problema %q deveria chegar ao contexto de correção", causa)
	}
}

// Story 1.6 @AC-1 @SEC: plano incompleto.
func TestStory16AC1PlanoIncompletoReprova(t *testing.T) {
	casos := []struct {
		nome, componentes, causa string
		pedidos                  []string
	}{
		{"ecossistema inexistente", componenteSemPacote, "nao-existe", nil},
		{"componente inexistente", componenteValido, "fantasma", []string{"fantasma"}},
		{"nenhum componente", "  []\n", i18n.T("perfil.sem_componentes"), nil},
		{"um componente válido e outro não", componenteValido + componenteSemPacote, "nao-existe", nil},
		{"um componente pedido válido e outro não", componenteValido, "fantasma", []string{"api", "fantasma"}},
		{"componente válido pedido em perfil com outro inválido", componenteValido + componenteSemPacote, "nao-existe", []string{"api"}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			v, executou := verificar(t, c.componentes, "", c.pedidos...)
			exigirReprovacao(t, v, executou, c.causa)
		})
	}
}

// Story 1.6, mesma regra pelo lado das políticas: o plano também esvazia com gate desconhecido.
func TestStory16GateDesconhecidoReprova(t *testing.T) {
	for nome, lista := range map[string]string{"todos desconhecidos": "[segurnaca]", "um desconhecido": "[instalar, segurnaca]"} {
		t.Run(nome, func(t *testing.T) {
			v, executou := verificar(t, componenteValido, "politicas:\n  gates_obrigatorios: "+lista+"\n")
			exigirReprovacao(t, v, executou, "segurnaca")
		})
	}
}

// Story 1.6 @AC-2: plano completo.
func TestStory16AC2PlanoCompletoAprova(t *testing.T) {
	for nome, pedidos := range map[string][]string{"descoberto": nil, "pedido": {"api"}} {
		t.Run(nome, func(t *testing.T) {
			v, executou := verificar(t, componenteValido, "", pedidos...)
			if !v.Aprovado || len(v.Gates) != 6 || !executou {
				t.Fatalf("deveria aprovar com os seis gates executados: %+v", v)
			}
			for _, g := range v.Gates {
				if g.Status != domain.GateOK {
					t.Errorf("gate %s = %s", g.Gate, g.Status)
				}
			}
		})
	}
}

// Story 1.6 @AC-1: o resultado mostra todas as causas, em texto do catálogo, com a identificação do ADR 0006.
func TestStory16ResultadoMostraTodasAsCausas(t *testing.T) {
	outroSemPacote := strings.NewReplacer("web", "app", "nao-existe", "tambem-nao").Replace(componenteSemPacote)
	v, executou := verificar(t, componenteSemPacote+outroSemPacote, "", "web", "fantasma", "fantasma")
	exigirReprovacao(t, v, executou, "fantasma")
	if len(v.Gates) != 1 {
		t.Fatalf("esperava um resultado: %+v", v.Gates)
	}
	g := v.Gates[0]
	if g.Componente != "perfil" || g.Gate != "configuracao" || g.Comando != "" {
		t.Errorf("identificação fora do contrato: %+v", g)
	}
	esperado := []string{
		i18n.T("perfil.ecossistema_desconhecido", "web", "nao-existe"),
		i18n.T("perfil.ecossistema_desconhecido", "app", "tambem-nao"),
		i18n.T("fabrica.componente_inexistente", "fantasma"),
	}
	if g.Saida != strings.Join(esperado, "\n") {
		t.Errorf("saída = %q, esperado %q", g.Saida, esperado)
	}
	if strings.Join(v.Componentes, ",") != "web" {
		t.Errorf("só componente que existe no perfil vai ao search attribute: %v", v.Componentes)
	}
}

// Story 1.6 @AC-2: aviso do perfil (framework fora da lista) não é plano incompleto.
func TestStory16AC2AvisoNaoReprova(t *testing.T) {
	comAviso := strings.Replace(componenteValido, "    comandos:", "    framework: proprio\n    comandos:", 1)
	if v, executou := verificar(t, comAviso, ""); !v.Aprovado || !executou {
		t.Errorf("aviso não deveria reprovar: %+v", v)
	}
}

// Story 1.6 @AC-1: todo erro de validação do perfil recusa o plano, não só os do exemplo do Gherkin.
func TestStory16TodoErroDoPerfilReprova(t *testing.T) {
	troca := func(de, para string) string { return strings.Replace(componenteValido, de, para, 1) }
	casos := []struct{ nome, componentes, politicas, causa string }{
		{"obrigatório sem comando", componenteValido, "politicas:\n  gates_obrigatorios: [arquitetura]\n", i18n.T("perfil.gate_sem_comando", "api", "arquitetura")},
		{"opcional desconhecido", componenteValido, "politicas:\n  gates_opcionais: [xpto]\n", i18n.T("perfil.gate_desconhecido", "xpto")},
		{"id duplicado", componenteValido + troca("caminho: api", "caminho: web"), "", i18n.T("perfil.id_duplicado", "api")},
		{"id inválido", troca("id: api", "id: API"), "", i18n.T("perfil.id_invalido", "API")},
		{"sem id", troca("id: api", `id: ""`), "", i18n.T("perfil.componente_sem_id", 1)},
		{"caminho duplicado", componenteValido + troca("id: api", "id: outro"), "", i18n.T("perfil.caminho_duplicado", "api")},
		{"sem caminho", troca("caminho: api", `caminho: ""`), "", i18n.T("perfil.sem_caminho", "api")},
		{"sem arquitetura", troca("arquitetura: hexagonal", `arquitetura: ""`), "", i18n.T("perfil.sem_arquitetura", "api")},
		{"arquitetura não suportada", troca("arquitetura: hexagonal", "arquitetura: xpto"), "", "xpto"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			v, executou := verificar(t, c.componentes, c.politicas)
			exigirReprovacao(t, v, executou, c.causa)
		})
	}
	for nome, cabecalho := range map[string][2]string{
		"versão":  {"versao: 2\nprojeto: loja\n", i18n.T("perfil.versao", 2)},
		"projeto": {"versao: 1\n", i18n.T("perfil.projeto_vazio")},
	} {
		t.Run(nome, func(t *testing.T) {
			a, repo := ambiente(t, false)
			escrever(t, repo, ".chronos/projeto.yaml", cabecalho[0]+"componentes:\n"+componenteValido)
			v, err := a.ExecutarVerificacoes(context.Background(), domain.EntradaVerificacoes{Worktree: repo})
			if err != nil {
				t.Fatal(err)
			}
			exigirReprovacao(t, v, existe(repo+"/gates.log"), cabecalho[1])
		})
	}
}

// Story 1.6 @AC-1: caminho que não serve para rodar gate recusa o plano inteiro, antes do primeiro comando.
func TestStory16CaminhoInvalidoReprovaAntesDeExecutar(t *testing.T) {
	for _, caminho := range []string{"some", "api/ok.txt", "../fora", "..", "/tmp"} {
		t.Run(caminho, func(t *testing.T) {
			segundo := strings.NewReplacer("id: api", "id: web", "caminho: api", "caminho: "+caminho).Replace(componenteValido)
			v, executou := verificar(t, componenteValido+segundo, "", "api", "web")
			exigirReprovacao(t, v, executou, i18n.T("fabrica.caminho_invalido", "web", caminho))
			if strings.Join(v.Componentes, ",") != "api,web" {
				t.Errorf("componentes = %v", v.Componentes)
			}
		})
	}
}

// Componente fora do plano pode ainda não existir (greenfield).
func TestStory16AC2CaminhoForaDoPlanoNaoReprova(t *testing.T) {
	futuro := strings.NewReplacer("id: api", "id: web", "caminho: api", "caminho: ainda-nao-existe").Replace(componenteValido)
	if v, executou := verificar(t, componenteValido+futuro, "", "api"); !v.Aprovado || !executou {
		t.Errorf("componente fora do plano não deveria reprovar: %+v", v)
	}
}

// Story 1.6: YAML que não dá para ler continua sendo erro definitivo (ADR 0006), e nada executa.
func TestStory16YAMLIlegivelEErroDefinitivo(t *testing.T) {
	a, repo := ambiente(t, false)
	escrever(t, repo, ".chronos/projeto.yaml", "componentes: [\n")
	v, err := a.ExecutarVerificacoes(context.Background(), domain.EntradaVerificacoes{Worktree: repo})
	var app *temporal.ApplicationError
	if v.Aprovado || !errors.As(err, &app) || app.Type() != domain.ErroPerfilInvalido || !app.NonRetryable() {
		t.Errorf("v = %+v, err = %v", v, err)
	}
}

// Story 1.6: o resultado cabe no payload e no prompt, e diz quantas causas ficaram de fora.
func TestStory16CausasTemLimite(t *testing.T) {
	t.Run("muitas", func(t *testing.T) {
		var pedidos []string
		for i := range 600 {
			pedidos = append(pedidos, fmt.Sprintf("fantasma-%03d", i))
		}
		v, executou := verificar(t, componenteValido, "", pedidos...)
		exigirReprovacao(t, v, executou, "fantasma-000")
		linhas := strings.Split(v.Gates[0].Saida, "\n")
		if len(linhas) != 11 || !strings.Contains(linhas[9], "fantasma-009") || linhas[10] != i18n.T("fabrica.causas_omitidas", 590) {
			t.Errorf("saída = %q", linhas)
		}
		if !strings.Contains(domain.ContextoGates(v), "gate `configuracao`") {
			t.Error("o contexto perdeu o cabeçalho")
		}
	})
	t.Run("dez cabem sem omissão", func(t *testing.T) {
		v, _ := verificar(t, componenteValido, "", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
		if linhas := strings.Split(v.Gates[0].Saida, "\n"); len(linhas) != 10 || !strings.Contains(linhas[9], `"j"`) {
			t.Errorf("saída = %q", linhas)
		}
	})
	t.Run("uma enorme", func(t *testing.T) {
		v, _ := verificar(t, strings.Replace(componenteValido, "ecossistema: go", "ecossistema: "+strings.Repeat("z", 100000), 1), "")
		if s := v.Gates[0].Saida; len(s) != 300+len("…") || !strings.HasSuffix(s, "…") {
			t.Errorf("causa com %d bytes, esperado 300 e reticências", len(s))
		}
	})
	t.Run("uma no limite exato", func(t *testing.T) {
		id := strings.Repeat("z", 300-len(i18n.T("fabrica.componente_inexistente", "")))
		v, _ := verificar(t, componenteValido, "", id)
		if s := v.Gates[0].Saida; len(s) != 300 || strings.HasSuffix(s, "…") {
			t.Errorf("causa de 300 bytes não deveria ser cortada: %d", len(s))
		}
	})
	t.Run("uma omitida", func(t *testing.T) {
		v, _ := verificar(t, componenteValido, "", "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k")
		if !strings.HasSuffix(v.Gates[0].Saida, "\n"+i18n.T("fabrica.causas_omitidas", 1)) {
			t.Errorf("saída = %q", v.Gates[0].Saida)
		}
	})
}

// Story 1.6: pedido vazio aparece entre aspas, para a causa identificar o que veio.
func TestStory16PedidoVazioEIdentificado(t *testing.T) {
	v, executou := verificar(t, componenteValido, "", "")
	exigirReprovacao(t, v, executou, `""`)
}

// Story 1.6 @AC-1: o caminho é conferido também quando o componente pedido não é o primeiro do perfil.
func TestStory16CaminhoDoSegundoComponente(t *testing.T) {
	segundo := strings.NewReplacer("id: api", "id: web", "caminho: api", "caminho: some").Replace(componenteValido)
	v, executou := verificar(t, componenteValido+segundo, "", "web")
	exigirReprovacao(t, v, executou, i18n.T("fabrica.caminho_invalido", "web", "some"))
}

// A saída de um gate vermelho chega limpa (sem ANSI, progresso nem repetições) e cortada no limite.
func TestGateVermelhoGuardaSaidaLimpa(t *testing.T) {
	componente := `  - id: api
    caminho: api
    ecossistema: go
    arquitetura: hexagonal
    comandos:
      instalar: "printf 'baixando 10%%\\rbaixando 100%%\\n'; for i in $(seq 1 900); do echo 'warn: repetido'; done; printf '\\033[31mFAIL TestX\\033[0m\\n'; exit 1"
      formatar: "true"
      lint: "true"
      build: "true"
      testar: "true"
      seguranca: "true"
`
	v, _ := verificar(t, componente, "")
	var saida string
	for _, g := range v.Gates {
		if g.Gate == "instalar" {
			saida = g.Saida
		}
	}
	for _, esperado := range []string{"baixando 100%", "warn: repetido (repeated 900 times)", "FAIL TestX"} {
		if !strings.Contains(saida, esperado) {
			t.Errorf("a saída deveria conter %q: %q", esperado, saida)
		}
	}
	if strings.Contains(saida, "\x1b") || strings.Contains(saida, "\r") || strings.Contains(saida, "baixando 10%\n") {
		t.Errorf("a saída deveria vir limpa: %q", saida)
	}
	if len(saida) > limiteSaidaGate+len("…") {
		t.Errorf("saída com %d bytes, acima do limite de %d", len(saida), limiteSaidaGate)
	}
}

// Saída que continua grande depois da limpeza: o corte guarda o fim, onde fica o resumo da falha.
func TestGateVermelhoCortaASaidaLimpaNoLimite(t *testing.T) {
	componente := `  - id: api
    caminho: api
    ecossistema: go
    arquitetura: hexagonal
    comandos:
      instalar: "for i in $(seq 1 3000); do echo 'linha distinta '$i; done; echo 'FAIL TestX'; exit 1"
      formatar: "true"
      lint: "true"
      build: "true"
      testar: "true"
      seguranca: "true"
`
	v, _ := verificar(t, componente, "")
	var saida string
	for _, g := range v.Gates {
		if g.Gate == "instalar" {
			saida = g.Saida
		}
	}
	if !strings.HasPrefix(saida, "…") || !strings.HasSuffix(strings.TrimSpace(saida), "FAIL TestX") {
		t.Errorf("deveria começar com … e terminar no resumo da falha: %.80q … %.80q", saida, saida[max(len(saida)-80, 0):])
	}
	if len(saida) > limiteSaidaGate+len("…") {
		t.Errorf("saída com %d bytes, acima do limite de %d", len(saida), limiteSaidaGate)
	}
	if strings.HasPrefix(saida, "…inha") || strings.HasPrefix(saida, "…nha") {
		t.Errorf("a primeira linha cortada deveria ter saído: %.60q", saida)
	}
}

func TestSemLinhaCortada(t *testing.T) {
	if got := semLinhaCortada("…[0m resto\nlinha boa"); got != "…\nlinha boa" {
		t.Errorf("deveria tirar o pedaço de linha: %q", got)
	}
	if got := semLinhaCortada("inteira\nsegunda"); got != "inteira\nsegunda" {
		t.Errorf("saída sem corte não muda: %q", got)
	}
}
