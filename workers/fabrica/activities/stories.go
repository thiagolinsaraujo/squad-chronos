package activities

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"squad-chronos/workers/fabrica/domain"
)

// SelecionarProximaStory escolhe a próxima story a despachar, lendo o branch base do produto.
// Com PastaSpec, usa o stories.yaml da pasta (bmad-spec); sem ela, o sprint-status.yaml (bmad-sprint-planning).
func (a *Atividades) SelecionarProximaStory(ctx context.Context, in domain.EntradaSelecao) (domain.SaidaSelecao, error) {
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return domain.SaidaSelecao{}, definitivo(domain.ErroRepositorio, err)
	}
	base := in.BranchBase
	if base == "" {
		base = domain.BranchBasePadrao
	}
	ref := a.Git.RefBase(ctx, repo, base)

	if in.PastaSpec != "" {
		pasta := strings.Trim(in.PastaSpec, "/")
		b, err := a.Git.Mostrar(ctx, repo, ref, pasta+"/stories.yaml")
		if err != nil {
			return domain.SaidaSelecao{}, definitivo(domain.ErroEntradaInvalida, errors.New(pasta+"/stories.yaml não existe em "+ref))
		}
		entradas, err := domain.LerStories(b)
		if err != nil {
			return domain.SaidaSelecao{}, definitivo(domain.ErroEntradaInvalida, err)
		}
		status := map[string]string{}
		arquivos := a.Git.Listar(ctx, repo, ref, pasta+"/stories")
		for _, e := range entradas {
			for _, arq := range arquivos {
				nome := path.Base(arq)
				if !strings.HasPrefix(nome, e.ID+"-") || !strings.HasSuffix(nome, ".md") {
					continue
				}
				if conteudo, err := a.Git.Mostrar(ctx, repo, ref, arq); err == nil {
					status[e.ID] = domain.StatusDoSpec(conteudo)
				}
			}
		}
		return domain.ProximaDoSpec(pasta, entradas, status, in.Ignorar), nil
	}

	arquivo := in.ArquivoSprint
	if arquivo == "" {
		arquivo = domain.ArquivoSprintPadrao
	}
	b, err := a.Git.Mostrar(ctx, repo, ref, arquivo)
	if err != nil {
		return domain.SaidaSelecao{}, definitivo(domain.ErroEntradaInvalida, errors.New(arquivo+" não existe em "+ref+"; rode o bmad-sprint-planning ou informe pastaSpec"))
	}
	out, err := domain.ProximaDoSprint(arquivo, b, in.Ignorar)
	if err != nil {
		return out, definitivo(domain.ErroEntradaInvalida, err)
	}
	return out, nil
}

// AtualizarStatusStory marca o status de uma story no sprint-status.yaml do worktree.
// Sem arquivo de sprint (despacho por pasta de spec) não há o que fazer: o status vive no spec da story.
func (a *Atividades) AtualizarStatusStory(ctx context.Context, in domain.EntradaStatusStory) (domain.SaidaArquivo, error) {
	if in.ArquivoSprint == "" || in.Chave == "" {
		return domain.SaidaArquivo{}, nil
	}
	arquivo, err := dentro(in.Worktree, in.ArquivoSprint)
	if err != nil {
		return domain.SaidaArquivo{}, definitivo(domain.ErroEntradaInvalida, err)
	}
	b, err := os.ReadFile(arquivo)
	if err != nil {
		if os.IsNotExist(err) {
			return domain.SaidaArquivo{}, nil
		}
		return domain.SaidaArquivo{}, err
	}
	novo, mudou := domain.AtualizarSprint(b, in.Chave, in.Status)
	if !mudou {
		return domain.SaidaArquivo{Arquivo: in.ArquivoSprint}, nil
	}
	return domain.SaidaArquivo{Alterado: true, Arquivo: in.ArquivoSprint}, os.WriteFile(arquivo, novo, 0o644)
}

// ReabrirStory devolve um spec bloqueado ao status `draft`, para a próxima execução replanejar a story.
func (a *Atividades) ReabrirStory(ctx context.Context, in domain.EntradaStatusStory) (domain.SaidaArquivo, error) {
	if in.ArquivoSpec == "" {
		return domain.SaidaArquivo{}, nil
	}
	padrao, err := dentro(in.Worktree, in.ArquivoSpec)
	if err != nil {
		return domain.SaidaArquivo{}, definitivo(domain.ErroEntradaInvalida, err)
	}
	achados, _ := filepath.Glob(padrao)
	var out domain.SaidaArquivo
	for _, arquivo := range achados {
		b, err := os.ReadFile(arquivo)
		if err != nil {
			return out, err
		}
		novo, mudou := domain.ReabrirSpec(b)
		if !mudou {
			continue
		}
		if err := os.WriteFile(arquivo, novo, 0o644); err != nil {
			return out, err
		}
		rel, _ := filepath.Rel(in.Worktree, arquivo)
		out = domain.SaidaArquivo{Alterado: true, Arquivo: filepath.ToSlash(rel)}
	}
	return out, nil
}

// RegistrarAdiados acrescenta o trabalho adiado da story ao deferred-work.md do produto.
// A seção leva o id da story: repetir a chamada não duplica o registro.
func (a *Atividades) RegistrarAdiados(ctx context.Context, in domain.EntradaAdiados) (domain.SaidaArquivo, error) {
	relativo := domain.PastaImplementacao + "/deferred-work.md"
	if len(in.Itens) == 0 {
		return domain.SaidaArquivo{}, nil
	}
	arquivo := filepath.Join(in.Worktree, filepath.FromSlash(relativo))
	atual, err := os.ReadFile(arquivo)
	if err != nil && !os.IsNotExist(err) {
		return domain.SaidaArquivo{}, err
	}
	if strings.Contains(string(atual), "## Deferred from: story "+in.Story+" (") {
		return domain.SaidaArquivo{Arquivo: relativo}, nil
	}
	if len(atual) == 0 {
		atual = []byte("# Deferred work\n")
	}
	if err := os.MkdirAll(filepath.Dir(arquivo), 0o755); err != nil {
		return domain.SaidaArquivo{}, err
	}
	// A data só rotula a seção; a idempotência vem do id da story.
	texto := domain.TextoAdiados(in.Story, time.Now().Format("2006-01-02"), in.Itens)
	return domain.SaidaArquivo{Alterado: true, Arquivo: relativo}, os.WriteFile(arquivo, append(atual, []byte(texto)...), 0o644)
}
