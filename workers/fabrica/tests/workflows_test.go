// Package tests reúne os testes de workflow (ambiente de teste do SDK, com activities simuladas),
// de replay e de integração da fábrica (docs/temporal/guia-temporal.md, seção 6).
package tests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/activities"
	"squad-chronos/workers/fabrica/domain"
	"squad-chronos/workers/fabrica/workflows"
)

var (
	contexto = domain.Contexto{Squad: "chronos", Pais: "BR", Projeto: "loja", Repositorio: "/repos/loja"}
	perfil   = domain.ResumoPerfil{Projeto: "loja", Componentes: []domain.ComponentePerfil{{ID: "api", Caminho: "api"}}, LimiteIteracoes: 2, BranchBase: "main"}
	wt       = domain.SaidaWorktree{Caminho: "/wt/story-1", Ramo: "chronos/story-1", BranchBase: "main", CommitBase: "abc"}
	verde    = domain.SaidaVerificacoes{Aprovado: true, Componentes: []string{"api"}}
	vermelho = domain.SaidaVerificacoes{Componentes: []string{"api"}, Gates: []domain.ResultadoGate{
		{Componente: "api", Gate: "testar", Comando: "go test ./...", Obrigatorio: true, Status: domain.GateFalhou, Saida: "FAIL TestX"},
	}}
	feito    = domain.ResultadoSkill{Status: domain.StatusConcluido, ArquivoSpec: "specs/x/stories/1-a.md"}
	aprovada = domain.ResultadoSkill{Status: domain.StatusConcluido, Resumo: "sem achados"}
)

// ambiente registra workflows e activities reais (pelos nomes do contrato) e simula as de Git e arquivo.
func ambiente(t *testing.T, semPadrao ...string) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	return ambienteDaSuite(t, &testsuite.WorkflowTestSuite{}, semPadrao...)
}

// ambienteDaSuite é o ambiente() sobre uma suite já configurada (por exemplo, com handler de métricas).
func ambienteDaSuite(t *testing.T, suite *testsuite.WorkflowTestSuite, semPadrao ...string) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	env := suite.NewTestWorkflowEnvironment()
	workflows.Registrar(env)
	(&activities.Atividades{}).Registrar(env)
	// Respostas padrão das activities de Git e arquivo; um teste pode dispensar as que quer controlar.
	padrao := func(nome string, retorno ...any) {
		for _, s := range semPadrao {
			if s == nome {
				return
			}
		}
		env.OnActivity(nome, mock.Anything, mock.Anything).Return(retorno...).Maybe()
	}
	padrao(domain.AtividadeCarregarPerfil, perfil, nil)
	padrao(domain.AtividadePrepararWorktree, wt, nil)
	padrao(domain.AtividadePublicarRamo, domain.SaidaPublicar{Commit: "c1"}, nil)
	padrao(domain.AtividadeAtualizarStatusStory, domain.SaidaArquivo{}, nil)
	padrao(domain.AtividadeRegistrarAdiados, domain.SaidaArquivo{}, nil)
	padrao(domain.AtividadeReabrirStory, domain.SaidaArquivo{Alterado: true}, nil)
	padrao(domain.AtividadeAtualizarComBase, domain.SaidaAtualizacao{Commit: "c1"}, nil)
	padrao(domain.AtividadeIntegrarWorktree, domain.SaidaIntegracao{Modo: domain.IntegracaoMerge, Commit: "c9"}, nil)
	padrao(domain.AtividadeRemoverWorktree, nil)
	return env
}

func skill(nome string) any {
	return mock.MatchedBy(func(in domain.EntradaSkill) bool { return in.Skill == nome })
}

// etapas devolve a sequência de etapas pela query `estado`, sem repetições consecutivas.
func etapas(t *testing.T, env *testsuite.TestWorkflowEnvironment) []string {
	t.Helper()
	v, err := env.QueryWorkflow(domain.ConsultaEstado)
	require.NoError(t, err)
	var e domain.Estado
	require.NoError(t, v.Get(&e))
	var out []string
	for _, h := range e.Historico {
		if len(out) == 0 || out[len(out)-1] != h.Etapa {
			out = append(out, h.Etapa)
		}
	}
	return out
}

