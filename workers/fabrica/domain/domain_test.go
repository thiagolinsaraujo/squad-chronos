package domain

import (
	"strings"
	"testing"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/perfil"
)

func TestRoteamentoPadraoSegregaFuncoes(t *testing.T) {
	r := Roteamento{}.Completar()
	if err := r.Validar(); err != nil {
		t.Fatal(err)
	}
	if r.Implementacao != FilaClaude || r.Revisao == r.Implementacao {
		t.Fatalf("roteamento padrão inesperado: %+v", r)
	}
	// Implementação no Codex: a revisão padrão muda de CLI sozinha.
	if r := (Roteamento{Implementacao: FilaCodex}).Completar(); r.Revisao != FilaClaude {
		t.Errorf("revisão deveria ir para outra CLI, veio %s", r.Revisao)
	}
	mesma := Roteamento{Implementacao: FilaClaude, Revisao: "ia-claude-macos", Planejamento: FilaClaude}
	if mesma.Validar() == nil {
		t.Error("mesma CLI em implementação e revisão deveria ser recusada")
	}
	mesma.PermitirMesmaCLI = true
	if err := mesma.Validar(); err != nil {
		t.Errorf("permitirMesmaCli deveria liberar: %v", err)
	}
	if (Roteamento{Implementacao: "ia-cobol", Revisao: FilaCodex, Planejamento: FilaClaude}).Validar() == nil {
		t.Error("CLI desconhecida deveria ser recusada")
	}
}

func TestFilaEAmbiente(t *testing.T) {
	if got := Fila(FilaClaude, "macos"); got != "ia-claude-macos" {
		t.Errorf("Fila = %s", got)
	}
	if got := Fila("ia-claude-macos", "linux"); got != "ia-claude-macos" {
		t.Errorf("fila com ambiente não deveria mudar: %s", got)
	}
	if c, err := CLIDaFila("ia-gemini-macos"); err != nil || c != "gemini" {
		t.Errorf("CLIDaFila = %s, %v", c, err)
	}
	comps := []ComponentePerfil{{ID: "api"}, {ID: "ios", Ambiente: "macos"}, {ID: "win", Ambiente: "windows"}}
	if a, err := AmbienteDaStory(comps, []string{"api", "ios"}); err != nil || a != "macos" {
		t.Errorf("ambiente = %q, %v", a, err)
	}
	if _, err := AmbienteDaStory(comps, nil); err == nil {
		t.Error("ambientes diferentes na mesma story deveriam dar erro")
	}
	if _, err := AmbienteDaStory(comps, []string{"nao-existe"}); err == nil {
		t.Error("componente fora do perfil deveria dar erro")
	}
}

