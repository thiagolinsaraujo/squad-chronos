package workflows

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

const (
	// versaoGrafo marca a entrada do contexto em grafo nos prompts da story.
	versaoGrafo = "contexto-grafo"
	// versaoAtaque marca a entrada do gate `ataque` entre a revisão e a integração.
	versaoAtaque = "gate-ataque"
)

// grafo devolve o contexto de dependências para o prompt. É ajuda, não requisito: a falha fica no histórico
// resumido e a etapa segue sem ele.
func (t *trabalho) grafo(fila, commitBase string) string {
	var g domain.SaidaGrafo
	if err := t.x.chamar(opCurta, fila, domain.AtividadeGerarGrafo,
		domain.EntradaGrafo{Worktree: t.wt.Caminho, CommitBase: commitBase}, &g); err != nil {
		if !temporal.IsCanceledError(err) {
			t.x.evento(domain.EventoGrafoIndisponivel, err.Error())
		}
		return ""
	}
	return g.Texto
}

// grafoDaStory é `grafo` atrás do versionamento: execuções antigas mantêm o prompt que já têm no histórico.
func (t *trabalho) grafoDaStory(fila string) string {
	if workflow.GetVersion(t.x.ctx, versaoGrafo, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return ""
	}
	return t.grafo(fila, t.wt.CommitBase)
}

// descartar remove um worktree que não será integrado. Melhor esforço, inclusive depois de um cancelamento.
func (t *trabalho) descartar(fila string) {
	if t.wt.Caminho == "" {
		return
	}
	e := t.entradaIntegracao("", "")
	e.Modo = domain.IntegracaoMerge // apaga também o ramo, que não tem commits próprios
	if err := t.x.chamarSempre(opCurta, fila, domain.AtividadeRemoverWorktree, e); err != nil {
		t.x.evento(domain.EventoWorktreeMantido, err.Error())
	}
}

// chamarSempre executa a activity em um contexto desligado do cancelamento: serve para limpeza.
func (x *execucao) chamarSempre(op workflow.ActivityOptions, fila, nome string, entrada any) error {
	op.TaskQueue = fila
	ctx, cancelar := workflow.NewDisconnectedContext(x.ctx)
	defer cancelar()
	return workflow.ExecuteActivity(workflow.WithActivityOptions(ctx, op), nome, entrada).Get(ctx, nil)
}

// faseAposRevisao é o ataque, ou a integração nas execuções iniciadas antes de o gate existir.
func faseAposRevisao(ctx workflow.Context) int {
	if workflow.GetVersion(ctx, versaoAtaque, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return faseIntegrar
	}
	return faseAtacar
}

// resultadoAtaque é o que uma passada do gate produziu. Vale mesmo com erro: o custo já foi gasto.
type resultadoAtaque struct {
	dispensado  bool
	componentes []string
	bloqueios   []domain.Vulnerabilidade
	adiados     []domain.ItemAdiado
	feitas      []domain.RequisicaoAtaque
	custo       float64
}

// atacar sobe o ambiente efêmero, roda a varredura e o agente atacante, confirma os achados e derruba o ambiente.
// Erro significa que o ataque não terminou, e isso nunca conta como aprovação (ADR 0009).
func (x *execucao) atacar(t *trabalho, fila, story string) (res resultadoAtaque, err error) {
	if err := t.preparar(fila); err != nil {
		return res, err
	}
	entrada := domain.EntradaAtaque{Worktree: t.wt.Caminho, CommitBase: t.wt.CommitBase}
	// Espera a activity confirmar o cancelamento: derrubar o ambiente com o `subir` ainda rodando não limparia nada.
	op := opGates
	op.WaitForCancellation = true

	var prep domain.SaidaPrepararAtaque
	errPrep := x.chamar(op, fila, domain.AtividadePrepararAtaque, entrada, &prep)
	if errPrep == nil && !prep.Aplicavel {
		res.dispensado = true
		return res, nil
	}
	if !perfilRecusado(errPrep) { // com o perfil recusado, nada chegou a subir
		defer func() {
			if errDer := x.chamarSempre(opGates, fila, domain.AtividadeDerrubarAmbiente, entrada); errDer != nil {
				x.evento(domain.EventoAmbienteMantido, errDer.Error())
			}
		}()
	}
	if errPrep != nil {
		return res, errPrep
	}
	// A etapa só muda aqui: uma story sem superfície exposta não volta a `verificacao` no quadro nem nas métricas.
	x.etapa(domain.EtapaVerificacao, domain.EventoAtacando, fila)
	res.componentes = prep.Componentes

	entrada.Componentes = prep.Componentes
	var varredura domain.SaidaVarredura
	if err := x.chamar(op, fila, domain.AtividadeVarrerAlvos, entrada, &varredura); err != nil {
		return res, err
	}
	res.classificar(story, varredura.Achados)

	vs, err := x.rodadasDeAtaque(t, fila, story, prep, &res)
	if err != nil {
		return res, err
	}
	for _, v := range vs {
		confirmada, err := x.confirmar(fila, prep.Alvos, v, res.feitas)
		if err != nil {
			return res, err
		}
		if !confirmada {
			// Sem reprodução não bloqueia (ADR 0009), mas também não some: fica para uma pessoa olhar.
			res.adiados = append(res.adiados, domain.AdiadoDaVulnerabilidade(story, v))
			continue
		}
		res.classificar(story, []domain.Vulnerabilidade{v})
	}
	return res, nil
}

