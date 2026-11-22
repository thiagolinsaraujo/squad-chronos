package activities

import (
	"context"
	"errors"
	"fmt"

	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// PrepararWorktree cria (ou reencontra) o worktree isolado de um ramo.
func (a *Atividades) PrepararWorktree(ctx context.Context, in domain.EntradaWorktree) (domain.SaidaWorktree, error) {
	if in.Ramo == "" || in.BranchBase == "" {
		return domain.SaidaWorktree{}, definitivo(domain.ErroEntradaInvalida, errors.New("ramo e branchBase são obrigatórios"))
	}
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return domain.SaidaWorktree{}, definitivo(domain.ErroRepositorio, err)
	}
	caminho := a.Git.CaminhoWorktree(in.Projeto, in.Ramo)
	base, err := a.Git.Preparar(ctx, repo, caminho, in.Ramo, in.BranchBase)
	if err != nil {
		return domain.SaidaWorktree{}, err
	}
	return domain.SaidaWorktree{Caminho: caminho, Ramo: in.Ramo, BranchBase: in.BranchBase, CommitBase: base}, nil
}

// PublicarRamo grava em commit o que a IA deixou pendente e envia o ramo ao remoto, se houver.
// Fica separada de ExecutarSkill para poder ser repetida sem rodar a IA de novo.
func (a *Atividades) PublicarRamo(ctx context.Context, in domain.EntradaPublicar) (domain.SaidaPublicar, error) {
	var out domain.SaidaPublicar
	criou, err := a.Git.CommitTudo(ctx, in.Worktree, in.Mensagem)
	if err != nil {
		return out, err
	}
	out.Criou = criou
	if out.Commit, err = a.Git.Cabeca(ctx, in.Worktree); err != nil {
		return out, err
	}
	ramo, err := a.Git.Ramo(ctx, in.Worktree)
	if err != nil {
		return out, err
	}
	out.Publicado, err = a.Git.Publicar(ctx, in.Worktree, ramo)
	return out, err
}

// AtualizarComBase traz para o ramo o que entrou no branch base desde que ele foi criado.
func (a *Atividades) AtualizarComBase(ctx context.Context, in domain.EntradaIntegracao) (domain.SaidaAtualizacao, error) {
	mudou, conflito, detalhe, err := a.Git.AtualizarComBase(ctx, in.Worktree, in.BranchBase)
	if err != nil {
		return domain.SaidaAtualizacao{}, err
	}
	out := domain.SaidaAtualizacao{Mudou: mudou, Conflito: conflito, Detalhe: detalhe}
	out.Commit, err = a.Git.Cabeca(ctx, in.Worktree)
	return out, err
}

// IntegrarWorktree entrega o ramo: fast-forward local do branch base ou pull request.
func (a *Atividades) IntegrarWorktree(ctx context.Context, in domain.EntradaIntegracao) (domain.SaidaIntegracao, error) {
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return domain.SaidaIntegracao{}, definitivo(domain.ErroRepositorio, err)
	}
	remoto := a.Git.TemRemoto(ctx, repo)
	modo := in.Modo
	if modo == domain.IntegracaoAuto {
		modo = domain.IntegracaoMerge
		if remoto && adapters.Existe("gh") {
			modo = domain.IntegracaoPR
		}
	}
	out := domain.SaidaIntegracao{Modo: modo}
	switch modo {
	case domain.IntegracaoPR:
		if !remoto {
			return out, definitivo(domain.ErroEntradaInvalida, errors.New("integração por PR exige o remoto origin"))
		}
		if !adapters.Existe("gh") {
			return out, definitivo(domain.ErroCLIAusente, errors.New("integração por PR exige a CLI gh no worker"))
		}
		if out.URLPR, err = a.Git.AbrirPR(ctx, in.Worktree, in.Ramo, in.BranchBase, in.Titulo, in.Corpo); err != nil {
			return out, err
		}
		out.Commit, err = a.Git.Cabeca(ctx, in.Worktree)
		return out, err
	case domain.IntegracaoMerge:
		out.Commit, err = a.Git.IntegrarLocal(ctx, repo, in.Ramo, in.BranchBase)
		return out, err
	}
	return out, definitivo(domain.ErroEntradaInvalida, fmt.Errorf("modo de integração %q desconhecido", in.Modo))
}

// RemoverWorktree apaga o worktree; no merge local, apaga também o ramo já incorporado.
func (a *Atividades) RemoverWorktree(ctx context.Context, in domain.EntradaIntegracao) error {
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return definitivo(domain.ErroRepositorio, err)
	}
	return a.Git.Remover(ctx, repo, in.Worktree, in.Ramo, in.Modo == domain.IntegracaoMerge)
}