func decidir(env *testsuite.TestWorkflowEnvironment, apos time.Duration, d domain.Decisao) {
	env.RegisterDelayedCallback(func() { env.SignalWorkflow(domain.SinalDecidir, d) }, apos)
}

func entradaStory() domain.EntradaStory {
	return domain.EntradaStory{Contexto: contexto, Story: "1", PastaSpec: "specs/x", Integracao: domain.IntegracaoMerge}
}

func TestStoryCaminhoFeliz(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, 1, res.Iteracoes)
	require.Equal(t, "c9", res.Commit)
	require.Equal(t, []string{
		domain.EtapaImplementacao, domain.EtapaVerificacao, domain.EtapaRevisao, domain.EtapaIntegracao, domain.EtapaConcluida,
	}, etapas(t, env))
	env.AssertExpectations(t)
}

func TestStoryGateVermelhoVoltaParaImplementacaoComASaida(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.Contains(in.Prompt, "spec folder: specs/x")
	})).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(vermelho, nil).Once()
	// A correção recebe a saída do gate e o spec da story como contexto.
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.Contains(in.Prompt, "FAIL TestX") && strings.Contains(in.Prompt, "specs/x/stories/1-a.md") && in.SpecEsperado == ""
	})).Return(domain.ResultadoSkill{Status: domain.StatusConcluido, Origem: "saida"}, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, 2, res.Iteracoes)
	env.AssertExpectations(t)
}

// cincoGatesVermelhos tem saídas cheias: juntas, passam do orçamento do contexto de correção.
func cincoGatesVermelhos() domain.SaidaVerificacoes {
	v := domain.SaidaVerificacoes{Componentes: []string{"api"}}
	for _, g := range []string{"formatar", "lint", "tipos", "build", "testar"} {
		v.Gates = append(v.Gates, domain.ResultadoGate{Componente: "api", Gate: g, Comando: "make " + g, Obrigatorio: true,
			Status: domain.GateFalhou, Saida: strings.Repeat("x", 4000) + "\nerro-de-" + g})
	}
	return v
}

// correcaoComGates roda uma story com cinco gates vermelhos e devolve o prompt da correção.
func correcaoComGates(t *testing.T, versao workflow.Version) string {
	env := ambiente(t)
	env.OnGetVersion("contexto-gates-por-gate", workflow.DefaultVersion, 1).Return(versao)
	var prompt string
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.Contains(in.Prompt, "spec folder: specs/x")
	})).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(cincoGatesVermelhos(), nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.HasPrefix(in.Prompt, "/bmad-build-auto Fix story")
	})).Return(func(_ context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
		prompt = in.Prompt
		return domain.ResultadoSkill{Status: domain.StatusConcluido, Origem: "saida"}, nil
	}).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	env.AssertExpectations(t)
	return prompt
}

// Versão nova: com vários gates vermelhos, a correção recebe o cabeçalho e todos os gates.
func TestStoryCorrecaoRecebeTodosOsGatesVermelhos(t *testing.T) {
	prompt := correcaoComGates(t, 1)
	_, contexto, ok := strings.Cut(prompt, "Quality gates that failed")
	require.True(t, ok, "o cabeçalho dos gates deveria estar no prompt")
	require.LessOrEqual(t, len("Quality gates that failed")+len(contexto), 12000+5*len("…"), "o contexto dos gates passou do orçamento")
	for _, g := range []string{"formatar", "lint", "tipos", "build", "testar"} {
		require.Contains(t, prompt, "erro-de-"+g, "o gate %s deveria chegar à correção", g)
	}
}

// Execuções iniciadas antes da versão seguem com o resumo antigo, para o replay produzir o mesmo prompt.
func TestStoryCorrecaoLegadaMantemOResumoAntigo(t *testing.T) {
	prompt := correcaoComGates(t, workflow.DefaultVersion)
	require.NotContains(t, prompt, "Quality gates that failed")
	require.NotContains(t, prompt, "erro-de-formatar")
	require.Contains(t, prompt, "gate `testar`")
}

