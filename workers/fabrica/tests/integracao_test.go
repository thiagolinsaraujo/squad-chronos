//go:build integration

package tests

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"

	"squad-chronos/workers/fabrica/activities"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
	"squad-chronos/workers/fabrica/workflows"
)

const cliFalsa = `#!/bin/sh
p=$(cat)
case "$p" in
  *bmad-code-review*) printf '{"status":"approved","summary":"sem achados","findings":[]}' > "$CHRONOS_RESULTADO";;
  *bmad-build-auto*) echo feito >> api/feito.txt; printf '{"status":"done","summary":"ok"}' > "$CHRONOS_RESULTADO";;
esac
`

const perfilIntegracao = `versao: 1
projeto: loja
componentes:
  - id: api
    caminho: api
    ecossistema: go
    arquitetura: hexagonal
    comandos: {instalar: "true", formatar: "true", lint: "true", build: "true", testar: test -f feito.txt, seguranca: "true"}
politicas:
  branch_base: main
`

func sh(t *testing.T, dir, nome string, args ...string) {
	t.Helper()
	cmd := exec.Command(nome, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func gravar(t *testing.T, caminho, conteudo string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(caminho), 0o755))
	require.NoError(t, os.WriteFile(caminho, []byte(conteudo), 0o755))
}

// TestIntegracaoOnboardingEStory roda onboarding e uma story de verdade: servidor Temporal de teste,
// workers reais, Git real e gates reais. Só as CLIs de IA são substituídas por um script.
func TestIntegracaoOnboardingEStory(t *testing.T) {
	ctx, cancelar := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancelar()

	bin := t.TempDir()
	gravar(t, filepath.Join(bin, "claude"), cliFalsa)
	gravar(t, filepath.Join(bin, "codex"), cliFalsa)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	repo := filepath.Join(t.TempDir(), "loja")
	gravar(t, filepath.Join(repo, "api", "go.mod"), "module loja/api\n\ngo 1.22\n")
	gravar(t, filepath.Join(repo, domain.ArquivoSprintPadrao), "development_status:\n  epic-1: backlog\n  1-1-login: ready-for-dev\n")
	sh(t, repo, "git", "init", "-q", "-b", "main")
	sh(t, repo, "git", "add", "-A")
	sh(t, repo, "git", "commit", "-q", "-m", "inicial")

	var extras []string
	for _, a := range []string{domain.AtributoSquad, domain.AtributoPais, domain.AtributoProjeto, domain.AtributoComponente, domain.AtributoStory, domain.AtributoEtapa} {
		extras = append(extras, "--search-attribute", a+"=Keyword")
	}
	srv, err := testsuite.StartDevServer(ctx, testsuite.DevServerOptions{ExtraArgs: extras, LogLevel: "error"})
	require.NoError(t, err)
	defer srv.Stop()
	c := srv.Client()

	pacotes, err := filepath.Abs("../../../docs/ecossistemas")
	require.NoError(t, err)
	git := adapters.Git{Home: t.TempDir()}
	orq := worker.New(c, domain.FilaOrquestracao, worker.Options{})
	workflows.Registrar(orq)
	require.NoError(t, orq.Start())
	defer orq.Stop()
	for _, fila := range []string{domain.FilaClaude, domain.FilaCodex} {
		cli, _ := domain.CLIDaFila(fila)
		w := worker.New(c, fila, worker.Options{DisableWorkflowWorker: true})
		(&activities.Atividades{CLI: cli, Git: git, DirPacotes: pacotes}).Registrar(w)
		require.NoError(t, w.Start())
		defer w.Stop()
	}

	contexto := domain.Contexto{Squad: "chronos", Pais: "BR", Projeto: "loja", Repositorio: repo}
	opcoes := func(id string) client.StartWorkflowOptions {
		return client.StartWorkflowOptions{ID: id, TaskQueue: domain.FilaOrquestracao}
	}

	// Fase 0: o perfil só é gravado depois da confirmação humana.
	onb, err := c.ExecuteWorkflow(ctx, opcoes("onboarding-loja"), domain.WorkflowOnboarding, domain.EntradaOnboarding{Contexto: contexto, Integracao: domain.IntegracaoMerge})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		v, err := c.QueryWorkflow(ctx, onb.GetID(), "", domain.ConsultaEstado)
		var e domain.Estado
		return err == nil && v.Get(&e) == nil && e.Pendencia != nil && e.Pendencia.Proposta != ""
	}, time.Minute, 200*time.Millisecond)
	require.NoError(t, c.SignalWorkflow(ctx, onb.GetID(), "", domain.SinalDecidir, domain.Decisao{Acao: domain.AcaoAprovar, Conteudo: perfilIntegracao}))
	var resOnb domain.ResultadoOnboarding
	require.NoError(t, onb.Get(ctx, &resOnb))
	require.Equal(t, domain.EtapaConcluida, resOnb.Etapa)
	require.FileExists(t, filepath.Join(repo, ".chronos", "projeto.yaml"))

	// Story: implementação, gates, revisão por outra fila e fast-forward do branch base.
	st, err := c.ExecuteWorkflow(ctx, opcoes(domain.IDWorkflowStory("loja", "1-1-login")), domain.WorkflowStory,
		domain.EntradaStory{Contexto: contexto, Story: "1-1-login", ArquivoSprint: domain.ArquivoSprintPadrao, Integracao: domain.IntegracaoMerge})
	require.NoError(t, err)
	var res domain.ResultadoStory
	require.NoError(t, st.Get(ctx, &res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, 1, res.Iteracoes)
	require.FileExists(t, filepath.Join(repo, "api", "feito.txt"))
	sprint, err := os.ReadFile(filepath.Join(repo, domain.ArquivoSprintPadrao))
	require.NoError(t, err)
	require.Contains(t, string(sprint), "1-1-login: done")

	// O contrato do painel: a execução terminou com Etapa = concluida.
	desc, err := c.DescribeWorkflowExecution(ctx, st.GetID(), "")
	require.NoError(t, err)
	etapa := desc.WorkflowExecutionInfo.SearchAttributes.IndexedFields[domain.AtributoEtapa]
	require.Contains(t, string(etapa.GetData()), domain.EtapaConcluida)
}
