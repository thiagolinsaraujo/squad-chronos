package activities

import (
	"context"
	"errors"
	"strings"

	"squad-chronos/comum/i18n"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

func (a *Atividades) repositorioDaIssue(ctx context.Context, in domain.EntradaIssue) (string, error) {
	if in.Numero <= 0 {
		return "", definitivo(domain.ErroEntradaInvalida, errors.New("número da issue é obrigatório"))
	}
	if !adapters.Existe("gh") {
		return "", definitivo(domain.ErroCLIAusente, errors.New("a análise de issue exige a CLI gh autenticada no worker"))
	}
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return "", definitivo(domain.ErroRepositorio, err)
	}
	return repo, nil
}

// LerIssue busca a issue no GitHub.
func (a *Atividades) LerIssue(ctx context.Context, in domain.EntradaIssue) (domain.Issue, error) {
	repo, err := a.repositorioDaIssue(ctx, in)
	if err != nil {
		return domain.Issue{}, err
	}
	return adapters.GitHub{}.Issue(ctx, repo, in.Numero)
}

// RedigirAnaliseIssue confere no worktree quais arquivos existem e escreve o comentário no idioma da squad.
func (a *Atividades) RedigirAnaliseIssue(_ context.Context, in domain.EntradaRedigirAnalise) (domain.SaidaRedigirAnalise, error) {
	an := in.Analise
	for i := range an.Arquivos {
		c, err := dentro(in.Worktree, an.Arquivos[i].Caminho)
		an.Arquivos[i].Existe = err == nil && existe(c)
	}
	var b strings.Builder
	b.WriteString("## " + i18n.T("fabrica.issue.titulo") + "\n\n")
	b.WriteString("**" + i18n.T("fabrica.issue.pontos", an.Pontos) + "** · " + i18n.T("fabrica.issue.confianca."+an.Confianca) + "\n")
	if an.Justificativa != "" {
		b.WriteString("\n" + seguro(an.Justificativa) + "\n")
	}
	if len(an.Subtarefas) > 0 {
		b.WriteString("\n### " + i18n.T("fabrica.issue.subtarefas") + "\n\n")
		for _, s := range an.Subtarefas {
			b.WriteString("- [ ] " + seguro(s.Titulo))
			if s.Pontos > 0 {
				b.WriteString(" (" + i18n.T("fabrica.issue.pontos_curto", s.Pontos) + ")")
			}
			b.WriteString("\n")
		}
	}
	if len(an.Arquivos) > 0 {
		b.WriteString("\n### " + i18n.T("fabrica.issue.arquivos") + "\n\n")
		for _, f := range an.Arquivos {
			b.WriteString("- `" + strings.ReplaceAll(f.Caminho, "`", "") + "`")
			if !f.Existe {
				b.WriteString(" (" + i18n.T("fabrica.issue.arquivo_novo") + ")")
			}
			if f.Motivo != "" {
				b.WriteString(": " + seguro(f.Motivo))
			}
			b.WriteString("\n")
		}
	}
	if len(an.Perguntas) > 0 {
		b.WriteString("\n### " + i18n.T("fabrica.issue.perguntas") + "\n\n")
		for _, p := range an.Perguntas {
			b.WriteString("- " + seguro(p) + "\n")
		}
	}
	b.WriteString("\n---\n_" + i18n.T("fabrica.issue.rodape") + "_\n")
	return domain.SaidaRedigirAnalise{Texto: b.String(), Analise: an}, nil
}

// seguro impede que um texto gerado a partir da issue notifique pessoas ou insira HTML no comentário.
func seguro(s string) string {
	return strings.NewReplacer("@", "@\u200b", "<", "&lt;").Replace(s)
}

// ComentarIssue publica a análise aprovada. Repetir atualiza o mesmo comentário.
func (a *Atividades) ComentarIssue(ctx context.Context, in domain.EntradaComentarIssue) (domain.SaidaComentarIssue, error) {
	repo, err := a.repositorioDaIssue(ctx, in.EntradaIssue)
	if err != nil {
		return domain.SaidaComentarIssue{}, err
	}
	url, err := adapters.GitHub{}.Comentar(ctx, repo, in.Numero, in.Texto)
	return domain.SaidaComentarIssue{URL: url}, err
}