// Story 1.6: a recusa do plano segue o caminho de gate vermelho e não chega à revisão nem à integração.
func TestStoryPlanoRecusadoNaoChegaARevisao(t *testing.T) {
	env := ambiente(t)
	recusa := domain.SaidaVerificacoes{Gates: []domain.ResultadoGate{{
		Componente: domain.ComponenteDoPerfil, Gate: domain.GateConfiguracao, Obrigatorio: true,
		Status: domain.GateFalhou, Saida: "causa do plano",
	}}}
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(recusa, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && !strings.Contains(in.Prompt, "causa do plano")
	})).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.Contains(in.Prompt, "causa do plano")
	})).Return(feito, nil).Once()
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoDevolver})

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaDevolvida, res.Etapa)
	require.NotContains(t, etapas(t, env), domain.EtapaRevisao)
	require.NotContains(t, etapas(t, env), domain.EtapaIntegracao)
	env.AssertExpectations(t)
}

func TestStoryNoLimiteEsperaDecisaoERetoma(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(vermelho, nil).Times(2)
	// Depois de retomar, a orientação da pessoa chega ao prompt.
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.Contains(in.Prompt, "use o cliente Redis existente")
	})).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()

	env.RegisterDelayedCallback(func() {
		v, err := env.QueryWorkflow(domain.ConsultaEstado)
		require.NoError(t, err)
		var e domain.Estado
		require.NoError(t, v.Get(&e))
		require.Equal(t, domain.EtapaAguardandoHumano, e.Etapa)
		require.NotNil(t, e.Pendencia)
		require.Equal(t, domain.MotivoLimite, e.Pendencia.Motivo)
		require.Contains(t, e.Pendencia.Detalhe, "FAIL TestX")
		// Uma ação fora das opções é ignorada; a válida destrava.
		env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: "talvez"})
		env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: domain.AcaoRetomar, Comentario: "use o cliente Redis existente"})
	}, time.Hour)

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, 3, res.Iteracoes)
	require.Contains(t, etapas(t, env), domain.EtapaAguardandoHumano)
	env.AssertExpectations(t)
}

func TestStoryBloqueadaPodeSerDevolvida(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).
		Return(domain.ResultadoSkill{Status: domain.StatusBloqueado, Motivo: "intent gap"}, nil).Once()
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoDevolver})

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaDevolvida, res.Etapa)
	require.Equal(t, "intent gap", res.Motivo)
	es := etapas(t, env)
	require.Equal(t, domain.EtapaDevolvida, es[len(es)-1])
	env.AssertNotCalled(t, domain.AtividadeIntegrarWorktree, mock.Anything, mock.Anything)
}

func TestStoryRevisaoPedeMudancasEAdiaTrabalho(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(domain.ResultadoSkill{
		Status: domain.StatusMudancas, Achados: []domain.Achado{
			{Categoria: "patch", Titulo: "falta checar nil", Local: "api/x.go:10"},
			{Categoria: "defer", Titulo: "dívida antiga no handler"},
		},
	}, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillBuildAuto && strings.Contains(in.Prompt, "falta checar nil") && !strings.Contains(in.Prompt, "dívida antiga")
	})).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Len(t, res.Adiados, 1)
	require.Equal(t, "dívida antiga no handler", res.Adiados[0].Resumo)
	env.AssertExpectations(t)
}

