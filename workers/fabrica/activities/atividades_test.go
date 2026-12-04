package activities

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

const perfilTeste = `versao: 1
projeto: loja
componentes:
  - id: api
    caminho: api
    ecossistema: go
    arquitetura: hexagonal
    comandos:
      instalar: "true"
      formatar: "true"
      lint: test ! -f quebra-lint
      build: "true"
      testar: test -f ok.txt
      seguranca: "true"
politicas:
  limite_iteracoes: 3
  branch_base: main
`

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func escrever(t *testing.T, raiz, rel, conteudo string) {
	t.Helper()
	p := filepath.Join(raiz, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(conteudo), 0o755); err != nil {
		t.Fatal(err)
	}
}

// ambiente cria um repositório de produto com perfil e um worker apontando para os pacotes do repositório da fábrica.
func ambiente(t *testing.T, comPerfil bool) (*Atividades, string) {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "loja")
	escrever(t, repo, "api/go.mod", "module loja/api\n\ngo 1.22\n")
	escrever(t, repo, "api/ok.txt", "ok\n")
	escrever(t, repo, "_bmad/config.toml", "")
	if comPerfil {
		escrever(t, repo, ".chronos/projeto.yaml", perfilTeste)
	}
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "inicial")
	pacotes, err := filepath.Abs("../../../docs/ecossistemas")
	if err != nil {
		t.Fatal(err)
	}
	return &Atividades{CLI: "claude", Git: adapters.Git{Home: t.TempDir()}, DirPacotes: pacotes}, repo
}

