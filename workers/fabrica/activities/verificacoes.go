package activities

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/i18n"
	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// ExecutarVerificacoes roda os gates de qualidade dos componentes afetados (docs/squad/README.md).
//
// Quem roda é a fábrica, não a IA: o resultado é o código de saída de cada comando do perfil.
// Gate vermelho não é erro da activity; volta no resultado para o workflow decidir.
// Configuração incompleta reprova sem rodar gate nenhum: ausência de verificação não é aprovação.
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
	if causas := problemasDoPlano(in.Worktree, p, pacotes, in.Componentes); len(causas) > 0 {
		return planoRecusado(p, in.Componentes, causas), nil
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
	// Só os componentes do plano: os demais podem ainda não existir (greenfield).
	if causas := caminhosInvalidos(in.Worktree, p, componentes); len(causas) > 0 {
		return planoRecusado(p, componentes, causas), nil
	}

	out := domain.SaidaVerificacoes{Aprovado: true, Componentes: componentes}
	falhou := map[string]bool{}
	for _, g := range domain.PlanoDeGates(p, pacotes, componentes) {
		r := domain.ResultadoGate{Componente: g.Componente, Gate: g.Gate, Comando: g.Comando, Obrigatorio: g.Obrigatorio}
		switch {
		case falhou[g.Componente]:
			r.Status = domain.GatePulado
		case g.Comando == "":
			// Defesa: problemasDoPlano já recusa este caso, e `sh -c ""` sairia com 0.
			// Gate obrigatório sem comando nunca é pulado em silêncio (perfil-do-projeto.md).
			r.Status, r.Saida = domain.GateFalhou, "gate obrigatório sem comando no perfil nem no pacote"
		default:
			dir, err := dentro(in.Worktree, g.Caminho)
			if err != nil {
				return out, definitivo(domain.ErroPerfilInvalido, err)
			}
			nome, args := adapters.Shell(g.Comando)
			saida, err := adapters.Rodar(ctx, adapters.Execucao{
				Dir: filepath.Clean(dir), Nome: nome, Args: args, LimiteSaida: limiteBrutoGate,
				Env:   []string{"CI=true"},
				Pulso: func(d time.Duration) { pulso(ctx, g.Componente, g.Gate, int(d.Seconds())) },
			})
			if err != nil {
				return out, err
			}
			r.DuracaoMs, r.Saida = saida.Duracao.Milliseconds(), domain.Cauda(domain.LimparSaida(semLinhaCortada(saida.Saida)), limiteSaidaGate)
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

// A saída de um gate vermelho vai para o histórico e para o prompt de correção. Guarda-se uma cauda
// bruta maior, limpa de ANSI, progresso e repetições, e só então cortada: mais conteúdo útil no mesmo espaço.
const (
	limiteBrutoGate = 16000
	limiteSaidaGate = 4000
)

// semLinhaCortada tira a primeira linha de uma cauda cortada no meio: ela costuma ser um pedaço de
// linha ou de sequência ANSI, que a limpeza não reconhece.
func semLinhaCortada(s string) string {
	if !strings.HasPrefix(s, "…") {
		return s
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return "…" + s[i:]
	}
	return s
}

// problemasDoPlano lista o que impede um plano de gates completo: erros do perfil e componentes pedidos que não existem.
func problemasDoPlano(raiz string, p *perfil.Perfil, pacotes []ecossistema.Pacote, pedidos []string) []string {
	var causas []string
	for _, pr := range perfil.Validar(raiz, p, pacotes) {
		if pr.Erro {
			causas = append(causas, pr.Mensagem)
		}
	}
	for i, id := range pedidos {
		if !noPerfil(p, id) && !slices.Contains(pedidos[:i], id) {
			causas = append(causas, i18n.T("fabrica.componente_inexistente", id))
		}
	}
	return causas
}

// caminhosInvalidos lista os componentes do plano cujo caminho não é uma pasta dentro do worktree.
func caminhosInvalidos(raiz string, p *perfil.Perfil, componentes []string) []string {
	var causas []string
	for _, c := range p.Componentes {
		if !slices.Contains(componentes, c.ID) {
			continue
		}
		if dir, err := dentro(raiz, c.Caminho); err != nil || !ehPasta(dir) {
			causas = append(causas, i18n.T("fabrica.caminho_invalido", c.ID, c.Caminho))
		}
	}
	return causas
}

func ehPasta(caminho string) bool {
	info, err := os.Stat(caminho)
	return err == nil && info.IsDir()
}

func noPerfil(p *perfil.Perfil, id string) bool {
	return slices.ContainsFunc(p.Componentes, func(c perfil.Componente) bool { return c.ID == id })
}

// O YAML é editável pela IA: a recusa precisa caber no payload do Temporal e no contexto de correção.
const (
	maximoCausas    = 10
	maximoPorCausa  = 300
	sufixoTruncagem = "…"
)

// planoRecusado devolve a configuração incompleta como gate vermelho, para o problema seguir o caminho dos demais.
func planoRecusado(p *perfil.Perfil, componentes, causas []string) domain.SaidaVerificacoes {
	// O workflow publica esta lista no search attribute Componente: só entra id que existe.
	var validos []string
	for _, id := range componentes {
		if noPerfil(p, id) {
			validos = append(validos, id)
		}
	}
	return domain.SaidaVerificacoes{Componentes: validos, Gates: []domain.ResultadoGate{{
		Componente: domain.ComponenteDoPerfil, Gate: domain.GateConfiguracao, Obrigatorio: true,
		Status: domain.GateFalhou, Saida: resumirCausas(causas),
	}}}
}

func resumirCausas(causas []string) string {
	var linhas []string
	for _, c := range causas[:min(len(causas), maximoCausas)] {
		if len(c) > maximoPorCausa {
			c = strings.ToValidUTF8(c[:maximoPorCausa], "") + sufixoTruncagem
		}
		linhas = append(linhas, c)
	}
	if resto := len(causas) - maximoCausas; resto > 0 {
		linhas = append(linhas, i18n.T("fabrica.causas_omitidas", resto))
	}
	return strings.Join(linhas, "\n")
}
