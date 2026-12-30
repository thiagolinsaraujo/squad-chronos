package workflows

import (
	"math"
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

// OperacaoWorkflow cuida da instalação local: faz backup e analisa os logs, até ser cancelado. O painel mostra o
// resultado, lido da query `estado`. Não publica o search attribute Etapa, porque não é uma entrega e ficaria para
// sempre no quadro (ADR 0011).
func OperacaoWorkflow(ctx workflow.Context, in domain.EntradaOperacao) error {
	in = in.Completar()
	if in.BackupHoras < 0 && in.LogsHoras < 0 {
		return entradaInvalida("backup e logs desligados: não há o que operar")
	}
	p := &in.Progresso
	x := &execucao{ctx: ctx, estado: domain.Estado{Etapa: domain.EtapaOperacao, Operacao: p}}
	if err := workflow.SetQueryHandler(ctx, domain.ConsultaEstado, func() (domain.Estado, error) { return x.estado, nil }); err != nil {
		return err
	}
	for {
		// A data é marcada antes do resultado: uma falha espera o próximo período, e o painel a mostra até lá.
		if agora := workflow.Now(ctx); vencida(p.UltimoBackup, in.BackupHoras, agora) <= 0 {
			p.UltimoBackup = agora
			x.backup(p, in.ManterBackups)
		}
		if agora := workflow.Now(ctx); vencida(p.UltimosLogs, in.LogsHoras, agora) <= 0 {
			p.UltimosLogs = agora
			x.analisarLogs(p, in)
		}
		agora := workflow.Now(ctx)
		espera := max(time.Second, min(vencida(p.UltimoBackup, in.BackupHoras, agora), vencida(p.UltimosLogs, in.LogsHoras, agora)))
		if err := workflow.Sleep(ctx, espera); err != nil {
			return err // cancelado
		}
		if workflow.GetInfo(ctx).GetContinueAsNewSuggested() {
			return workflow.NewContinueAsNewError(ctx, domain.WorkflowOperacao, in)
		}
	}
}

// vencida devolve quanto falta para a próxima rodada; zero ou negativo é agora. Período negativo está desligado.
func vencida(ultima time.Time, horas int, agora time.Time) time.Duration {
	if horas < 0 {
		return math.MaxInt64
	}
	if ultima.IsZero() {
		return 0
	}
	return ultima.Add(time.Duration(horas) * time.Hour).Sub(agora)
}

func (x *execucao) ops(nome string, entrada, saida any) error {
	return workflow.ExecuteActivity(workflow.WithActivityOptions(x.ctx, opOps), nome, entrada).Get(x.ctx, saida)
}

func (x *execucao) backup(p *domain.ProgressoOperacao, manter int) {
	var out domain.SaidaBackup
	if err := x.ops(domain.AtividadeFazerBackup, domain.EntradaBackup{Manter: manter}, &out); err != nil {
		if !temporal.IsCanceledError(err) {
			x.evento(domain.EventoBackupFalhou, err.Error())
			p.FalhaBackup = err.Error()
		}
		return
	}
	p.ArquivoBackup, p.FalhaBackup = out.Arquivo, ""
	x.evento(domain.EventoBackupFeito, out.Arquivo)
}

func (x *execucao) analisarLogs(p *domain.ProgressoOperacao, in domain.EntradaOperacao) {
	falhou := func(err error) {
		if !temporal.IsCanceledError(err) {
			p.FalhaLogs = err.Error()
			x.evento(domain.EventoLogsFalharam, err.Error())
		}
	}
	var r domain.ResumoLogs
	if err := x.ops(domain.AtividadeColetarLogs, domain.EntradaLogs{Horas: in.LogsHoras}, &r); err != nil {
		falhou(err)
		return
	}
	p.Erros, p.Avisos, p.FalhaLogs = r.Erros, r.Avisos, ""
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
	p.Relatorio = out.Arquivo
	x.evento(domain.EventoLogsAnalisados, out.Arquivo)
}
