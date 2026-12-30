// Package workflows orquestra o fluxo da fábrica (ADR 0003, ADR 0006).
//
// Código determinístico: nada de I/O, relógio do sistema, aleatórios, goroutines ou iteração sobre mapas.
// Tempo vem de workflow.Now, concorrência de workflow.Go, e todo efeito colateral está em activities.
// Nenhuma decisão depende da linguagem do produto (ADR 0004): o que varia chega pelo perfil.
package workflows

import (
	"errors"
	"slices"
	"strings"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

// Registro é o que um worker (ou o ambiente de teste do SDK) oferece para publicar workflows.
type Registro interface {
	RegisterWorkflowWithOptions(w interface{}, options workflow.RegisterOptions)
}

// Registrar publica os workflows com os nomes do contrato (ADR 0006, ADR 0011).
func Registrar(w Registro) {
	w.RegisterWorkflowWithOptions(StoryWorkflow, workflow.RegisterOptions{Name: domain.WorkflowStory})
	w.RegisterWorkflowWithOptions(SprintWorkflow, workflow.RegisterOptions{Name: domain.WorkflowSprint})
	w.RegisterWorkflowWithOptions(OnboardingProjetoWorkflow, workflow.RegisterOptions{Name: domain.WorkflowOnboarding})
	w.RegisterWorkflowWithOptions(PlanejamentoWorkflow, workflow.RegisterOptions{Name: domain.WorkflowPlanejamento})
	w.RegisterWorkflowWithOptions(AnaliseIssueWorkflow, workflow.RegisterOptions{Name: domain.WorkflowAnaliseIssue})
	w.RegisterWorkflowWithOptions(OperacaoWorkflow, workflow.RegisterOptions{Name: domain.WorkflowOperacao})
}

var (
	chaveSquad      = temporal.NewSearchAttributeKeyKeyword(domain.AtributoSquad)
	chavePais       = temporal.NewSearchAttributeKeyKeyword(domain.AtributoPais)
	chaveProjeto    = temporal.NewSearchAttributeKeyKeyword(domain.AtributoProjeto)
	chaveComponente = temporal.NewSearchAttributeKeyKeyword(domain.AtributoComponente)
	chaveStory      = temporal.NewSearchAttributeKeyKeyword(domain.AtributoStory)
	chaveEtapa      = temporal.NewSearchAttributeKeyKeyword(domain.AtributoEtapa)
)

// Erros que não adianta repetir: a entrada ou o ambiente precisam mudar.
var naoRepetir = []string{
	domain.ErroEntradaInvalida, domain.ErroPerfilAusente, domain.ErroPerfilInvalido,
	domain.ErroConflito, domain.ErroCLIAusente, domain.ErroRepositorio,
	domain.ErroAmbienteAtaque, domain.ErroSemTelegram,
}

var (
	// opCurta: Git, perfil e arquivos. Rápidas e idempotentes.
	opCurta = workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: 5 * time.Second, BackoffCoefficient: 2, MaximumInterval: time.Minute,
			MaximumAttempts: 3, NonRetryableErrorTypes: naoRepetir,
		},
	}
	// opIA: uma CLI de IA trabalhando por dezenas de minutos. Não é idempotente: poucas tentativas (ADR 0003).
	opIA = workflow.ActivityOptions{
		StartToCloseTimeout: 3 * time.Hour,
		HeartbeatTimeout:    2 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: 30 * time.Second, BackoffCoefficient: 2, MaximumInterval: 5 * time.Minute,
			MaximumAttempts: 2, NonRetryableErrorTypes: naoRepetir,
		},
	}
	// opGates: build e testes do produto. Idempotentes, mas longos.
	opGates = workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Hour,
		HeartbeatTimeout:    2 * time.Minute,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval: 10 * time.Second, BackoffCoefficient: 2, MaximumInterval: time.Minute,
			MaximumAttempts: 2, NonRetryableErrorTypes: naoRepetir,
		},
	}
)

