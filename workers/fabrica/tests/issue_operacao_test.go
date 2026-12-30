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

	"squad-chronos/workers/fabrica/domain"
)

func ambienteDeIssue(t *testing.T) (*testsuite.TestWorkflowEnvironment, *[]string) {
	env, prompts := ambiente(t), &[]string{}
	env.OnActivity(domain.AtividadeLerIssue, mock.Anything, mock.Anything).Return(domain.Issue{Numero: 7, Titulo: "Exportar CSV"}, nil)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillAnaliseIssue)).
		Return(func(_ context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
			require.True(t, in.SoLeitura)
			*prompts = append(*prompts, in.Prompt)
			return domain.ResultadoSkill{Status: domain.StatusConcluido, Analise: &domain.AnaliseIssue{Pontos: 5}}, nil
		})
	env.OnActivity(domain.AtividadeRedigirAnaliseIssue, mock.Anything, mock.Anything).
		Return(domain.SaidaRedigirAnalise{Texto: "rascunho", Analise: domain.AnaliseIssue{Pontos: 5}}, nil)
	return env, prompts
}

var entradaIssue = domain.EntradaAnaliseIssue{Contexto: contexto, Numero: 7}

func TestIssueSoComentaDepoisDaAprovacao(t *testing.T) {
	env, prompts := ambienteDeIssue(t)
	comentou := false
	env.OnActivity(domain.AtividadeComentarIssue, mock.Anything, mock.MatchedBy(func(in domain.EntradaComentarIssue) bool {
		return in.Numero == 7 && in.Texto == "editado"
	})).Return(func(context.Context, domain.EntradaComentarIssue) (domain.SaidaComentarIssue, error) {
		comentou = true
		return domain.SaidaComentarIssue{URL: "http://c"}, nil
	}).Once()
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoRetomar, Comentario: "considere o Excel"})
	env.RegisterDelayedCallback(func() {
		require.False(t, comentou)
		require.Equal(t, "rascunho", pendencia(t, env).Proposta)
	}, 90*time.Minute)
	decidir(env, 2*time.Hour, domain.Decisao{Acao: domain.AcaoAprovar, Conteudo: "editado"})
	env.ExecuteWorkflow(domain.WorkflowAnaliseIssue, entradaIssue)
	require.NoError(t, env.GetWorkflowError())
	var res domain.ResultadoAnaliseIssue
	require.NoError(t, env.GetWorkflowResult(&res))
	require.Equal(t, domain.EtapaConcluida, res.Etapa)
	require.Equal(t, "http://c", res.URLComentario)
	require.Equal(t, 5, res.Analise.Pontos)
	require.Len(t, *prompts, 2)
	require.Contains(t, (*prompts)[1], "considere o Excel")
	env.AssertExpectations(t)
}

func TestIssueDevolvidaNaoComenta(t *testing.T) {
	env, _ := ambienteDeIssue(t)
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoDevolver})
	env.ExecuteWorkflow(domain.WorkflowAnaliseIssue, entradaIssue)
	require.NoError(t, env.GetWorkflowError())
	env.AssertNotCalled(t, domain.AtividadeComentarIssue, mock.Anything, mock.Anything)
	env.AssertCalled(t, domain.AtividadeRemoverWorktree, mock.Anything, mock.Anything)
}

func TestOperacaoAvisaFazBackupEAnalisaLogs(t *testing.T) {
	env := ambiente(t)
	var recebidas [][]string
	env.OnActivity(domain.AtividadeNotificarPendencias, mock.Anything, mock.Anything).
		Return(func(_ context.Context, in domain.EntradaNotificar) (domain.SaidaNotificar, error) {
			recebidas = append(recebidas, in.Notificadas)
			return domain.SaidaNotificar{Notificadas: []string{"a"}, Enviadas: 1}, nil
		})
	backups, registros := 0, 0
	env.OnActivity(domain.AtividadeFazerBackup, mock.Anything, domain.EntradaBackup{Manter: 7}).
		Return(func(context.Context, domain.EntradaBackup) (domain.SaidaBackup, error) {
			backups++
			if backups == 1 {
				return domain.SaidaBackup{}, temporal.NewNonRetryableApplicationError("sem docker", domain.ErroCLIAusente, nil)
			}
			return domain.SaidaBackup{Arquivo: "b"}, nil
		})
	// A falha do backup vira aviso, só com o código.
	env.OnActivity(domain.AtividadeAvisar, mock.Anything, domain.EntradaAviso{Codigo: domain.EventoBackupFalhou}).Return(nil).Once()
	env.OnActivity(domain.AtividadeColetarLogs, mock.Anything, mock.Anything).
		Return(domain.ResumoLogs{Erros: 1, Grupos: []domain.GrupoDeLog{{Nivel: "erro", Vezes: 1, Exemplo: "falhou"}}}, nil)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, mock.MatchedBy(func(in domain.EntradaSkill) bool {
		return in.Skill == domain.SkillDiagnostico && in.SoLeitura && in.Worktree == "" && strings.Contains(in.Prompt, "falhou")
	})).Return(domain.ResultadoSkill{}, temporal.NewNonRetryableApplicationError("sem CLI", domain.ErroCLIAusente, nil))
	// Sem a IA, o relatório sai do mesmo jeito.
	env.OnActivity(domain.AtividadeRegistrarDiagnostico, mock.Anything, mock.Anything).
		Return(func(_ context.Context, in domain.EntradaDiagnostico) (domain.SaidaArquivo, error) {
			registros++
			require.Equal(t, 1, in.Resumo.Erros)
			return domain.SaidaArquivo{Arquivo: "r"}, nil
		})
	env.RegisterDelayedCallback(env.CancelWorkflow, 25*time.Hour)
	env.ExecuteWorkflow(domain.WorkflowOperacao, domain.EntradaOperacao{IntervaloMinutos: 60})
	var cancelado *temporal.CanceledError
	require.True(t, errors.As(env.GetWorkflowError(), &cancelado))
	require.Equal(t, 2, backups)
	require.Equal(t, 2, registros)
	require.Nil(t, recebidas[0])
	require.Equal(t, []string{"a"}, recebidas[1], "o que já foi avisado volta para a activity")
	env.AssertExpectations(t)
}

func TestOperacaoDesligaBackupELogs(t *testing.T) {
	env := ambiente(t)
	env.OnActivity(domain.AtividadeNotificarPendencias, mock.Anything, mock.Anything).
		Return(domain.SaidaNotificar{}, temporal.NewNonRetryableApplicationError("sem ops.env", domain.ErroSemTelegram, nil))
	env.RegisterDelayedCallback(env.CancelWorkflow, 10*time.Minute)
	env.ExecuteWorkflow(domain.WorkflowOperacao, domain.EntradaOperacao{BackupHoras: -1, LogsHoras: -1})
	require.Error(t, env.GetWorkflowError())
	env.AssertNotCalled(t, domain.AtividadeFazerBackup, mock.Anything, mock.Anything)
	env.AssertNotCalled(t, domain.AtividadeColetarLogs, mock.Anything, mock.Anything)
	v, err := env.QueryWorkflow(domain.ConsultaEstado)
	require.NoError(t, err)
	var e domain.Estado
	require.NoError(t, v.Get(&e))
	require.Len(t, e.Historico, 1, "a mesma falha entra uma vez só")
}