func perfilRecusado(err error) bool {
	var app *temporal.ApplicationError
	return errors.As(err, &app) && (app.Type() == domain.ErroPerfilInvalido || app.Type() == domain.ErroEntradaInvalida)
}

func (r *resultadoAtaque) classificar(story string, vs []domain.Vulnerabilidade) {
	for _, v := range vs {
		if v.Bloqueia() {
			r.bloqueios = append(r.bloqueios, v)
		} else {
			r.adiados = append(r.adiados, domain.AdiadoDaVulnerabilidade(story, v))
		}
	}
}

// rodadasDeAtaque alterna entre o agente, que propõe requisições, e a fábrica, que as dispara.
func (x *execucao) rodadasDeAtaque(t *trabalho, fila, story string, prep domain.SaidaPrepararAtaque, res *resultadoAtaque) ([]domain.Vulnerabilidade, error) {
	grafo := t.grafo(fila, t.wt.CommitBase)
	var respostas []domain.RespostaAtaque
	for rodada := 1; ; rodada++ {
		ultima := rodada == domain.MaximoRodadasAtaque
		var r domain.ResultadoSkill
		err := x.chamar(opIA, fila, domain.AtividadeExecutarSkill, domain.EntradaSkill{
			Worktree: t.wt.Caminho, Skill: domain.SkillAtaque, SoLeitura: true,
			Prompt: domain.PromptAtaque(story, prep, t.wt.CommitBase, grafo, res.feitas, respostas, ultima),
		}, &r)
		x.medirIA(fila, r, err)
		res.custo += domain.CustoDoConsumo(r.Consumo)
		if err != nil {
			return nil, err
		}
		if r.Status == domain.StatusBloqueado || r.Ataque == nil {
			return nil, errors.New("o agente atacante não concluiu: " + r.Motivo + " " + r.Resumo)
		}
		if ultima || len(r.Ataque.Requisicoes) == 0 {
			return r.Ataque.Vulnerabilidades, nil
		}
		var novas []domain.RequisicaoAtaque
		for _, q := range r.Ataque.Requisicoes {
			igual := func(o domain.RequisicaoAtaque) bool { return o.ID == q.ID }
			if q.ID != "" && !slices.ContainsFunc(res.feitas, igual) && !slices.ContainsFunc(novas, igual) {
				novas = append(novas, q)
			}
		}
		if len(novas) == 0 {
			continue
		}
		out, err := x.disparar(fila, prep.Alvos, novas)
		if err != nil {
			return nil, err
		}
		res.feitas = append(res.feitas, novas...)
		respostas = append(respostas, out...)
	}
}

func (x *execucao) disparar(fila string, alvos []string, rs []domain.RequisicaoAtaque) ([]domain.RespostaAtaque, error) {
	var out domain.SaidaDisparo
	err := x.chamar(opGates, fila, domain.AtividadeDispararRequisicoes, domain.EntradaDisparo{Alvos: alvos, Requisicoes: rs}, &out)
	return out.Respostas, err
}

// confirmar repete as requisições do achado: quem confirma é a fábrica, não quem o relatou.
func (x *execucao) confirmar(fila string, alvos []string, v domain.Vulnerabilidade, feitas []domain.RequisicaoAtaque) (bool, error) {
	rs, ok := domain.RequisicoesDe(v, feitas)
	if !ok {
		return false, nil
	}
	respostas, err := x.disparar(fila, alvos, rs)
	return err == nil && domain.Reproduzida(v, respostas), err
}

// gateAtaque converte o resultado para a métrica de gates, por componente atacado.
func gateAtaque(componentes []string, aprovado bool) domain.SaidaVerificacoes {
	status := domain.GateOK
	if !aprovado {
		status = domain.GateFalhou
	}
	v := domain.SaidaVerificacoes{Aprovado: aprovado, Componentes: componentes}
	for _, c := range componentes {
		v.Gates = append(v.Gates, domain.ResultadoGate{Componente: c, Gate: domain.GateAtaque, Obrigatorio: true, Status: status})
	}
	return v
}

func titulosDe(vs []domain.Vulnerabilidade) string {
	var ts []string
	for _, v := range vs {
		ts = append(ts, "["+v.Severidade+"] "+v.Titulo)
	}
	return strconv.Itoa(len(vs)) + ": " + strings.Join(ts, "; ")
}