const maximoEventos = 40

// execucao guarda o estado comum a todo workflow da fábrica: etapa, pendência humana, roteamento e histórico resumido.
type execucao struct {
	ctx    workflow.Context
	estado domain.Estado
	// etapaDesde marca a entrada na etapa atual, para a métrica de duração. Fica fora do estado para não mudar a query.
	etapaDesde time.Time
}

// iniciar registra a query `estado`, passa a ouvir `alterarRoteamento` e publica os search attributes fixos.
func iniciar(ctx workflow.Context, c domain.Contexto, story string, rot domain.Roteamento) (*execucao, error) {
	x := &execucao{ctx: ctx, estado: domain.Estado{Roteamento: rot.Completar()}}
	if err := workflow.SetQueryHandler(ctx, domain.ConsultaEstado, func() (domain.Estado, error) { return x.estado, nil }); err != nil {
		return nil, err
	}
	workflow.Go(ctx, func(ctx workflow.Context) {
		canal := workflow.GetSignalChannel(ctx, domain.SinalAlterarRoteamento)
		for {
			var novo domain.Roteamento
			if !canal.Receive(ctx, &novo) {
				return
			}
			candidato := x.estado.Roteamento.Aplicar(novo)
			if err := candidato.Validar(); err != nil {
				x.evento(domain.EventoRoteamentoRecusado, err.Error())
				continue
			}
			x.estado.Roteamento = candidato
			x.evento(domain.EventoRoteamentoAlterado, candidato.Implementacao+" / "+candidato.Revisao+" / "+candidato.Planejamento)
		}
	})

	var attrs []temporal.SearchAttributeUpdate
	for _, par := range []struct {
		chave temporal.SearchAttributeKeyKeyword
		valor string
	}{{chaveSquad, c.Squad}, {chavePais, c.Pais}, {chaveProjeto, c.Projeto}, {chaveStory, story}} {
		if par.valor != "" {
			attrs = append(attrs, par.chave.ValueSet(par.valor))
		}
	}
	if len(attrs) > 0 {
		if err := workflow.UpsertTypedSearchAttributes(ctx, attrs...); err != nil {
			return nil, err
		}
	}
	if c.Projeto == "" || c.Repositorio == "" {
		return x, entradaInvalida("projeto e repositorio são obrigatórios")
	}
	if err := x.estado.Roteamento.Validar(); err != nil {
		return x, entradaInvalida(err.Error())
	}
	return x, nil
}

func entradaInvalida(msg string) error {
	return temporal.NewNonRetryableApplicationError(msg, domain.ErroEntradaInvalida, nil)
}

// etapa publica a transição no search attribute Etapa (contrato do painel, ADR 0005) e no histórico resumido.
// `codigo` é um código de mensagem de domain/mensagens.go.
func (x *execucao) etapa(etapa, codigo string, detalhe ...string) {
	if x.estado.Etapa != etapa {
		x.medirTransicao(x.estado.Etapa, etapa)
		x.estado.Etapa = etapa
		// O upsert só falha por erro de programação (tipo errado); não há o que tratar aqui.
		_ = workflow.UpsertTypedSearchAttributes(x.ctx, chaveEtapa.ValueSet(etapa))
	}
	x.evento(codigo, strings.Join(detalhe, " "))
}

// componentes publica os componentes afetados pela story.
func (x *execucao) componentes(ids []string) {
	if len(ids) > 0 {
		_ = workflow.UpsertTypedSearchAttributes(x.ctx, chaveComponente.ValueSet(strings.Join(ids, ",")))
	}
}

