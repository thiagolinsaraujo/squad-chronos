package tests

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

var (
	alvoNoAr = domain.SaidaPrepararAtaque{Aplicavel: true, Alvos: []string{"http://localhost:8080"},
		Arquivos: []string{"api/rotas.go"}, Componentes: []string{"api"}}
	falha = domain.Vulnerabilidade{Titulo: "IDOR em pedidos", Severidade: "high", Requisicoes: []string{"r1"}, StatusEsperado: 200, Contem: "outro cliente"}
)

func rodada(a domain.RodadaAtaque) domain.ResultadoSkill {
	return domain.ResultadoSkill{Status: domain.StatusConcluido, Ataque: &a}
}

type contagem struct{ implementacoes, ataques, derrubadas int }

// ambienteDeAtaque tem a superfície alterada, implementação, gates e revisão sempre bons, e conta o que importa.
// `semPadrao` dispensa a varredura (VarrerAlvos) ou a revisão (bmad-code-review) para o teste controlar.

func ambienteDeAtaque(t *testing.T, resposta string, respostaIA func(n int, prompt string) (domain.ResultadoSkill, error), semPadrao ...string) (*testsuite.TestWorkflowEnvironment, *contagem, *[]string) {
	n, prompts := &contagem{}, &[]string{}
	env := ambiente(t, domain.AtividadePrepararAtaque, domain.AtividadeDerrubarAmbiente)
	env.OnActivity(domain.AtividadePrepararAtaque, mock.Anything, mock.Anything).Return(alvoNoAr, nil).Maybe()
	env.OnActivity(domain.AtividadeDerrubarAmbiente, mock.Anything, mock.Anything).
		Return(func(context.Context, domain.EntradaAtaque) error { n.derrubadas++; return nil }).Maybe()
	if !slices.Contains(semPadrao, domain.AtividadeVarrerAlvos) {
		env.OnActivity(domain.AtividadeVarrerAlvos, mock.Anything, mock.Anything).Return(domain.SaidaVarredura{}, nil).Maybe()
	}
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil)
	if !slices.Contains(semPadrao, domain.SkillCodeReview) {
		env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Maybe()
	}
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).
		Return(func(_ context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
			n.implementacoes++
			*prompts = append(*prompts, in.Prompt)
			return feito, nil
		})
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillAtaque)).
		Return(func(_ context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
			require.True(t, in.SoLeitura, "o atacante lê respostas de terceiros: só pode rodar somente leitura")
			n.ataques++
			return respostaIA(n.ataques, in.Prompt)
		}).Maybe()
	env.OnActivity(domain.AtividadeDispararRequisicoes, mock.Anything, mock.Anything).
		Return(func(_ context.Context, in domain.EntradaDisparo) (domain.SaidaDisparo, error) {
			var out domain.SaidaDisparo
			for _, r := range in.Requisicoes {
				out.Respostas = append(out.Respostas, domain.RespostaAtaque{ID: r.ID, Status: 200, Corpo: resposta})
			}
			return out, nil
		}).Maybe()
	return env, n, prompts
}

// atacante propõe uma requisição e, ao ver a resposta, relata a falha.
func atacante(_ int, prompt string) (domain.ResultadoSkill, error) {
	if !strings.Contains(prompt, "untrusted-responses") {
		return rodada(domain.RodadaAtaque{Requisicoes: []domain.RequisicaoAtaque{{ID: "r1", Metodo: "GET", URL: "http://localhost:8080/pedidos/2"}}}), nil
	}
	return rodada(domain.RodadaAtaque{Vulnerabilidades: []domain.Vulnerabilidade{falha}}), nil
}

func opcoesPendentes(t *testing.T, env *testsuite.TestWorkflowEnvironment, motivo string, apos time.Duration, d domain.Decisao, opcoes ...string) {
	env.RegisterDelayedCallback(func() {
		p := pendencia(t, env)
		require.NotNil(t, p)
		require.Equal(t, motivo, p.Motivo)
		require.Equal(t, opcoes, p.Opcoes)
		env.SignalWorkflow(domain.SinalDecidir, d)
	}, apos)
}

func TestAtaqueLimpoIntegra(t *testing.T) {
	env, n, _ := ambienteDeAtaque(t, "ok", func(int, string) (domain.ResultadoSkill, error) { return rodada(domain.RodadaAtaque{}), nil })
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, contagem{implementacoes: 1, ataques: 1, derrubadas: 1}, *n)
	require.Equal(t, []string{domain.EtapaImplementacao, domain.EtapaVerificacao, domain.EtapaRevisao, domain.EtapaVerificacao,
		domain.EtapaIntegracao, domain.EtapaConcluida}, etapas(t, env))
}

// A falha confirmada volta com as requisições que a reproduzem; esgotadas as correções, não há `aprovar`.
func TestAtaqueConfirmadoCorrigeEParaNoLimiteSemAprovar(t *testing.T) {
	env, n, prompts := ambienteDeAtaque(t, "dados de outro cliente", atacante)
	opcoesPendentes(t, env, domain.MotivoAtaque, time.Hour, domain.Decisao{Acao: domain.AcaoDevolver}, domain.AcaoRetomar, domain.AcaoDevolver)
	in := entradaStory()
	in.LimiteIteracoes = 10
	env.ExecuteWorkflow(domain.WorkflowStory, in)
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaDevolvida, res.Etapa)
	require.Equal(t, domain.MotivoAtaque, res.Motivo)
	require.Equal(t, contagem{implementacoes: 3, ataques: 6, derrubadas: 3}, *n)
	require.Contains(t, (*prompts)[1], "IDOR em pedidos")
	require.Contains(t, (*prompts)[1], "http://localhost:8080/pedidos/2")
}

