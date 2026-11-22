package activities

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// ExecutarVerificacoes roda os gates de qualidade dos componentes afetados (docs/squad/README.md).
//
// Quem roda é a fábrica, não a IA: o resultado é o código de saída de cada comando do perfil.
// Gate vermelho não é erro da activity; volta no resultado para o workflow decidir.
// Depois de um gate obrigatório falhar em um componente, os demais gates dele são pulados.
func (a *Atividades) ExecutarVerificacoes(ctx context.Context, in domain.EntradaVerificacoes) (domain.SaidaVerificacoes, error) {
	p, err := perfil.Carregar(in.Worktree)
	if err != nil {
		if os.IsNotExist(err) {
			return domain.SaidaVerificacoes{}, definitivo(domain.ErroPerfilAusente, errors.New("o produto não tem .chronos/projeto.yaml; rode o onboarding"))
		}
		return domain.SaidaVerificacoes{}, definitivo(domain.ErroPerfilInvalido, err)
	}
	pacotes, err := a.pacotesDoProduto(in.Worktree)
	if err != nil {
		return domain.SaidaVerificacoes{}, err
	}
	componentes := in.Componentes
	if len(componentes) == 0 {
		resumo := domain.ResumirPerfil(p, pacotes)
		var arquivos []string
		if in.CommitBase != "" {
			if arquivos, err = a.Git.ArquivosAlterados(ctx, in.Worktree, in.CommitBase); err != nil {
				return domain.SaidaVerificacoes{}, err
			}
		}
		componentes = domain.ComponentesAfetados(resumo.Componentes, arquivos)
	}

	out := domain.SaidaVerificacoes{Aprovado: true, Componentes: componentes}
	falhou := map[string]bool{}
	for _, g := range domain.PlanoDeGates(p, pacotes, componentes) {
		r := domain.ResultadoGate{Componente: g.Componente, Gate: g.Gate, Comando: g.Comando, Obrigatorio: g.Obrigatorio}
		switch {
		case falhou[g.Componente]:
			r.Status = domain.GatePulado
		case g.Comando == "":
			// Gate obrigatório sem comando nunca é pulado em silêncio (perfil-do-projeto.md).
			r.Status, r.Saida = domain.GateFalhou, "gate obrigatório sem comando no perfil nem no pacote"
		default:
			dir, err := dentro(in.Worktree, g.Caminho)
			if err != nil {
				return out, definitivo(domain.ErroPerfilInvalido, err)
			}
			nome, args := adapters.Shell(g.Comando)
			saida, err := adapters.Rodar(ctx, adapters.Execucao{
				Dir: filepath.Clean(dir), Nome: nome, Args: args, LimiteSaida: 4000,
				Env:   []string{"CI=true"},
				Pulso: func(d time.Duration) { pulso(ctx, g.Componente, g.Gate, int(d.Seconds())) },
			})
			if err != nil {
				return out, err
			}
			r.DuracaoMs, r.Saida = saida.Duracao.Milliseconds(), saida.Saida
			r.Status = domain.GateOK
			if saida.Codigo != 0 {
				r.Status = domain.GateFalhou
			} else {
				r.Saida = "" // gate verde não precisa ocupar o histórico
			}
		}
		if r.Status == domain.GateFalhou && r.Obrigatorio {
			out.Aprovado, falhou[g.Componente] = false, true
		}
		out.Gates = append(out.Gates, r)
		pulso(ctx, g.Componente, g.Gate, r.Status)
	}
	return out, nil
}
