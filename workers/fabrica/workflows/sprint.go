package workflows

import (
	"slices"
	"strings"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

// SprintWorkflow despacha as stories do produto, uma por vez e na ordem do planejamento,
// cada uma como StoryWorkflow filho. Substitui o laço do bmad-loop (ADR 0003): seleção da próxima
// story, checkpoints, escalonamento e triagem do trabalho adiado.
func SprintWorkflow(ctx workflow.Context, in domain.EntradaSprint) (domain.ResultadoSprint, error) {
	res := domain.ResultadoSprint{Etapa: domain.EtapaFalhou, ProgressoSprint: in.Progresso}
	x, err := iniciar(ctx, in.Contexto, "", in.Roteamento)
	if x == nil {
		return res, err
	}
	var continuar *domain.EntradaSprint
	if err == nil {
		continuar, err = rodarSprint(x, in, &res)
	}
	if err != nil {
		res.Motivo = err.Error()
		x.encerrar("", "", "", err)
		res.Etapa = x.estado.Etapa
		return res, err
	}
	if continuar != nil {
		// Histórico grande: recomeça com o progresso acumulado, sem perder nada.
		return res, workflow.NewContinueAsNewError(ctx, domain.WorkflowSprint, *continuar)
	}
	codigo := domain.EventoConcluida
	if res.Etapa == domain.EtapaDevolvida {
		codigo = domain.EventoDevolvida
	}
	x.encerrar(res.Etapa, codigo, res.Motivo, nil)
	return res, nil
}

func rodarSprint(x *execucao, in domain.EntradaSprint, res *domain.ResultadoSprint) (*domain.EntradaSprint, error) {
	x.etapa(domain.EtapaImplementacao, domain.EventoIniciada, in.Projeto)
	prog := &res.ProgressoSprint

	var perfil domain.ResumoPerfil
	if err := x.chamar(opCurta, x.estado.Roteamento.Implementacao, domain.AtividadeCarregarPerfil,
		domain.EntradaRepositorio{Repositorio: in.Repositorio, Projeto: in.Projeto}, &perfil); err != nil {
		return nil, err
	}
	devolver := func(motivo string) (*domain.EntradaSprint, error) {
		res.Etapa, res.Motivo = domain.EtapaDevolvida, motivo
		return nil, nil
	}

	despachadas := 0
	for {
		if in.MaximoStories > 0 && despachadas >= in.MaximoStories {
			break
		}
		var sel domain.SaidaSelecao
		if err := x.chamar(opCurta, x.estado.Roteamento.Implementacao, domain.AtividadeSelecionarProximaStory, domain.EntradaSelecao{
			Repositorio: in.Repositorio, Projeto: in.Projeto, BranchBase: perfil.BranchBase,
			PastaSpec: in.PastaSpec, ArquivoSprint: in.ArquivoSprint,
			Ignorar: slices.Concat(prog.Concluidas, prog.Devolvidas),
		}, &sel); err != nil {
			return nil, err
		}
		if !sel.Encontrada && len(sel.Bloqueadas) > 0 {
			d, err := x.aguardar(domain.Pendencia{
				Motivo: domain.MotivoStoryBloqueada, Detalhe: strings.Join(sel.Bloqueadas, ", "),
				Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver},
			})
			if err != nil {
				return nil, err
			}
			if d.Acao == domain.AcaoDevolver {
				return devolver(domain.MotivoStoryBloqueada)
			}
			x.etapa(domain.EtapaImplementacao, domain.EventoRetomada)
			continue
		}
		if !sel.Encontrada {
			x.evento(domain.EventoSemStories, "")
			if len(prog.Adiados) == 0 {
				break
			}
			// Triagem do trabalho adiado: uma pessoa decide se ele vira story (e retoma) ou se a sprint encerra.
			d, err := x.aguardar(domain.Pendencia{
				Motivo: domain.MotivoTriagem, Detalhe: resumoAdiados(prog.Adiados),
				Opcoes: []string{domain.AcaoAprovar, domain.AcaoRetomar},
			})
			if err != nil {
				return nil, err
			}
			if d.Acao == domain.AcaoAprovar {
				break
			}
			prog.Adiados = nil
			x.etapa(domain.EtapaImplementacao, domain.EventoRetomada)
			continue
		}

		s := sel.Story
		filho := domain.EntradaStory{
			Contexto: in.Contexto, Story: s.ID, Titulo: s.Titulo, PastaSpec: s.PastaSpec, ArquivoSpec: s.ArquivoSpec,
			ArquivoSprint: s.ArquivoSprint, Instrucoes: s.Instrucoes, Roteamento: x.estado.Roteamento,
			LimiteIteracoes: in.LimiteIteracoes, Integracao: in.Integracao, OrcamentoUSD: in.OrcamentoUSD,
		}
		x.evento(domain.EventoStoryDespachada, s.ID)
		var r domain.ResultadoStory
		errFilho := workflow.ExecuteChildWorkflow(workflow.WithChildOptions(x.ctx, workflow.ChildWorkflowOptions{
			WorkflowID: domain.IDWorkflowStory(in.Projeto, s.ID),
			TaskQueue:  domain.FilaOrquestracao,
		}), domain.WorkflowStory, filho).Get(x.ctx, &r)
		despachadas++

		switch {
		case errFilho != nil && temporal.IsCanceledError(errFilho):
			return nil, errFilho
		case errFilho != nil:
			d, err := x.aguardar(domain.Pendencia{
				Motivo: domain.MotivoStoryFalhou, Detalhe: s.ID + ": " + errFilho.Error(),
				Opcoes: []string{domain.AcaoRetomar, domain.AcaoAprovar, domain.AcaoDevolver},
			})
			if err != nil {
				return nil, err
			}
			switch d.Acao {
			case domain.AcaoDevolver:
				return devolver(domain.MotivoStoryFalhou)
			case domain.AcaoAprovar:
				// Segue para as próximas sem esta story.
				prog.Devolvidas = append(prog.Devolvidas, s.ID)
			}
		case r.Etapa == domain.EtapaDevolvida:
			prog.Devolvidas = append(prog.Devolvidas, s.ID)
			d, err := x.aguardar(domain.Pendencia{
				Motivo: domain.MotivoStoryDevolvida, Detalhe: s.ID + ": " + r.Motivo,
				Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver},
			})
			if err != nil {
				return nil, err
			}
			if d.Acao == domain.AcaoDevolver {
				return devolver(domain.MotivoStoryDevolvida)
			}
		default:
			prog.Concluidas = append(prog.Concluidas, s.ID)
			prog.Adiados = append(prog.Adiados, r.Adiados...)
			x.evento(domain.EventoStoryConcluida, s.ID+" "+r.URLPR)
			if s.PausarAoConcluir {
				d, err := x.aguardar(domain.Pendencia{
					Motivo: domain.MotivoCheckpoint, Detalhe: s.ID,
					Opcoes: []string{domain.AcaoAprovar, domain.AcaoDevolver},
				})
				if err != nil {
					return nil, err
				}
				if d.Acao == domain.AcaoDevolver {
					return devolver(domain.MotivoCheckpoint)
				}
			}
		}
		x.etapa(domain.EtapaImplementacao, domain.EventoRetomada)

		if workflow.GetInfo(x.ctx).GetContinueAsNewSuggested() {
			proxima := in
			proxima.Progresso, proxima.Roteamento = *prog, x.estado.Roteamento
			if in.MaximoStories > 0 {
				proxima.MaximoStories = in.MaximoStories - despachadas
				if proxima.MaximoStories <= 0 {
					break
				}
			}
			return &proxima, nil
		}
	}
	res.Etapa = domain.EtapaConcluida
	return nil, nil
}

func resumoAdiados(itens []domain.ItemAdiado) string {
	var b strings.Builder
	for _, i := range itens {
		b.WriteString("- [" + i.Story + "] " + i.Resumo)
		if i.Local != "" {
			b.WriteString(" (" + i.Local + ")")
		}
		b.WriteString("\n")
	}
	return b.String()
}
