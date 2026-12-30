package activities

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// Gate `ataque` (passo 8A, ADR 0009). Perfil, pacotes e comandos vêm sempre do commit base da story:
// quem implementa não consegue trocar alvo, superfície ou comando no próprio ramo.

// perfilDaBase lê o perfil no commit base; nil quando ele não existe ou não declara `ataque`.
func (a *Atividades) perfilDaBase(ctx context.Context, in domain.EntradaAtaque) (*perfil.Perfil, []ecossistema.Pacote, error) {
	if in.CommitBase == "" || !existe(in.Worktree) {
		return nil, nil, definitivo(domain.ErroEntradaInvalida, errors.New("worktree e commitBase são obrigatórios"))
	}
	b, err := a.Git.Mostrar(ctx, in.Worktree, in.CommitBase, caminhoPerfil)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var p perfil.Perfil
	if err := yaml.Unmarshal(b, &p); err != nil {
		return nil, nil, definitivo(domain.ErroPerfilInvalido, err)
	}
	if p.Ataque == nil {
		return nil, nil, nil
	}
	var pacotes []ecossistema.Pacote
	for _, arq := range a.Git.Listar(ctx, in.Worktree, in.CommitBase, ".chronos/ecossistemas") {
		b, err := a.Git.Mostrar(ctx, in.Worktree, in.CommitBase, arq)
		if err != nil || path.Ext(arq) != ".md" {
			continue
		}
		pac, err := ecossistema.ParseFrontmatter(b)
		if err != nil {
			return nil, nil, definitivo(domain.ErroPerfilInvalido, fmt.Errorf("%s: %w", arq, err))
		}
		pacotes = append(pacotes, pac)
	}
	if len(pacotes) == 0 {
		if pacotes, err = ecossistema.Carregar(a.DirPacotes); err != nil {
			return nil, nil, err
		}
	}
	for _, pr := range perfil.Validar(in.Worktree, &p, pacotes) {
		if pr.Erro {
			return nil, nil, definitivo(domain.ErroPerfilInvalido, errors.New(pr.Mensagem))
		}
	}
	return &p, pacotes, nil
}

// naSuperficie informa se o arquivo é, ou está dentro de, uma das superfícies declaradas.
func naSuperficie(superficies []string, arquivo string) bool {
	return slices.ContainsFunc(superficies, func(s string) bool {
		s = strings.TrimPrefix(path.Clean("/"+s), "/")
		return s == "" || arquivo == s || strings.HasPrefix(arquivo, s+"/")
	})
}

// PrepararAtaque decide se a story mexeu em superfície exposta e, se mexeu, sobe o ambiente efêmero.
func (a *Atividades) PrepararAtaque(ctx context.Context, in domain.EntradaAtaque) (domain.SaidaPrepararAtaque, error) {
	p, pacotes, err := a.perfilDaBase(ctx, in)
	if err != nil || p == nil {
		return domain.SaidaPrepararAtaque{}, err
	}
	alterados, err := a.Git.ArquivosAlterados(ctx, in.Worktree, in.CommitBase)
	if err != nil {
		return domain.SaidaPrepararAtaque{}, err
	}
	var expostos []string
	for _, arq := range alterados {
		if naSuperficie(p.Ataque.Superficies, arq) {
			expostos = append(expostos, arq)
		}
	}
	if len(expostos) == 0 {
		return domain.SaidaPrepararAtaque{}, nil
	}
	saida, err := a.comandoDoAmbiente(ctx, in.Worktree, p.Ataque.Subir)
	if err != nil {
		return domain.SaidaPrepararAtaque{}, err
	}
	if saida.Codigo != 0 {
		return domain.SaidaPrepararAtaque{}, definitivo(domain.ErroAmbienteAtaque,
			fmt.Errorf("o ambiente não subiu (código %d): %s", saida.Codigo, domain.Cauda(domain.LimparSaida(saida.Saida), 1500)))
	}
	if err := adapters.EsperarAlvos(ctx, p.Ataque.Alvos, 2*time.Minute, func() { pulso(ctx, "alvos") }); err != nil {
		return domain.SaidaPrepararAtaque{}, definitivo(domain.ErroAmbienteAtaque, err)
	}
	return domain.SaidaPrepararAtaque{
		Aplicavel: true, Alvos: p.Ataque.Alvos, Arquivos: expostos[:min(len(expostos), 50)],
		Componentes: domain.ComponentesAfetados(domain.ResumirPerfil(p, pacotes).Componentes, expostos),
	}, nil
}