// cliFalsa põe no PATH um `claude` que executa o script dado.
func cliFalsa(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	escrever(t, dir, "claude", "#!/bin/sh\n"+script+"\n")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func worktree(t *testing.T, a *Atividades, repo, ramo string) domain.SaidaWorktree {
	t.Helper()
	wt, err := a.PrepararWorktree(context.Background(), domain.EntradaWorktree{Repositorio: repo, Projeto: "loja", Ramo: ramo, BranchBase: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return wt
}

func TestCicloDoWorktree(t *testing.T) {
	ctx := context.Background()
	a, repo := ambiente(t, true)
	wt := worktree(t, a, repo, "chronos/story-1")
	if wt.CommitBase != git(t, repo, "rev-parse", "main") {
		t.Errorf("commit base = %s", wt.CommitBase)
	}
	// Idempotente: a segunda chamada reencontra o mesmo worktree.
	if de := worktree(t, a, repo, "chronos/story-1"); de.Caminho != wt.Caminho {
		t.Errorf("caminho mudou: %s", de.Caminho)
	}

	escrever(t, wt.Caminho, "api/novo.go", "package api\n")
	escrever(t, wt.Caminho, ".chronos/tmp/resultado-x.json", "{}")
	pub, err := a.PublicarRamo(ctx, domain.EntradaPublicar{Worktree: wt.Caminho, Mensagem: "story 1"})
	if err != nil || !pub.Criou || pub.Publicado {
		t.Fatalf("pub = %+v, err = %v", pub, err)
	}
	if strings.Contains(git(t, wt.Caminho, "show", "--stat", "HEAD"), "resultado-x") {
		t.Error(".chronos/tmp não deveria entrar no commit")
	}
	if pub2, _ := a.PublicarRamo(ctx, domain.EntradaPublicar{Worktree: wt.Caminho, Mensagem: "nada"}); pub2.Criou {
		t.Error("sem mudanças não deveria criar commit")
	}

	// A base avança enquanto a story roda: o ramo precisa incorporar antes de integrar.
	escrever(t, repo, "README.md", "base andou\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "base")
	in := domain.EntradaIntegracao{Repositorio: repo, Projeto: "loja", Worktree: wt.Caminho, Ramo: wt.Ramo, BranchBase: "main", Modo: domain.IntegracaoMerge}
	at, err := a.AtualizarComBase(ctx, in)
	if err != nil || !at.Mudou || at.Conflito {
		t.Fatalf("at = %+v, err = %v", at, err)
	}
	if at2, _ := a.AtualizarComBase(ctx, in); at2.Mudou {
		t.Error("segunda atualização não deveria mudar nada")
	}
	integ, err := a.IntegrarWorktree(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if integ.Modo != domain.IntegracaoMerge || git(t, repo, "rev-parse", "main") != integ.Commit {
		t.Errorf("integ = %+v", integ)
	}
	if !existe(filepath.Join(repo, "api", "novo.go")) {
		t.Error("o fast-forward deveria atualizar a pasta em que main está aberto")
	}
	if err := a.RemoverWorktree(ctx, in); err != nil {
		t.Fatal(err)
	}
	if existe(wt.Caminho) || strings.Contains(git(t, repo, "branch"), "story-1") {
		t.Error("worktree e ramo integrado deveriam ter sido removidos")
	}
}

func TestConflitoComABaseNaoPerdeTrabalho(t *testing.T) {
	ctx := context.Background()
	a, repo := ambiente(t, true)
	wt := worktree(t, a, repo, "chronos/story-2")
	escrever(t, wt.Caminho, "api/ok.txt", "da story\n")
	a.PublicarRamo(ctx, domain.EntradaPublicar{Worktree: wt.Caminho, Mensagem: "story"})
	escrever(t, repo, "api/ok.txt", "da base\n")
	git(t, repo, "commit", "-q", "-am", "base")
	at, err := a.AtualizarComBase(ctx, domain.EntradaIntegracao{Worktree: wt.Caminho, BranchBase: "main"})
	if err != nil || !at.Conflito {
		t.Fatalf("at = %+v, err = %v", at, err)
	}
	if b, _ := os.ReadFile(filepath.Join(wt.Caminho, "api", "ok.txt")); string(b) != "da story\n" {
		t.Errorf("o merge em conflito deveria ter sido desfeito: %q", b)
	}
}

func TestExecutarSkill(t *testing.T) {
	ctx := context.Background()
	a, repo := ambiente(t, true)
	wt := worktree(t, a, repo, "chronos/story-3")

	t.Run("arquivo de resultado", func(t *testing.T) {
		cliFalsa(t, `cat > prompt.txt; echo novo > api/feito.txt
printf '{"status":"done","summary":"feito","spec_file":"specs/s.md","followup_review_recommended":true}' > "$CHRONOS_RESULTADO"`)
		r, err := a.ExecutarSkill(ctx, domain.EntradaSkill{Worktree: wt.Caminho, Skill: domain.SkillBuildAuto, Prompt: "/bmad-build-auto x → " + domain.MarcadorResultado})
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != domain.StatusConcluido || !r.RecomendaNovaRevisao || r.ArquivoSpec != "specs/s.md" || r.CLI != "claude" || r.Origem != "arquivo-resultado" {
			t.Errorf("r = %+v", r)
		}
		prompt, _ := os.ReadFile(filepath.Join(wt.Caminho, "prompt.txt"))
		if strings.Contains(string(prompt), domain.MarcadorResultado) || !strings.Contains(string(prompt), filepath.Join(".chronos", "tmp")) {
			t.Errorf("o marcador deveria virar o caminho do resultado: %s", prompt)
		}
		if achados, _ := filepath.Glob(filepath.Join(wt.Caminho, ".chronos", "tmp", "*.json")); len(achados) != 0 {
			t.Errorf("o arquivo de resultado deveria ser consumido: %v", achados)
		}
	})

	t.Run("status no spec da story", func(t *testing.T) {
		cliFalsa(t, `mkdir -p specs/stories; printf -- '---\nstatus: blocked\n---\n\n## Auto Run Result\n\nBlocking condition: intent gap\n' > specs/stories/7-x.md`)
		r, err := a.ExecutarSkill(ctx, domain.EntradaSkill{Worktree: wt.Caminho, Skill: domain.SkillBuildAuto, Prompt: "p", SpecEsperado: "specs/stories/7-*.md"})
		if err != nil {
			t.Fatal(err)
		}
		if r.Status != domain.StatusBloqueado || r.Motivo != "intent gap" || r.ArquivoSpec != "specs/stories/7-x.md" || r.Origem != "spec" {
			t.Errorf("r = %+v", r)
		}
		out, err := a.ReabrirStory(ctx, domain.EntradaStatusStory{Worktree: wt.Caminho, ArquivoSpec: "specs/stories/7-*.md"})
		if err != nil || !out.Alterado {
			t.Fatalf("reabrir: %+v, %v", out, err)
		}
	})

	t.Run("sem resultado", func(t *testing.T) {
		cliFalsa(t, `echo "not logged in" >&2; exit 1`)
		if _, err := a.ExecutarSkill(ctx, domain.EntradaSkill{Worktree: wt.Caminho, Skill: domain.SkillCodeReview, Prompt: "p"}); err == nil || !strings.Contains(err.Error(), "not logged in") {
			t.Errorf("falha da CLI deveria virar erro com a saída: %v", err)
		}
		cliFalsa(t, `exit 0`)
		r, err := a.ExecutarSkill(ctx, domain.EntradaSkill{Worktree: wt.Caminho, Skill: domain.SkillCodeReview, Prompt: "p"})
		if err != nil || r.Status != domain.StatusBloqueado {
			t.Errorf("revisão sem resultado deveria bloquear: %+v, %v", r, err)
		}
		r, err = a.ExecutarSkill(ctx, domain.EntradaSkill{Worktree: wt.Caminho, Skill: domain.SkillBuildAuto, Prompt: "correção"})
		if err != nil || r.Status != domain.StatusConcluido || r.Origem != "saida" {
			t.Errorf("correção sem spec segue para os gates: %+v, %v", r, err)
		}
	})

	t.Run("resultado de tentativa anterior", func(t *testing.T) {
		cliFalsa(t, `echo rodou > rodou.txt`)
		in := domain.EntradaSkill{Worktree: wt.Caminho, Skill: "bmad-prd", Prompt: "p2"}
		escrever(t, wt.Caminho, strings.TrimPrefix(arquivoResultado(ctx, in), wt.Caminho+string(filepath.Separator)), `{"status":"done"}`)
		r, err := a.ExecutarSkill(ctx, in)
		if err != nil || r.Status != domain.StatusConcluido {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
		if existe(filepath.Join(wt.Caminho, "rodou.txt")) {
			t.Error("com resultado já gravado, a CLI não deveria rodar de novo")
		}
		if !r.Reaproveitado || len(r.Consumo) != 0 {
			t.Errorf("reaproveitado sem consumo guardado vem marcado e sem consumo: %+v", r)
		}
	})

	t.Run("reaproveitado com consumo guardado", func(t *testing.T) {
		cliFalsa(t, `echo rodou > rodou2.txt`)
		in := domain.EntradaSkill{Worktree: wt.Caminho, Skill: "bmad-prd", Prompt: "p4"}
		arq := arquivoResultado(ctx, in)
		escrever(t, wt.Caminho, strings.TrimPrefix(arq, wt.Caminho+string(filepath.Separator)), `{"status":"done"}`)
		guardarConsumo(arq, []domain.ConsumoIA{{Modelo: "claude-opus-5-5", TokensSaida: 5}}, 2, 900)
		r, err := a.ExecutarSkill(ctx, in)
		if err != nil || !r.Reaproveitado || r.DuracaoSegundos != 900 || r.Turnos != 2 || len(r.Consumo) != 1 || r.Consumo[0].TokensSaida != 5 {
			t.Fatalf("r = %+v, err = %v", r, err)
		}
		if existe(arq + sufixoConsumo) {
			t.Error("o consumo guardado deve ser apagado depois de lido")
		}
	})

	t.Run("consumo da saída", func(t *testing.T) {
		cliFalsa(t, `printf '{"status":"done"}' > "$CHRONOS_RESULTADO"
printf '{"type":"result","num_turns":3,"modelUsage":{"claude-opus-5-5[1m]":{"inputTokens":12,"outputTokens":34,"cacheReadInputTokens":56,"cacheCreationInputTokens":78,"costUSD":0.25,"canonicalModel":"claude-opus-5-5"}}}'`)
		r, err := a.ExecutarSkill(ctx, domain.EntradaSkill{Worktree: wt.Caminho, Skill: "bmad-prd", Prompt: "p3 " + domain.MarcadorResultado})
		if err != nil {
			t.Fatal(err)
		}
		want := []domain.ConsumoIA{{Modelo: "claude-opus-5-5", TokensEntrada: 12, TokensSaida: 34, TokensCacheLeitura: 56, TokensCacheEscrita: 78, CustoUSD: 0.25}}
		if r.Turnos != 3 || len(r.Consumo) != 1 || r.Consumo[0] != want[0] {
			t.Errorf("consumo = %+v, turnos = %d", r.Consumo, r.Turnos)
		}
	})
}

func TestExecutarVerificacoes(t *testing.T) {
	ctx := context.Background()
	a, repo := ambiente(t, true)
	wt := worktree(t, a, repo, "chronos/story-4")
	escrever(t, wt.Caminho, "api/x.go", "package api\n")
	a.PublicarRamo(ctx, domain.EntradaPublicar{Worktree: wt.Caminho, Mensagem: "x"})

	v, err := a.ExecutarVerificacoes(ctx, domain.EntradaVerificacoes{Worktree: wt.Caminho, CommitBase: wt.CommitBase})
	if err != nil {
		t.Fatal(err)
	}
	if !v.Aprovado || len(v.Componentes) != 1 || v.Componentes[0] != "api" || len(v.Gates) != 6 {
		t.Fatalf("v = %+v", v)
	}

	escrever(t, wt.Caminho, "api/quebra-lint", "")
	v, err = a.ExecutarVerificacoes(ctx, domain.EntradaVerificacoes{Worktree: wt.Caminho, Componentes: []string{"api"}})
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, g := range v.Gates {
		status[g.Gate] = g.Status
	}
	if v.Aprovado || status["formatar"] != domain.GateOK || status["lint"] != domain.GateFalhou || status["build"] != domain.GatePulado || status["testar"] != domain.GatePulado {
		t.Errorf("status = %v", status)
	}
	if !strings.Contains(domain.ContextoGates(v), "gate `lint`") {
		t.Errorf("contexto de correção sem o gate: %s", domain.ContextoGates(v))
	}

	semPerfil, repo2 := ambiente(t, false)
	if _, err := semPerfil.ExecutarVerificacoes(ctx, domain.EntradaVerificacoes{Worktree: repo2}); err == nil || !strings.Contains(err.Error(), "onboarding") {
		t.Errorf("sem perfil deveria pedir o onboarding: %v", err)
	}
}

func TestOnboardingDetectaEGrava(t *testing.T) {
	ctx := context.Background()
	a, repo := ambiente(t, false)
	det, err := a.DetectarEcossistema(ctx, domain.EntradaRepositorio{Repositorio: repo, Projeto: "Loja Online"})
	if err != nil {
		t.Fatal(err)
	}
	if det.PerfilExistente || det.BranchBase != "main" || !strings.Contains(det.PerfilSugerido, "projeto: loja-online") || !strings.Contains(det.PerfilSugerido, "ecossistema: go") {
		t.Fatalf("det = %+v", det)
	}
	if _, err := a.CarregarPerfil(ctx, domain.EntradaRepositorio{Repositorio: repo, Projeto: "loja"}); err == nil {
		t.Error("sem perfil, CarregarPerfil deveria falhar")
	}

	wt := worktree(t, a, repo, "chronos/onboarding")
	ruim, err := a.GravarPerfil(ctx, domain.EntradaGravarPerfil{Worktree: wt.Caminho, Conteudo: "versao: 1\nprojeto: loja\ncomponentes:\n  - id: api\n    caminho: api\n    ecossistema: cobol\n    arquitetura: x\n"})
	if err != nil || ruim.Gravado || len(ruim.Problemas) == 0 || existe(filepath.Join(wt.Caminho, ".chronos", "projeto.yaml")) {
		t.Fatalf("perfil inválido não deveria gravar: %+v, %v", ruim, err)
	}
	escrever(t, wt.Caminho, "_bmad/custom/bmad-code-review.toml", "[workflow]\n# da equipe\n")
	bom, err := a.GravarPerfil(ctx, domain.EntradaGravarPerfil{Worktree: wt.Caminho, Conteudo: perfilTeste})
	if err != nil || !bom.Gravado {
		t.Fatalf("bom = %+v, err = %v", bom, err)
	}
	for _, f := range []string{".chronos/projeto.yaml", ".chronos/ecossistemas/go.md", "_bmad/custom/bmad-build-auto.toml", "_bmad/custom/bmad-architecture.toml"} {
		if !existe(filepath.Join(wt.Caminho, filepath.FromSlash(f))) {
			t.Errorf("faltou %s", f)
		}
	}
	auto, _ := os.ReadFile(filepath.Join(wt.Caminho, "_bmad", "custom", "bmad-build-auto.toml"))
	if !strings.Contains(string(auto), "CHRONOS_RESULTADO") || !strings.Contains(string(auto), "on_complete") {
		t.Errorf("override do build-auto sem on_complete:\n%s", auto)
	}
	if rev, _ := os.ReadFile(filepath.Join(wt.Caminho, "_bmad", "custom", "bmad-code-review.toml")); !strings.Contains(string(rev), "# da equipe") {
		t.Error("override escrito pela equipe não deveria ser sobrescrito")
	}
	// Idempotente: gravar de novo não altera nada.
	if de, _ := a.GravarPerfil(ctx, domain.EntradaGravarPerfil{Worktree: wt.Caminho, Conteudo: perfilTeste}); len(de.Arquivos) != 0 {
		t.Errorf("segunda gravação alterou %v", de.Arquivos)
	}

	in := domain.EntradaIntegracao{Repositorio: repo, Projeto: "loja", Worktree: wt.Caminho, Ramo: wt.Ramo, BranchBase: "main", Modo: domain.IntegracaoMerge}
	a.PublicarRamo(ctx, domain.EntradaPublicar{Worktree: wt.Caminho, Mensagem: "perfil"})
	if _, err := a.IntegrarWorktree(ctx, in); err != nil {
		t.Fatal(err)
	}
	resumo, err := a.CarregarPerfil(ctx, domain.EntradaRepositorio{Repositorio: repo, Projeto: "loja"})
	if err != nil || resumo.LimiteIteracoes != 3 || len(resumo.Componentes) != 1 {
		t.Fatalf("resumo = %+v, err = %v", resumo, err)
	}
}

func TestStoriesDoProduto(t *testing.T) {
	ctx := context.Background()
	a, repo := ambiente(t, true)
	escrever(t, repo, "specs/x/stories.yaml", "- id: \"1\"\n  title: A\n  description: a\n- id: \"2\"\n  title: B\n  description: b\n")
	escrever(t, repo, "specs/x/stories/1-a.md", "---\nstatus: done\n---\n")
	escrever(t, repo, domain.ArquivoSprintPadrao, "development_status:\n  epic-1: backlog\n  1-1-login: ready-for-dev\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "plano")

	sel, err := a.SelecionarProximaStory(ctx, domain.EntradaSelecao{Repositorio: repo, Projeto: "loja", BranchBase: "main", PastaSpec: "specs/x"})
	if err != nil || sel.Story.ID != "2" || sel.Story.PastaSpec != "specs/x" {
		t.Fatalf("sel = %+v, err = %v", sel, err)
	}
	sel, err = a.SelecionarProximaStory(ctx, domain.EntradaSelecao{Repositorio: repo, Projeto: "loja", BranchBase: "main"})
	if err != nil || sel.Story.ID != "1-1-login" || sel.Story.ArquivoSprint != domain.ArquivoSprintPadrao {
		t.Fatalf("sel = %+v, err = %v", sel, err)
	}

	wt := worktree(t, a, repo, "chronos/story-1-1-login")
	out, err := a.AtualizarStatusStory(ctx, domain.EntradaStatusStory{Worktree: wt.Caminho, ArquivoSprint: domain.ArquivoSprintPadrao, Chave: "1-1-login", Status: "done"})
	if err != nil || !out.Alterado {
		t.Fatalf("out = %+v, err = %v", out, err)
	}
	itens := []domain.ItemAdiado{{Resumo: "rota sem teste", Local: "api/x.go:1", Severidade: "medium"}}
	for i := 0; i < 2; i++ {
		if _, err := a.RegistrarAdiados(ctx, domain.EntradaAdiados{Worktree: wt.Caminho, Story: "1-1-login", Itens: itens}); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(wt.Caminho, filepath.FromSlash(domain.PastaImplementacao), "deferred-work.md"))
	if strings.Count(string(b), "rota sem teste") != 1 {
		t.Errorf("registro de adiados deveria ser idempotente:\n%s", b)
	}
}