func (x *execucao) evento(codigo, detalhe string) {
	if codigo == "" {
		return
	}
	resumo := codigo
	workflow.GetLogger(x.ctx).Info(resumo, "etapa", x.estado.Etapa, "detalhe", detalhe)
	x.estado.Historico = append(x.estado.Historico, domain.Evento{
		Quando: workflow.Now(x.ctx).UTC().Format(time.RFC3339), Etapa: x.estado.Etapa,
		Resumo: resumo, Detalhe: domain.Cauda(detalhe, 600),
	})
	if n := len(x.estado.Historico); n > maximoEventos {
		x.estado.Historico = slices.Delete(x.estado.Historico, 0, n-maximoEventos)
	}
}

// aguardar pausa o workflow até uma pessoa enviar o signal `decidir` com uma das opções da pendência.
// Decisões enviadas antes da pausa são descartadas: valem só as tomadas diante desta pendência.
func (x *execucao) aguardar(p domain.Pendencia) (domain.Decisao, error) {
	canal := workflow.GetSignalChannel(x.ctx, domain.SinalDecidir)
	var velha domain.Decisao
	for canal.ReceiveAsync(&velha) {
	}
	p.Detalhe = domain.Cauda(p.Detalhe, 4000)
	x.estado.Pendencia = &p
	desde := x.medirPendencia(p.Motivo)
	x.etapa(domain.EtapaAguardandoHumano, domain.EventoAguardando, p.Motivo)
	defer func() { x.estado.Pendencia = nil }()

	for {
		var d domain.Decisao
		recebeu := false
		sel := workflow.NewSelector(x.ctx)
		sel.AddReceive(canal, func(c workflow.ReceiveChannel, _ bool) { recebeu = c.ReceiveAsync(&d) })
		sel.AddReceive(x.ctx.Done(), func(workflow.ReceiveChannel, bool) {})
		sel.Select(x.ctx)
		if err := x.ctx.Err(); err != nil {
			x.medirEspera(p.Motivo, desde) // a espera encerrada sem decisão também conta, e costuma ser a mais longa
			return d, err
		}
		if !recebeu {
			continue
		}
		d.Acao = strings.ToLower(strings.TrimSpace(d.Acao))
		if slices.Contains(p.Opcoes, d.Acao) {
			x.medirDecisao(p.Motivo, d.Acao, desde)
			x.evento(domain.EventoDecisao, strings.TrimSpace(d.Acao+" "+d.Autor+" "+d.Comentario))
			return d, nil
		}
		x.evento(domain.EventoDecisaoIgnorada, d.Acao+" ∉ "+strings.Join(p.Opcoes, ", "))
	}
}

// chamar executa uma activity pelo nome do contrato, na fila indicada.
func (x *execucao) chamar(op workflow.ActivityOptions, fila, nome string, entrada, saida any) error {
	op.TaskQueue = fila
	return workflow.ExecuteActivity(workflow.WithActivityOptions(x.ctx, op), nome, entrada).Get(x.ctx, saida)
}

// encerrar publica a etapa final. Em erro, usa um contexto desligado do cancelamento para o painel não ficar desatualizado.
func (x *execucao) encerrar(etapa, codigo, detalhe string, err error) {
	if err != nil {
		etapa, codigo, detalhe = domain.EtapaFalhou, domain.EventoFalhou, err.Error()
		if temporal.IsCanceledError(err) || errors.Is(err, workflow.ErrCanceled) {
			etapa = domain.EtapaDevolvida
		}
		ctx, _ := workflow.NewDisconnectedContext(x.ctx)
		x.ctx = ctx
	}
	x.etapa(etapa, codigo, detalhe)
	x.medirEncerramento(etapa)
}

// cli devolve a CLI de uma fila já validada.
func cli(fila string) string {
	c, _ := domain.CLIDaFila(fila)
	return c
}

// trabalho reúne o que as etapas de Git precisam saber de um ramo em andamento.
type trabalho struct {
	x          *execucao
	contexto   domain.Contexto
	ramo       string
	base       string
	integracao string
	wt         domain.SaidaWorktree
}