func (a *Atividades) comandoDoAmbiente(ctx context.Context, dir, comando string) (adapters.SaidaProcesso, error) {
	nome, args := adapters.Shell(comando)
	return adapters.Rodar(ctx, adapters.Execucao{
		Dir: dir, Nome: nome, Args: args, Env: []string{"CI=true"},
		Pulso: func(d time.Duration) { pulso(ctx, int(d.Seconds())) },
	})
}

// DerrubarAmbiente encerra o ambiente efêmero. Repetir é seguro se o comando do produto for (ex.: `compose down`).
func (a *Atividades) DerrubarAmbiente(ctx context.Context, in domain.EntradaAtaque) error {
	p, _, err := a.perfilDaBase(ctx, in)
	if err != nil || p == nil {
		return err
	}
	saida, err := a.comandoDoAmbiente(ctx, in.Worktree, p.Ataque.Derrubar)
	if err == nil && saida.Codigo != 0 {
		err = fmt.Errorf("código %d: %s", saida.Codigo, domain.Cauda(domain.LimparSaida(saida.Saida), 1500))
	}
	return err
}

// VarrerAlvos roda o comando do gate `ataque` (DAST ou fuzz) de cada componente que o define.
// O comando recebe CHRONOS_ALVOS e grava SARIF em CHRONOS_RELATORIO. Sem relatório válido, a varredura
// falhou, e scanner com erro bloqueia (ADR 0009): vira erro da activity, nunca lista vazia.
func (a *Atividades) VarrerAlvos(ctx context.Context, in domain.EntradaAtaque) (domain.SaidaVarredura, error) {
	p, pacotes, err := a.perfilDaBase(ctx, in)
	if err != nil || p == nil {
		return domain.SaidaVarredura{}, err
	}
	var out domain.SaidaVarredura
	for _, c := range p.Componentes {
		if !slices.Contains(in.Componentes, c.ID) {
			continue
		}
		pac, _ := ecossistema.PorID(pacotes, c.Ecossistema)
		cmd := strings.TrimSpace(ecossistema.Resolver(pac, []string{c.Framework, c.Build, c.GerenciadorPacotes}, c.Comandos)[ecossistema.GateAtaque])
		if cmd == "" {
			continue
		}
		dir, err := dentro(in.Worktree, c.Caminho)
		if err != nil {
			return out, definitivo(domain.ErroPerfilInvalido, err)
		}
		vs, err := varrer(ctx, dir, cmd, p.Ataque.Alvos)
		if err != nil {
			return out, definitivo(domain.ErroAmbienteAtaque, fmt.Errorf("varredura do componente %s: %w", c.ID, err))
		}
		out.Achados = append(out.Achados, vs...)
	}
	return out, nil
}

func varrer(ctx context.Context, dir, comando string, alvos []string) ([]domain.Vulnerabilidade, error) {
	tmp, err := os.MkdirTemp("", "chronos-ataque-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	relatorio := filepath.Join(tmp, "relatorio.sarif")
	nome, args := adapters.Shell(comando)
	saida, err := adapters.Rodar(ctx, adapters.Execucao{
		Dir: dir, Nome: nome, Args: args,
		Env:   []string{"CI=true", "CHRONOS_ALVOS=" + strings.Join(alvos, " "), "CHRONOS_RELATORIO=" + relatorio},
		Pulso: func(d time.Duration) { pulso(ctx, int(d.Seconds())) },
	})
	if err != nil {
		return nil, err
	}
	fim := domain.Cauda(domain.LimparSaida(saida.Saida), 1000)
	b, err := os.ReadFile(relatorio)
	if err != nil {
		return nil, fmt.Errorf("sem relatório (código %d): %s", saida.Codigo, fim)
	}
	vs, err := domain.LerSARIF(b)
	if err != nil {
		return nil, fmt.Errorf("relatório inválido: %w", err)
	}
	// Muitas ferramentas saem com erro quando acham algo; sem achado, código diferente de zero é falha.
	if saida.Codigo != 0 && len(vs) == 0 {
		return nil, fmt.Errorf("código %d sem achados: %s", saida.Codigo, fim)
	}
	return vs, nil
}

// DispararRequisicoes executa as requisições do agente atacante contra os alvos em loopback.
func (a *Atividades) DispararRequisicoes(ctx context.Context, in domain.EntradaDisparo) (domain.SaidaDisparo, error) {
	var out domain.SaidaDisparo
	for _, r := range in.Requisicoes {
		out.Respostas = append(out.Respostas, adapters.Disparar(ctx, in.Alvos, []domain.RequisicaoAtaque{r})...)
		pulso(ctx, r.ID)
	}
	return out, ctx.Err()
}