func TestLerResultado(t *testing.T) {
	r, err := LerResultado([]byte("```json\n{\"status\":\"approved\",\"summary\":\"ok\",\"findings\":[{\"category\":\"patch\",\"title\":\"nil check\",\"location\":\"a.go:3\"},{\"category\":\"defer\",\"title\":\"dívida antiga\"}]}\n```"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != StatusMudancas {
		t.Errorf("aprovado com achado patch deveria virar mudancas, veio %s", r.Status)
	}
	if ad := AdiadosDosAchados("1", r.Achados); len(ad) != 1 || ad[0].Resumo != "dívida antiga" {
		t.Errorf("adiados = %+v", ad)
	}
	// findings como lista de textos (bmad-sprint-planning) não quebra a leitura.
	if r, err := LerResultado([]byte(`{"status":"complete","findings":["a","b"]}`)); err != nil || r.Status != StatusConcluido || len(r.Achados) != 0 {
		t.Errorf("r = %+v, err = %v", r, err)
	}
	if _, err := LerResultado([]byte(`{"status":"talvez"}`)); err == nil {
		t.Error("status desconhecido deveria dar erro")
	}
}

const specBloqueado = "---\nstatus: blocked\nfollowup_review_recommended: false\ndeferred:\n  - summary: >-\n      Rota antiga sem teste\n    evidence: |-\n      handler.go não tem teste\n    severity: medium\n---\n\n# Story\n\n## Auto Run Result\n\nStatus: blocked\nBlocking condition: intent gap\n"

func TestLerSpecEReabrir(t *testing.T) {
	r, err := LerSpec("3", []byte(specBloqueado))
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != StatusBloqueado || r.Motivo != "intent gap" {
		t.Errorf("r = %+v", r)
	}
	if len(r.Adiados) != 1 || r.Adiados[0].Story != "3" || r.Adiados[0].Severidade != "medium" {
		t.Errorf("adiados = %+v", r.Adiados)
	}
	novo, mudou := ReabrirSpec([]byte(specBloqueado))
	if !mudou || StatusDoSpec(novo) != "draft" || !strings.Contains(string(novo), "Blocking condition: intent gap") {
		t.Errorf("reabrir falhou: %s", novo)
	}
	if _, mudou := ReabrirSpec(novo); mudou {
		t.Error("spec que não está bloqueado não deveria mudar")
	}
	if _, err := LerSpec("3", []byte("---\nstatus: in-progress\n---\n")); err == nil {
		t.Error("status não final deveria dar erro")
	}
}

const sprint = `# comentário preservado
development_status:
  epic-1: in-progress
  1-1-login: done
  1-2-conta: ready-for-dev  # próxima
  1-3-plano: backlog
  epic-1-retrospective: optional
`

func TestSelecaoNoSprint(t *testing.T) {
	out, err := ProximaDoSprint("s.yaml", []byte(sprint), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Encontrada || out.Story.ID != "1-2-conta" || out.Pendentes != 2 {
		t.Errorf("out = %+v", out)
	}
	out, _ = ProximaDoSprint("s.yaml", []byte(sprint), []string{"1-2-conta"})
	if out.Story.ID != "1-3-plano" {
		t.Errorf("ignorar não funcionou: %+v", out)
	}
	novo, mudou := AtualizarSprint([]byte(sprint), "1-2-conta", "done")
	if !mudou || !strings.Contains(string(novo), "  1-2-conta: done  # próxima") || !strings.Contains(string(novo), "# comentário preservado") {
		t.Errorf("atualização errada:\n%s", novo)
	}
	if _, mudou := AtualizarSprint(novo, "1-2-conta", "done"); mudou {
		t.Error("atualizar duas vezes não deveria mudar de novo")
	}
	if out, _ := ProximaDoSprint("s.yaml", novo, []string{"1-3-plano"}); out.Encontrada {
		t.Errorf("não deveria sobrar story: %+v", out)
	}
}

func TestSelecaoNoSpec(t *testing.T) {
	es, err := LerStories([]byte("- id: \"1\"\n  title: A\n  description: a\n- id: \"2\"\n  title: B\n  description: b\n  done_checkpoint: true\n  invoke_dev_with: use redis\n- id: \"3\"\n  title: C\n  description: c\n"))
	if err != nil {
		t.Fatal(err)
	}
	out := ProximaDoSpec("specs/x", es, map[string]string{"1": "done"}, nil)
	if out.Story.ID != "2" || !out.Story.PausarAoConcluir || out.Story.Instrucoes != "use redis" || out.Pendentes != 2 {
		t.Errorf("out = %+v", out)
	}
	// Story bloqueada para a fila: a seguinte não é despachada por cima dela.
	out = ProximaDoSpec("specs/x", es, map[string]string{"1": "done", "2": "blocked"}, nil)
	if out.Encontrada || len(out.Bloqueadas) != 1 || out.Bloqueadas[0] != "2" {
		t.Errorf("out = %+v", out)
	}
	if _, err := LerStories([]byte("- id: \"1\"\n- id: \"1\"\n")); err == nil {
		t.Error("id repetido deveria dar erro")
	}
}

func TestPlanoDeGatesEComponentesAfetados(t *testing.T) {
	pacotes, err := ecossistema.Carregar("../../../docs/ecossistemas")
	if err != nil {
		t.Fatal(err)
	}
	p := &perfil.Perfil{
		Versao: 1, Projeto: "loja",
		Componentes: []perfil.Componente{
			{ID: "api", Caminho: "services/api", Ecossistema: "go", Arquitetura: "hexagonal", Comandos: map[string]string{"lint": "make lint"}},
			{ID: "raiz", Caminho: ".", Ecossistema: "go", Arquitetura: "camadas"},
		},
		Politicas: perfil.Politicas{GatesOpcionais: []string{"testar_integracao"}},
	}
	plano := PlanoDeGates(p, pacotes, []string{"api"})
	var nomes []string
	for _, g := range plano {
		nomes = append(nomes, g.Gate)
		if g.Gate == "lint" && g.Comando != "make lint" {
			t.Errorf("comando do perfil deveria prevalecer: %s", g.Comando)
		}
		if g.Gate == "testar_integracao" && g.Obrigatorio {
			t.Error("testar_integracao é opcional")
		}
	}
	if got := strings.Join(nomes, ","); got != "instalar,formatar,lint,build,testar,testar_integracao,seguranca" {
		t.Errorf("gates = %s", got)
	}
	resumo := ResumirPerfil(p, pacotes)
	if resumo.LimiteIteracoes != LimiteIteracoesPadrao || resumo.BranchBase != "main" {
		t.Errorf("resumo = %+v", resumo)
	}
	if got := ComponentesAfetados(resumo.Componentes, []string{"services/api/main.go"}); len(got) != 1 || got[0] != "api" {
		t.Errorf("afetados = %v", got)
	}
	if got := ComponentesAfetados(resumo.Componentes, []string{"README.md", "services/api/x.go"}); strings.Join(got, ",") != "api,raiz" {
		t.Errorf("afetados = %v", got)
	}
}

func TestPacoteIOSExigeAmbienteMacOS(t *testing.T) {
	pacotes, err := ecossistema.Carregar("../../../docs/ecossistemas")
	if err != nil {
		t.Fatal(err)
	}
	ios, _ := ecossistema.PorID(pacotes, "mobile-ios")
	if ios.Ambiente != "macos" {
		t.Errorf("mobile-ios deveria declarar ambiente_worker: macos, veio %q", ios.Ambiente)
	}
}

func TestPrompts(t *testing.T) {
	e := EntradaStory{Story: "2", PastaSpec: "specs/x", Instrucoes: "use redis"}
	p := PromptImplementacao("claude", e, "", "")
	if !strings.HasPrefix(p, "/bmad-build-auto spec folder: specs/x\nstory id: 2") || !strings.Contains(p, "use redis") {
		t.Errorf("prompt = %q", p)
	}
	if strings.Contains(p, MarcadorResultado) {
		t.Error("o prompt do build-auto não leva rodapé: o resultado sai pelo on_complete")
	}
	if got := SpecEsperado(e); got != "specs/x/stories/2-*.md" {
		t.Errorf("SpecEsperado = %s", got)
	}
	rev := PromptRevisao("codex", e, "specs/x/stories/2-a.md", "abc123", "")
	if !strings.Contains(rev, ".agents/skills/bmad-code-review/SKILL.md") || !strings.Contains(rev, MarcadorResultado) || !strings.Contains(rev, "abc123") {
		t.Errorf("revisão = %q", rev)
	}
	if got := Cauda("ação", 3); got != "…ão" {
		t.Errorf("Cauda cortou no meio de um caractere: %q", got)
	}
}

func TestValorDeRotulo(t *testing.T) {
	for in, want := range map[string]string{"api": "api", "API": "api", "web-app_1": "web-app_1", "a b": "outro", "../x": "outro", "": "outro"} {
		if got := ValorDeRotulo(in); got != want {
			t.Errorf("ValorDeRotulo(%q) = %q, quero %q", in, got, want)
		}
	}
}
