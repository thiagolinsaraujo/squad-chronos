package activities

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/i18n"
	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/domain"
)

const caminhoPerfil = ".chronos/projeto.yaml"

func problemas(ps []perfil.Problema) []domain.Problema {
	var out []domain.Problema
	for _, p := range ps {
		out = append(out, domain.Problema{Erro: p.Erro, Mensagem: p.Mensagem})
	}
	return out
}

// CarregarPerfil lê o perfil do produto no commit atual do repositório e devolve o que os workflows usam.
func (a *Atividades) CarregarPerfil(ctx context.Context, in domain.EntradaRepositorio) (domain.ResumoPerfil, error) {
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return domain.ResumoPerfil{}, definitivo(domain.ErroRepositorio, err)
	}
	b, err := a.Git.Mostrar(ctx, repo, "HEAD", caminhoPerfil)
	if err != nil {
		return domain.ResumoPerfil{}, definitivo(domain.ErroPerfilAusente, errors.New("o produto não tem .chronos/projeto.yaml no commit atual; rode o onboarding"))
	}
	var p perfil.Perfil
	if err := yaml.Unmarshal(b, &p); err != nil {
		return domain.ResumoPerfil{}, definitivo(domain.ErroPerfilInvalido, err)
	}
	pacotes, err := a.pacotesDoProduto(repo)
	if err != nil {
		return domain.ResumoPerfil{}, err
	}
	if ps := perfil.Validar(repo, &p, pacotes); perfil.TemErro(ps) {
		var msgs []string
		for _, x := range ps {
			if x.Erro {
				msgs = append(msgs, x.Mensagem)
			}
		}
		return domain.ResumoPerfil{}, definitivo(domain.ErroPerfilInvalido, errors.New(strings.Join(msgs, "; ")))
	}
	return domain.ResumirPerfil(&p, pacotes), nil
}

// DetectarEcossistema sugere o perfil de um produto a partir dos marcadores do repositório (fase 0).
// Se o perfil já existe, devolve o conteúdo dele com os problemas de validação.
func (a *Atividades) DetectarEcossistema(ctx context.Context, in domain.EntradaRepositorio) (domain.SaidaDeteccao, error) {
	repo, err := a.Git.Repositorio(ctx, in.Repositorio, in.Projeto)
	if err != nil {
		return domain.SaidaDeteccao{}, definitivo(domain.ErroRepositorio, err)
	}
	pacotes, err := ecossistema.Carregar(a.DirPacotes)
	if err != nil || len(pacotes) == 0 {
		return domain.SaidaDeteccao{}, fmt.Errorf("pacotes de ecossistema indisponíveis em %s: %v", a.DirPacotes, err)
	}
	out := domain.SaidaDeteccao{BranchBase: a.Git.RamoAtual(ctx, repo)}
	if out.BranchBase == "" {
		out.BranchBase = domain.BranchBasePadrao
	}
	if b, err := a.Git.Mostrar(ctx, repo, "HEAD", caminhoPerfil); err == nil {
		out.PerfilExistente, out.PerfilSugerido = true, string(b)
		var p perfil.Perfil
		if err := yaml.Unmarshal(b, &p); err != nil {
			out.Problemas = []domain.Problema{{Erro: true, Mensagem: err.Error()}}
			return out, nil
		}
		if p.Politicas.BranchBase != "" {
			out.BranchBase = p.Politicas.BranchBase
		}
		out.Problemas = problemas(perfil.Validar(repo, &p, pacotes))
		for _, c := range p.Componentes {
			out.Componentes = append(out.Componentes, c.ID)
		}
		return out, nil
	}
	cands, err := ecossistema.Detectar(repo, pacotes)
	if err != nil {
		return out, err
	}
	sugestao := perfil.Sugerir(repo, cands, pacotes)
	if in.Projeto != "" {
		sugestao = trocarLinha(sugestao, "projeto: ", "projeto: "+domain.Slug(in.Projeto))
	}
	out.PerfilSugerido = trocarLinha(sugestao, "  branch_base: ", "  branch_base: "+out.BranchBase)
	for _, c := range cands {
		out.Componentes = append(out.Componentes, c.Caminho+" ("+c.Pacote+")")
	}
	return out, nil
}

// trocarLinha substitui a primeira linha que começa com o prefixo.
func trocarLinha(texto, prefixo, nova string) string {
	linhas := strings.Split(texto, "\n")
	for i, l := range linhas {
		if strings.HasPrefix(l, prefixo) {
			linhas[i] = nova
			break
		}
	}
	return strings.Join(linhas, "\n")
}

