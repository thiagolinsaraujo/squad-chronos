package workflows

import (
	"strings"

	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

const ramoOnboarding = "chronos/onboarding"

// OnboardingProjetoWorkflow é a fase 0 (ADR 0004): detecta o ecossistema, propõe o perfil do projeto,
// espera a confirmação do tech lead e grava .chronos/projeto.yaml, os pacotes usados e os overrides do BMAD.
func OnboardingProjetoWorkflow(ctx workflow.Context, in domain.EntradaOnboarding) (domain.ResultadoOnboarding, error) {
	res := domain.ResultadoOnboarding{Etapa: domain.EtapaFalhou}
	x, err := iniciar(ctx, in.Contexto, "", in.Roteamento)
	if x == nil {
		return res, err
	}
	if err == nil {
		err = rodarOnboarding(x, in, &res)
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

func rodarOnboarding(x *execucao, in domain.EntradaOnboarding, res *domain.ResultadoOnboarding) error {
	fila := x.estado.Roteamento.Planejamento
	x.etapa(domain.EtapaOnboarding, domain.EventoDetectando, in.Projeto)

	var det domain.SaidaDeteccao
	if err := x.chamar(opCurta, fila, domain.AtividadeDetectarEcossistema,
		domain.EntradaRepositorio{Repositorio: in.Repositorio, Projeto: in.Projeto}, &det); err != nil {
		return err
	}
	t := &trabalho{x: x, contexto: in.Contexto, ramo: ramoOnboarding, base: det.BranchBase, integracao: in.Integracao}
	conteudo, problemas, motivo := det.PerfilSugerido, det.Problemas, domain.MotivoPerfil

	var gravado domain.SaidaGravarPerfil
	for {
		// O perfil é sempre uma sugestão: quem confirma é uma pessoa, que pode devolver o YAML editado.
		d, err := x.aguardar(domain.Pendencia{
			Motivo: motivo, Detalhe: textoProblemas(problemas), Proposta: conteudo,
			Opcoes: []string{domain.AcaoAprovar, domain.AcaoDevolver},
		})
		if err != nil {
			return err
		}
		if d.Acao == domain.AcaoDevolver {
			res.Etapa, res.Motivo = domain.EtapaDevolvida, d.Comentario
			return nil
		}
		if strings.TrimSpace(d.Conteudo) != "" {
			conteudo = d.Conteudo
		}
		x.etapa(domain.EtapaOnboarding, domain.EventoRetomada)
		if err := t.preparar(fila); err != nil {
			return err
		}
		if err := x.chamar(opCurta, fila, domain.AtividadeGravarPerfil,
			domain.EntradaGravarPerfil{Worktree: t.wt.Caminho, Conteudo: conteudo}, &gravado); err != nil {
			return err
		}
		if gravado.Gravado {
			break
		}
		problemas, motivo = gravado.Problemas, domain.MotivoPerfilInvalido
	}
	res.Arquivos = gravado.Arquivos
	x.evento(domain.EventoPerfilGravado, strings.Join(gravado.Arquivos, ", "))

	pub, err := t.publicar(fila, "chronos: perfil do projeto "+in.Projeto)
	if err != nil {
		return err
	}
	res.Commit = pub.Commit
	if len(gravado.Arquivos) > 0 {
		x.etapa(domain.EtapaIntegracao, domain.EventoIntegrando, fila)
		integ, _, devolvido, err := t.entregar(fila, "Perfil do projeto "+in.Projeto,
			"Perfil .chronos/projeto.yaml, pacotes de ecossistema e overrides do BMAD gravados pelo onboarding da fábrica.", false)
		if err != nil {
			return err
		}
		if devolvido {
			res.Etapa, res.Motivo = domain.EtapaDevolvida, domain.MotivoIntegracao
			return nil
		}
		res.Commit, res.URLPR = integ.Commit, integ.URLPR
		x.evento(domain.EventoIntegrada, integ.Modo+" "+integ.URLPR)
	}
	res.Etapa = domain.EtapaConcluida
	return nil
}

func textoProblemas(ps []domain.Problema) string {
	var b strings.Builder
	for _, p := range ps {
		if p.Erro {
			b.WriteString("✖ ")
		} else {
			b.WriteString("⚠ ")
		}
		b.WriteString(p.Mensagem + "\n")
	}
	return b.String()
}