func TestStoryReverificaQuandoABaseAvanca(t *testing.T) {
	env := ambiente(t, domain.AtividadeAtualizarComBase)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()
	// Dois ciclos de gates: antes da revisão e depois de incorporar a base. A revisão não se repete.
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Times(2)
	env.OnActivity(domain.AtividadeAtualizarComBase, mock.Anything, mock.Anything).Return(domain.SaidaAtualizacao{Mudou: true}, nil).Once()
	env.OnActivity(domain.AtividadeAtualizarComBase, mock.Anything, mock.Anything).Return(domain.SaidaAtualizacao{}, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	env.AssertExpectations(t)
}

func TestStoryFalhaSemPerfilETrocaDeRoteamento(t *testing.T) {
	t.Run("sem perfil falha com etapa falhou", func(t *testing.T) {
		env := ambiente(t, domain.AtividadeCarregarPerfil)
		env.OnActivity(domain.AtividadeCarregarPerfil, mock.Anything, mock.Anything).
			Return(domain.ResumoPerfil{}, temporal.NewNonRetryableApplicationError("rode o onboarding", domain.ErroPerfilAusente, nil))
		env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
		err := env.GetWorkflowError()
		require.Error(t, err)
		var app *temporal.ApplicationError
		require.True(t, errors.As(err, &app))
		require.Equal(t, domain.ErroPerfilAusente, app.Type())
		es := etapas(t, env)
		require.Equal(t, domain.EtapaFalhou, es[len(es)-1])
	})
	t.Run("mesma CLI na revisão é recusada", func(t *testing.T) {
		env := ambiente(t)
		in := entradaStory()
		in.Roteamento = domain.Roteamento{Implementacao: domain.FilaClaude, Revisao: domain.FilaClaude}
		env.ExecuteWorkflow(domain.WorkflowStory, in)
		require.ErrorContains(t, env.GetWorkflowError(), "mesma CLI")
	})
	t.Run("alterarRoteamento vale no passo seguinte", func(t *testing.T) {
		env := ambiente(t)
		env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).
			Return(domain.ResultadoSkill{Status: domain.StatusBloqueado, Motivo: "x"}, nil).Once()
		env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Once()
		env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
		// A revisão vai para o Gemini: o prompt usa o formato das CLIs sem slash command.
		env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
			return in.Skill == domain.SkillCodeReview && strings.HasPrefix(in.Prompt, "Run the `bmad-code-review` skill")
		})).Return(aprovada, nil).Once()
		env.RegisterDelayedCallback(func() {
			env.SignalWorkflow(domain.SinalAlterarRoteamento, domain.Roteamento{Revisao: "ia-cobol"})
			env.SignalWorkflow(domain.SinalAlterarRoteamento, domain.Roteamento{Revisao: domain.FilaGemini})
			env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: domain.AcaoRetomar})
		}, time.Hour)
		env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
		require.NoError(t, env.GetWorkflowError())
		v, _ := env.QueryWorkflow(domain.ConsultaEstado)
		var e domain.Estado
		require.NoError(t, v.Get(&e))
		require.Equal(t, domain.FilaGemini, e.Roteamento.Revisao)
		env.AssertExpectations(t)
	})
}

func TestSprintDespachaAsStoriesEmOrdem(t *testing.T) {
	env := ambiente(t)
	proxima := func(id string, ignorar int) {
		env.OnActivity(domain.AtividadeSelecionarProximaStory, mock.Anything, mock.MatchedBy(func(in domain.EntradaSelecao) bool {
			return len(in.Ignorar) == ignorar && in.BranchBase == "main"
		})).Return(domain.SaidaSelecao{Encontrada: id != "", Story: domain.StorySelecionada{ID: id, PastaSpec: "specs/x", PausarAoConcluir: id == "2"}}, nil).Once()
	}
	proxima("1", 0)
	proxima("2", 1)
	proxima("", 2)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(domain.ResultadoSkill{
		Status: domain.StatusConcluido, Adiados: []domain.ItemAdiado{{Resumo: "dívida"}},
	}, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Times(2)
	// Primeira pausa: checkpoint da story 2. Segunda: triagem do trabalho adiado.
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoAprovar})
	decidir(env, 2*time.Hour, domain.Decisao{Acao: domain.AcaoAprovar})

	env.ExecuteWorkflow(domain.WorkflowSprint, domain.EntradaSprint{Contexto: contexto, PastaSpec: "specs/x", Integracao: domain.IntegracaoMerge})
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoSprint
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, []string{"1", "2"}, res.Concluidas)
	require.Len(t, res.Adiados, 2)
	env.AssertExpectations(t)
}

