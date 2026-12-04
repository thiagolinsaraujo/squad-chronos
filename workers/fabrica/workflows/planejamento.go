package workflows

import (
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

const ramoPlanejamento = "chronos/planejamento"

// PlanejamentoWorkflow conduz as fases 1 a 3 (análise, planejamento e solução): roda cada skill BMAD
// em modo não assistido e pausa para aprovação humana ao fim de cada artefato. Quem aprova pode
// pedir ajustes, e o skill roda de novo com o comentário como instrução.
func PlanejamentoWorkflow(ctx workflow.Context, in domain.EntradaPlanejamento) (domain.ResultadoPlanejamento, error) {
	res := domain.ResultadoPlanejamento{Etapa: domain.EtapaFalhou}
	x, err := iniciar(ctx, in.Contexto, "", in.Roteamento)
	if x == nil {
		return res, err
	}
	if err == nil {
		err = rodarPlanejamento(x, in, &res)
	}
	if err != nil {
		res.Motivo = err.Error()
		x.encerrar("", "", "", err)
		res.Etapa = x.estado.Etapa
		return res, err
	}
	codigo := domain.EventoConcluida
	if res.Etapa == domain.EtapaDevolvida {
		codigo = domain.EventoDevolvida
	}
	x.encerrar(res.Etapa, codigo, res.Motivo, nil)
	return res, nil
}

func rodarPlanejamento(x *execucao, in domain.EntradaPlanejamento, res *domain.ResultadoPlanejamento) error {
	passos := in.Passos
	if len(passos) == 0 {
		passos = domain.PassosPadrao(in.ComUX)
	}
	for _, p := range passos {
		if p.Skill == "" || p.Etapa == "" {
			return entradaInvalida("cada passo precisa de etapa e skill")
		}
	}
	x.etapa(passos[0].Etapa, domain.EventoIniciada, in.Projeto)

	var perfil domain.ResumoPerfil
	if err := x.chamar(opCurta, x.estado.Roteamento.Planejamento, domain.AtividadeCarregarPerfil,
		domain.EntradaRepositorio{Repositorio: in.Repositorio, Projeto: in.Projeto}, &perfil); err != nil {
		return err
	}
	t := &trabalho{x: x, contexto: in.Contexto, ramo: ramoPlanejamento, base: perfil.BranchBase, integracao: in.Integracao}
	devolver := func(motivo string) error {
		res.Etapa, res.Motivo = domain.EtapaDevolvida, motivo
		return nil
	}

	for _, p := range passos {
		ajustes := ""
		for {
			fila := x.estado.Roteamento.Planejamento
			x.etapa(p.Etapa, domain.EventoPasso, p.Skill+" "+fila)
			if err := t.preparar(fila); err != nil {
				return err
			}
			var r domain.ResultadoSkill
			errIA := x.chamar(opIA, fila, domain.AtividadeExecutarSkill, domain.EntradaSkill{
				Worktree: t.wt.Caminho, Skill: p.Skill,
				Prompt: domain.PromptPlanejamento(cli(fila), p.Skill, in.Briefing, ajustes),
			}, &r)
			x.medirIA(fila, r, errIA)
			if errIA != nil && temporal.IsCanceledError(errIA) {
				return errIA
			}
			if errIA == nil {
				if _, err := t.publicar(fila, "chronos: "+p.Skill); err != nil {
					return err
				}
			}

			pendencia := domain.Pendencia{Motivo: domain.MotivoArtefato, Detalhe: p.Skill + "\n" + r.Resumo,
				Opcoes: []string{domain.AcaoAprovar, domain.AcaoRetomar, domain.AcaoDevolver}}
			switch {
			case errIA != nil:
				pendencia = domain.Pendencia{Motivo: domain.MotivoIA, Detalhe: p.Skill + "\n" + errIA.Error(),
					Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver}}
			case r.Status == domain.StatusBloqueado:
				pendencia.Motivo, pendencia.Detalhe = domain.MotivoSkillBloqueado, p.Skill+"\n"+r.Motivo
			case p.SemAprovacao:
				pendencia.Motivo = ""
			}
			if pendencia.Motivo == "" {
				break
			}
			d, err := x.aguardar(pendencia)
			if err != nil {
				return err
			}
			if d.Acao == domain.AcaoDevolver {
				return devolver(d.Comentario)
			}
			if d.Acao == domain.AcaoAprovar {
				break
			}
			ajustes = d.Comentario
		}
		res.Concluidos = append(res.Concluidos, p.Skill)
	}

	fila := x.estado.Roteamento.Planejamento
	x.etapa(domain.EtapaIntegracao, domain.EventoIntegrando, fila)
	integ, _, devolvido, err := t.entregar(fila, "Planejamento de "+in.Projeto,
		"Artefatos de análise, planejamento e solução aprovados na fábrica squad-chronos.", false)
	if err != nil {
		return err
	}
	if devolvido {
		return devolver(domain.MotivoIntegracao)
	}
	res.Commit, res.URLPR = integ.Commit, integ.URLPR
	x.evento(domain.EventoIntegrada, integ.Modo+" "+integ.URLPR)
	res.Etapa = domain.EtapaConcluida
	return nil
}