// preparar cria ou reencontra o worktree na fila indicada (cada worker tem o próprio disco).
func (t *trabalho) preparar(fila string) error {
	err := t.x.chamar(opCurta, fila, domain.AtividadePrepararWorktree,
		domain.EntradaWorktree{Repositorio: t.contexto.Repositorio, Projeto: t.contexto.Projeto, Ramo: t.ramo, BranchBase: t.base}, &t.wt)
	if err == nil {
		t.x.estado.Ramo, t.x.estado.Worktree = t.wt.Ramo, t.wt.Caminho
	}
	return err
}

func (t *trabalho) publicar(fila, mensagem string) (domain.SaidaPublicar, error) {
	var out domain.SaidaPublicar
	err := t.x.chamar(opCurta, fila, domain.AtividadePublicarRamo, domain.EntradaPublicar{Worktree: t.wt.Caminho, Mensagem: mensagem}, &out)
	return out, err
}

func (t *trabalho) entradaIntegracao(titulo, corpo string) domain.EntradaIntegracao {
	return domain.EntradaIntegracao{
		Repositorio: t.contexto.Repositorio, Projeto: t.contexto.Projeto, Worktree: t.wt.Caminho,
		Ramo: t.ramo, BranchBase: t.base, Modo: t.integracao, Titulo: titulo, Corpo: corpo,
	}
}

// entregar atualiza o ramo com a base e integra. Devolve `reverificar` quando a base trouxe commits novos
// e quem chamou precisa rodar os gates de novo antes de entregar.
func (t *trabalho) entregar(fila, titulo, corpo string, reverificar bool) (out domain.SaidaIntegracao, precisaVerificar, devolvido bool, err error) {
	x := t.x
	for {
		var at domain.SaidaAtualizacao
		if err = x.chamar(opCurta, fila, domain.AtividadeAtualizarComBase, t.entradaIntegracao(titulo, corpo), &at); err != nil {
			return out, false, false, err
		}
		if at.Conflito {
			d, errD := x.aguardar(domain.Pendencia{
				Motivo:  domain.MotivoConflito,
				Detalhe: t.wt.Caminho + "\n" + at.Detalhe,
				Opcoes:  []string{domain.AcaoRetomar, domain.AcaoDevolver},
			})
			if errD != nil {
				return out, false, false, errD
			}
			if d.Acao == domain.AcaoDevolver {
				return out, false, true, nil
			}
			x.etapa(domain.EtapaIntegracao, domain.EventoRetomada)
			continue
		}
		if at.Mudou {
			// O ponto de partida do ramo mudou: atualiza o commit base usado nos diffs.
			if err = t.preparar(fila); err != nil {
				return out, false, false, err
			}
			if reverificar {
				return out, true, false, nil
			}
		}
		errInt := x.chamar(opCurta, fila, domain.AtividadeIntegrarWorktree, t.entradaIntegracao(titulo, corpo), &out)
		if errInt == nil {
			break
		}
		if temporal.IsCanceledError(errInt) {
			return out, false, false, errInt
		}
		d, errD := x.aguardar(domain.Pendencia{
			Motivo: domain.MotivoIntegracao, Detalhe: errInt.Error(),
			Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver},
		})
		if errD != nil {
			return out, false, false, errD
		}
		if d.Acao == domain.AcaoDevolver {
			return out, false, true, nil
		}
		x.etapa(domain.EtapaIntegracao, domain.EventoRetomada)
	}
	if out.Modo == domain.IntegracaoMerge {
		// Limpeza é melhor esforço: o trabalho já está no branch base.
		entrada := t.entradaIntegracao(titulo, corpo)
		entrada.Modo = out.Modo
		if errRem := x.chamar(opCurta, fila, domain.AtividadeRemoverWorktree, entrada, nil); errRem != nil {
			x.evento(domain.EventoWorktreeMantido, errRem.Error())
		}
	}
	return out, false, false, nil
}
