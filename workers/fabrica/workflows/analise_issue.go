package workflows

import (
	"strconv"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

// AnaliseIssueWorkflow estima uma issue do GitHub (story points, subtarefas e arquivos afetados) e só comenta
// na issue depois da aprovação de uma pessoa (ADR 0011). O texto da issue é de terceiros: a IA roda somente leitura.
func AnaliseIssueWorkflow(ctx workflow.Context, in domain.EntradaAnaliseIssue) (domain.ResultadoAnaliseIssue, error) {
	res := domain.ResultadoAnaliseIssue{Etapa: domain.EtapaFalhou}
	x, err := iniciar(ctx, in.Contexto, "", in.Roteamento)
	if x == nil {
		return res, err
	}
	if err == nil && in.Numero <= 0 {
		err = entradaInvalida("numero da issue é obrigatório")
	}
	if err == nil {
		err = rodarAnaliseIssue(x, in, &res)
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

func rodarAnaliseIssue(x *execucao, in domain.EntradaAnaliseIssue, res *domain.ResultadoAnaliseIssue) (err error) {
	numero := "#" + strconv.Itoa(in.Numero)
	x.etapa(domain.EtapaAnalise, domain.EventoIniciada, numero)
	filaPlan := func() string { return x.estado.Roteamento.Planejamento }

	var perfil domain.ResumoPerfil
	if err := x.chamar(opCurta, filaPlan(), domain.AtividadeCarregarPerfil,
		domain.EntradaRepositorio{Repositorio: in.Repositorio, Projeto: in.Projeto}, &perfil); err != nil {
		return err
	}
	entrada := domain.EntradaIssue{Repositorio: in.Repositorio, Projeto: in.Projeto, Numero: in.Numero}
	var issue domain.Issue
	if err := x.chamar(opCurta, filaPlan(), domain.AtividadeLerIssue, entrada, &issue); err != nil {
		return err
	}
	t := &trabalho{x: x, contexto: in.Contexto, ramo: "chronos/issue-" + strconv.Itoa(in.Numero), base: perfil.BranchBase}
	defer func() { t.descartar(filaPlan()) }()

	orientacao := ""
	for {
		fila := filaPlan()
		x.etapa(domain.EtapaAnalise, domain.EventoAnalisandoIssue, numero+" "+fila)
		if err := t.preparar(fila); err != nil {
			return err
		}
		var r domain.ResultadoSkill
		errIA := x.chamar(opIA, fila, domain.AtividadeExecutarSkill, domain.EntradaSkill{
			Worktree: t.wt.Caminho, Skill: domain.SkillAnaliseIssue, SoLeitura: true,
			Prompt: domain.PromptAnaliseIssue(issue, t.grafo(fila, ""), orientacao),
		}, &r)
		x.medirIA(fila, r, errIA)
		if errIA != nil && temporal.IsCanceledError(errIA) {
			return errIA
		}
		if errIA != nil || r.Status == domain.StatusBloqueado || r.Analise == nil {
			p := domain.Pendencia{Motivo: domain.MotivoSkillBloqueado, Detalhe: r.Motivo + "\n" + r.Resumo,
				Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver}}
			if errIA != nil {
				p.Motivo, p.Detalhe = domain.MotivoIA, errIA.Error()
			}
			d, err := x.aguardar(p)
			if err != nil {
				return err
			}
			if d.Acao == domain.AcaoDevolver {
				res.Etapa, res.Motivo = domain.EtapaDevolvida, p.Motivo
				return nil
			}
			orientacao = d.Comentario
			continue
		}

		var redigida domain.SaidaRedigirAnalise
		if err := x.chamar(opCurta, fila, domain.AtividadeRedigirAnaliseIssue,
			domain.EntradaRedigirAnalise{Worktree: t.wt.Caminho, Analise: *r.Analise}, &redigida); err != nil {
			return err
		}
		res.Analise = &redigida.Analise
		d, err := x.aguardar(domain.Pendencia{
			Motivo: domain.MotivoAnaliseIssue, Detalhe: numero + " " + issue.Titulo + "\n" + issue.URL, Proposta: redigida.Texto,
			Opcoes: []string{domain.AcaoAprovar, domain.AcaoRetomar, domain.AcaoDevolver},
		})
		if err != nil {
			return err
		}
		switch d.Acao {
		case domain.AcaoDevolver:
			res.Etapa, res.Motivo = domain.EtapaDevolvida, d.Comentario
			return nil
		case domain.AcaoRetomar:
			orientacao = d.Comentario
			continue
		}
		texto := redigida.Texto
		if d.Conteudo != "" {
			texto = d.Conteudo // a pessoa editou o comentário antes de aprovar
		}
		return x.comentarIssue(entrada, texto, res)
	}
}

// comentarIssue publica o texto aprovado. Uma falha do GitHub não joga fora a análise: pausa e tenta de novo.
func (x *execucao) comentarIssue(entrada domain.EntradaIssue, texto string, res *domain.ResultadoAnaliseIssue) error {
	for {
		var out domain.SaidaComentarIssue
		err := x.chamar(opCurta, x.estado.Roteamento.Planejamento, domain.AtividadeComentarIssue,
			domain.EntradaComentarIssue{EntradaIssue: entrada, Texto: texto}, &out)
		if err == nil {
			res.Etapa, res.URLComentario = domain.EtapaConcluida, out.URL
			x.evento(domain.EventoIssueComentada, out.URL)
			return nil
		}
		if temporal.IsCanceledError(err) {
			return err
		}
		d, errD := x.aguardar(domain.Pendencia{Motivo: domain.MotivoIntegracao, Detalhe: err.Error(),
			Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver}})
		if errD != nil {
			return errD
		}
		if d.Acao == domain.AcaoDevolver {
			res.Etapa, res.Motivo = domain.EtapaDevolvida, domain.MotivoIntegracao
			return nil
		}
		x.etapa(domain.EtapaAnalise, domain.EventoRetomada)
	}
}