// GravarPerfil valida e grava o perfil no worktree, fixa os pacotes usados em .chronos/ecossistemas
// e cria os overrides do BMAD que levam esse contexto aos agentes (docs/squad/README.md).
// Perfil com erro não grava nada: os problemas voltam para uma pessoa corrigir.
func (a *Atividades) GravarPerfil(ctx context.Context, in domain.EntradaGravarPerfil) (domain.SaidaGravarPerfil, error) {
	var p perfil.Perfil
	if err := yaml.Unmarshal([]byte(in.Conteudo), &p); err != nil {
		return domain.SaidaGravarPerfil{Problemas: []domain.Problema{{Erro: true, Mensagem: err.Error()}}}, nil
	}
	pacotes, err := ecossistema.Carregar(a.DirPacotes)
	if err != nil || len(pacotes) == 0 {
		return domain.SaidaGravarPerfil{}, fmt.Errorf("pacotes de ecossistema indisponíveis em %s: %v", a.DirPacotes, err)
	}
	ps := perfil.Validar(in.Worktree, &p, pacotes)
	out := domain.SaidaGravarPerfil{Problemas: problemas(ps)}
	if perfil.TemErro(ps) {
		return out, nil
	}

	gravar := func(relativo string, conteudo []byte) error {
		destino := filepath.Join(in.Worktree, filepath.FromSlash(relativo))
		if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
			return err
		}
		if atual, err := os.ReadFile(destino); err == nil && string(atual) == string(conteudo) {
			return nil
		}
		out.Arquivos = append(out.Arquivos, relativo)
		return os.WriteFile(destino, conteudo, 0o644)
	}
	conteudo := in.Conteudo
	if !strings.HasSuffix(conteudo, "\n") {
		conteudo += "\n"
	}
	if err := gravar(caminhoPerfil, []byte(conteudo)); err != nil {
		return out, err
	}
	usados := map[string]bool{}
	for _, c := range p.Componentes {
		if usados[c.Ecossistema] {
			continue
		}
		usados[c.Ecossistema] = true
		b, err := os.ReadFile(filepath.Join(a.DirPacotes, c.Ecossistema+".md"))
		if err != nil {
			return out, err
		}
		if err := gravar(".chronos/ecossistemas/"+c.Ecossistema+".md", b); err != nil {
			return out, err
		}
	}
	if existe(filepath.Join(in.Worktree, "_bmad")) {
		overrides := overridesBMAD()
		nomes := make([]string, 0, len(overrides))
		for nome := range overrides {
			nomes = append(nomes, nome)
		}
		sort.Strings(nomes)
		for _, nome := range nomes {
			texto := overrides[nome]
			relativo := "_bmad/custom/" + nome + ".toml"
			atual, err := os.ReadFile(filepath.Join(in.Worktree, filepath.FromSlash(relativo)))
			if err == nil && !strings.HasPrefix(string(atual), marcaGerenciado) {
				// Override escrito pela equipe: a fábrica não mexe.
				out.Problemas = append(out.Problemas, domain.Problema{Mensagem: i18n.T("fabrica.override_mantido", relativo)})
				continue
			}
			if err := gravar(relativo, []byte(texto)); err != nil {
				return out, err
			}
		}
	}
	out.Gravado = true
	return out, nil
}

const marcaGerenciado = "# chronos:managed"

const fatosProduto = `  "file:{project-root}/.chronos/projeto.yaml",
  "file:{project-root}/.chronos/ecossistemas/*.md",
`

// overridesBMAD devolve os arquivos de _bmad/custom que apontam os skills para o perfil e os pacotes.
// Cada arquivo começa com a marca de gerenciado; sem ela, a fábrica entende que a equipe assumiu o arquivo.
func overridesBMAD() map[string]string {
	cabecalho := marcaGerenciado + " — written by the chronos onboarding. Remove this line to keep manual edits.\n"
	fluxo := func(fatos string, extra string) string {
		return cabecalho + "[workflow]\npersistent_facts = [\n" + fatosProduto + fatos + "]\n" + extra
	}
	return map[string]string{
		"bmad-architecture": fluxo(`  "Close ecosystem, framework and architecture for every component in .chronos/projeto.yaml. Architecture ids come from the ecosystem package (arquiteturas).",
`, ""),
		"bmad-create-epics-and-stories": fluxo(`  "Every story names the component(s) of .chronos/projeto.yaml it changes. A story that crosses components has acceptance criteria for both sides of the contract.",
`, ""),
		"bmad-build": fluxo(`  "Follow the ecosystem package of the component you change (conventions, structure, tests). The pipeline runs the component quality gates after you finish; run them yourself before concluding.",
`, ""),
		"bmad-build-auto": fluxo(`  "Follow the ecosystem package of the component you change (conventions, structure, tests). The pipeline runs the component quality gates after you finish; run them yourself before concluding.",
`, "on_complete = '''\n"+domain.OnCompleteBuildAuto+"\n'''\n"),
		"bmad-code-review": fluxo(`  "Apply the review checklist of the ecosystem package of each changed component and the dependency rule of its declared architecture. Lint, build and tests are already green: spend the review on design and business rules.",
`, ""),
	}
}