// No limite de iterações, a pessoa não consegue aprovar por cima de uma vulnerabilidade confirmada.
func TestAtaqueTiraAprovarDoLimiteDeIteracoes(t *testing.T) {
	env, _, _ := ambienteDeAtaque(t, "dados de outro cliente", atacante)
	opcoesPendentes(t, env, domain.MotivoLimite, time.Hour, domain.Decisao{Acao: domain.AcaoDevolver}, domain.AcaoRetomar, domain.AcaoDevolver)
	in := entradaStory()
	in.LimiteIteracoes = 1
	env.ExecuteWorkflow(domain.WorkflowStory, in)
	require.NoError(t, env.GetWorkflowError())
}

func TestAtaqueSemReproducaoViraAdiado(t *testing.T) {
	env, n, _ := ambienteDeAtaque(t, "acesso negado", atacante)
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoStory
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, 1, n.implementacoes)
	require.Len(t, res.Adiados, 1)
	require.Equal(t, "IDOR em pedidos", res.Adiados[0].Resumo)
}

// `aprovar` diante de uma revisão que não terminou ainda passa pelo ataque.
func TestAprovarARevisaoNaoPulaOAtaque(t *testing.T) {
	env, n, _ := ambienteDeAtaque(t, "ok", func(int, string) (domain.ResultadoSkill, error) { return rodada(domain.RodadaAtaque{}), nil }, domain.SkillCodeReview)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).
		Return(domain.ResultadoSkill{Status: domain.StatusBloqueado, Motivo: "x"}, nil).Once()
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoAprovar})
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, 1, n.ataques)
}

// Ataque que não termina não aprova: pausa sem `aprovar`, com o ambiente já derrubado, e retomar repete só o ataque.
func TestAtaqueQueFalhaPausaERepete(t *testing.T) {
	env, n, _ := ambienteDeAtaque(t, "ok", func(i int, _ string) (domain.ResultadoSkill, error) {
		if i == 1 {
			return domain.ResultadoSkill{}, temporal.NewNonRetryableApplicationError("sem login", domain.ErroCLIAusente, nil)
		}
		return rodada(domain.RodadaAtaque{}), nil
	})
	env.RegisterDelayedCallback(func() { require.Equal(t, 1, n.derrubadas) }, 30*time.Minute)
	opcoesPendentes(t, env, domain.MotivoAtaqueFalhou, time.Hour, domain.Decisao{Acao: domain.AcaoRetomar}, domain.AcaoRetomar, domain.AcaoDevolver)
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, contagem{implementacoes: 1, ataques: 2, derrubadas: 2}, *n)
}

func TestAtaqueQueFalhaComComentarioVoltaParaCorrecao(t *testing.T) {
	env, n, prompts := ambienteDeAtaque(t, "ok", func(i int, _ string) (domain.ResultadoSkill, error) {
		if i == 1 {
			return domain.ResultadoSkill{}, temporal.NewNonRetryableApplicationError("porta fechada", domain.ErroCLIAusente, nil)
		}
		return rodada(domain.RodadaAtaque{}), nil
	})
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoRetomar, Comentario: "a API não sobe sem a migração"})
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, 2, n.implementacoes)
	require.Contains(t, (*prompts)[1], "a API não sobe sem a migração")
	require.Contains(t, (*prompts)[1], "porta fechada")
}

func TestAtaqueCanceladoDerrubaOAmbiente(t *testing.T) {
	env, n, _ := ambienteDeAtaque(t, "ok", nil, domain.AtividadeVarrerAlvos)
	env.OnActivity(domain.AtividadeVarrerAlvos, mock.Anything, mock.Anything).After(time.Hour).Return(domain.SaidaVarredura{}, nil).Maybe()
	env.RegisterDelayedCallback(env.CancelWorkflow, 10*time.Minute)
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.Error(t, env.GetWorkflowError())
	require.Equal(t, 1, n.derrubadas)
}

// Execuções iniciadas antes do gate e do grafo seguem o caminho e os prompts antigos.
func TestStoryLegadaNaoAtacaNemUsaGrafo(t *testing.T) {
	env, n, _ := ambienteDeAtaque(t, "ok", nil)
	env.OnGetVersion("gate-ataque", workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.OnGetVersion("contexto-grafo", workflow.DefaultVersion, 1).Return(workflow.DefaultVersion)
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	require.Zero(t, n.ataques)
	env.AssertNotCalled(t, domain.AtividadeGerarGrafo, mock.Anything, mock.Anything)
	env.AssertNotCalled(t, domain.AtividadePrepararAtaque, mock.Anything, mock.Anything)
}

func TestGrafoEntraNoPromptESuaFalhaNaoPara(t *testing.T) {
	for nome, caso := range map[string]struct {
		saida domain.SaidaGrafo
		erro  error
	}{"com grafo": {domain.SaidaGrafo{Texto: "GRAFO-AQUI"}, nil}, "com erro": {domain.SaidaGrafo{}, errors.New("x")}} {
		t.Run(nome, func(t *testing.T) {
			env := ambiente(t, domain.AtividadeGerarGrafo)
			env.OnActivity(domain.AtividadeGerarGrafo, mock.Anything, mock.Anything).Return(caso.saida, caso.erro)
			env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil)
			env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.Anything).
				Return(func(_ context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
					require.Equal(t, caso.erro == nil, strings.Contains(in.Prompt, "GRAFO-AQUI"))
					return feito, nil
				})
			env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
			require.NoError(t, env.GetWorkflowError())
		})
	}
}
