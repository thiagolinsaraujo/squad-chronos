package workflows

import (
	"strconv"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

// opOps: activities da operação. Uma falha espera a próxima volta do laço, então poucas tentativas bastam.
var opOps = workflow.ActivityOptions{
	TaskQueue:              domain.FilaOps,
	StartToCloseTimeout:    30 * time.Minute,
	ScheduleToCloseTimeout: time.Hour,
	HeartbeatTimeout:       2 * time.Minute,
	RetryPolicy: &temporal.RetryPolicy{
		InitialInterval: 10 * time.Second, BackoffCoefficient: 2, MaximumInterval: time.Minute,
		MaximumAttempts: 2, NonRetryableErrorTypes: naoRepetir,
	},
}

// OperacaoWorkflow cuida da instalação local: avisa no Telegram quem precisa decidir, faz backup e analisa os logs.
// Roda até ser cancelado e nunca decide nada pelas pessoas. Não publica o search attribute Etapa, porque não é
// uma entrega e ficaria para sempre no quadro (ADR 0011); a etapa aparece só na query `estado`.
func OperacaoWorkflow(ctx workflow.Context, in domain.EntradaOperacao) error {
	in = in.Completar()
	x := &execucao{ctx: ctx, estado: domain.Estado{Etapa: domain.EtapaOperacao}}
	if err := workflow.SetQueryHandler(ctx, domain.ConsultaEstado, func() (domain.Estado, error) { return x.estado, nil }); err != nil {
		return err
	}
	for {
		x.notificar(&in.Progresso)
		agora := workflow.Now(ctx)
		// A data é marcada antes do resultado: uma falha espera o próximo período em vez de repetir a cada minuto.
		if in.BackupHoras > 0 && agora.Sub(in.Progresso.UltimoBackup) >= time.Duration(in.BackupHoras)*time.Hour {
			in.Progresso.UltimoBackup = agora
			x.backup(in.ManterBackups)
		}
		if in.LogsHoras > 0 && agora.Sub(in.Progresso.UltimosLogs) >= time.Duration(in.LogsHoras)*time.Hour {
			in.Progresso.UltimosLogs = agora
			x.analisarLogs(in)
		}
		if err := workflow.Sleep(ctx, time.Duration(in.IntervaloMinutos)*time.Minute); err != nil {
			return err // cancelado
		}
		if workflow.GetInfo(ctx).GetContinueAsNewSuggested() {
			return workflow.NewContinueAsNewError(ctx, domain.WorkflowOperacao, in)
		}
	}
}

func (x *execucao) ops(nome string, entrada, saida any) error {
	return workflow.ExecuteActivity(workflow.WithActivityOptions(x.ctx, opOps), nome, entrada).Get(x.ctx, saida)
}

func (x *execucao) notificar(p *domain.ProgressoOperacao) {
	var out domain.SaidaNotificar
	err := x.ops(domain.AtividadeNotificarPendencias, domain.EntradaNotificar{Notificadas: p.Notificadas}, &out)
	if err != nil {
		if temporal.IsCanceledError(err) {
			return
		}
		out.Falha = err.Error()
	} else {
		p.Notificadas = out.Notificadas
	}
	if out.Enviadas > 0 {
		x.evento(domain.EventoNotificadas, strconv.Itoa(out.Enviadas))
	}
	// Só a mudança entra no histórico resumido: a mesma falha se repetiria a cada volta.
	if out.Falha != "" && out.Falha != p.TelegramFalha {
		x.evento(domain.EventoNotificacaoFalhou, out.Falha)
	}
	p.TelegramFalha = out.Falha
}

func (x *execucao) backup(manter int) {
	var out domain.SaidaBackup
	if err := x.ops(domain.AtividadeFazerBackup, domain.EntradaBackup{Manter: manter}, &out); err != nil {
		if !temporal.IsCanceledError(err) {
			x.evento(domain.EventoBackupFalhou, err.Error())
			x.avisar(domain.EventoBackupFalhou)
		}
		return
	}
	x.evento(domain.EventoBackupFeito, out.Arquivo)
}

// avisar manda ao Telegram um código de mensagem, sem o detalhe. Melhor esforço.
func (x *execucao) avisar(codigo string) {
	if err := x.ops(domain.AtividadeAvisar, domain.EntradaAviso{Codigo: codigo}, nil); err != nil && !temporal.IsCanceledError(err) {
		x.evento(domain.EventoNotificacaoFalhou, err.Error())
	}
}

func (x *execucao) analisarLogs(in domain.EntradaOperacao) {
	falhou := func(err error) {
		if !temporal.IsCanceledError(err) {
			x.evento(domain.EventoLogsFalharam, err.Error())
		}
	}
	var r domain.ResumoLogs
	if err := x.ops(domain.AtividadeColetarLogs, domain.EntradaLogs{Horas: in.LogsHoras}, &r); err != nil {
		falhou(err)
		return
	}
	diagnostico := ""
	if len(r.Grupos) > 0 {
		// A contagem já é útil sem a IA. O prazo total evita que uma fila sem worker trave a operação.
		op := opIA
		op.StartToCloseTimeout, op.ScheduleToCloseTimeout = 20*time.Minute, 30*time.Minute
		var s domain.ResultadoSkill
		err := x.chamar(op, in.FilaAnalise, domain.AtividadeExecutarSkill, domain.EntradaSkill{
			Skill: domain.SkillDiagnostico, SoLeitura: true, Prompt: domain.PromptDiagnostico(r),
		}, &s)
		x.medirIA(in.FilaAnalise, s, err)
		if err != nil {
			falhou(err)
		} else {
			diagnostico = s.Resumo
		}
	}
	var out domain.SaidaArquivo
	if err := x.ops(domain.AtividadeRegistrarDiagnostico, domain.EntradaDiagnostico{Resumo: r, Diagnostico: diagnostico}, &out); err != nil {
		falhou(err)
		return
	}
	x.evento(domain.EventoLogsAnalisados, out.Arquivo)
}