func TestOnboardingSoGravaDepoisDaConfirmacao(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeDetectarEcossistema, mock.Anything, mock.Anything).
		Return(domain.SaidaDeteccao{PerfilSugerido: "versao: 1\n", BranchBase: "main"}, nil).Once()
	env.OnActivity(domain.AtividadeGravarPerfil, mock.Anything, mock.MatchedBy(func(in domain.EntradaGravarPerfil) bool {
		return in.Conteudo == "versao: 1\n"
	})).Return(domain.SaidaGravarPerfil{Problemas: []domain.Problema{{Erro: true, Mensagem: "sem componentes"}}}, nil).Once()
	env.OnActivity(domain.AtividadeGravarPerfil, mock.Anything, mock.MatchedBy(func(in domain.EntradaGravarPerfil) bool {
		return in.Conteudo == "perfil corrigido"
	})).Return(domain.SaidaGravarPerfil{Gravado: true, Arquivos: []string{".chronos/projeto.yaml"}}, nil).Once()

	env.RegisterDelayedCallback(func() {
		v, _ := env.QueryWorkflow(domain.ConsultaEstado)
		var e domain.Estado
		require.NoError(t, v.Get(&e))
		require.Equal(t, "versao: 1\n", e.Pendencia.Proposta)
		env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: domain.AcaoAprovar})
	}, time.Hour)
	env.RegisterDelayedCallback(func() {
		v, _ := env.QueryWorkflow(domain.ConsultaEstado)
		var e domain.Estado
		require.NoError(t, v.Get(&e))
		require.Equal(t, domain.MotivoPerfilInvalido, e.Pendencia.Motivo)
		require.Contains(t, e.Pendencia.Detalhe, "sem componentes")
		env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: domain.AcaoAprovar, Conteudo: "perfil corrigido"})
	}, 2*time.Hour)

	env.ExecuteWorkflow(domain.WorkflowOnboarding, domain.EntradaOnboarding{Contexto: contexto, Integracao: domain.IntegracaoMerge})
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoOnboarding
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, []string{domain.EtapaOnboarding, domain.EtapaAguardandoHumano, domain.EtapaOnboarding, domain.EtapaAguardandoHumano,
		domain.EtapaOnboarding, domain.EtapaIntegracao, domain.EtapaConcluida}, etapas(t, env))
	env.AssertExpectations(t)
}

func TestPlanejamentoRefazComOsAjustesPedidos(t *testing.T) {
	env := ambiente(t)
	passos := []domain.PassoPlanejamento{
		{Etapa: domain.EtapaAnalise, Skill: "bmad-product-brief"},
		{Etapa: domain.EtapaSolucao, Skill: "bmad-sprint-planning", SemAprovacao: true},
	}
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == "bmad-product-brief" && strings.Contains(in.Prompt, "loja de móveis") && !strings.Contains(in.Prompt, "inclua B2B")
	})).Return(domain.ResultadoSkill{Status: domain.StatusConcluido, Resumo: "brief v1"}, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == "bmad-product-brief" && strings.Contains(in.Prompt, "inclua B2B")
	})).Return(domain.ResultadoSkill{Status: domain.StatusConcluido, Resumo: "brief v2"}, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill("bmad-sprint-planning")).Return(aprovada, nil).Once()
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoRetomar, Comentario: "inclua B2B"})
	decidir(env, 2*time.Hour, domain.Decisao{Acao: domain.AcaoAprovar})

	env.ExecuteWorkflow(domain.WorkflowPlanejamento, domain.EntradaPlanejamento{Contexto: contexto, Briefing: "loja de móveis", Passos: passos, Integracao: domain.IntegracaoMerge})
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoPlanejamento
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, []string{"bmad-product-brief", "bmad-sprint-planning"}, res.Concluidos)
	require.Equal(t, []string{domain.EtapaAnalise, domain.EtapaAguardandoHumano, domain.EtapaAnalise, domain.EtapaAguardandoHumano,
		domain.EtapaSolucao, domain.EtapaIntegracao, domain.EtapaConcluida}, etapas(t, env))
	env.AssertExpectations(t)
}
