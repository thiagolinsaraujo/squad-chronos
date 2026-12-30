// Package perfil valida e sugere o .chronos/projeto.yaml de um produto (docs/squad/perfil-do-projeto.md).
package perfil

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/i18n"
)

// Componente é uma entrada de componentes[].
type Componente struct {
	ID                 string            `yaml:"id"`
	Caminho            string            `yaml:"caminho"`
	Ecossistema        string            `yaml:"ecossistema"`
	Framework          string            `yaml:"framework"`
	Arquitetura        string            `yaml:"arquitetura"`
	Build              string            `yaml:"build"`
	GerenciadorPacotes string            `yaml:"gerenciador_pacotes"`
	Comandos           map[string]string `yaml:"comandos"`
}

// Politicas é o bloco politicas do perfil.
type Politicas struct {
	GatesObrigatorios []string `yaml:"gates_obrigatorios"`
	GatesOpcionais    []string `yaml:"gates_opcionais"`
	LimiteIteracoes   int      `yaml:"limite_iteracoes"`
	BranchBase        string   `yaml:"branch_base"`
}

// Perfil é o conteúdo de .chronos/projeto.yaml (contratos não são validados aqui).
type Perfil struct {
	Versao      int          `yaml:"versao"`
	Projeto     string       `yaml:"projeto"`
	Descricao   string       `yaml:"descricao"`
	Componentes []Componente `yaml:"componentes"`
	Politicas   Politicas    `yaml:"politicas"`
	// Ataque liga o gate `ataque` (passo 8A, ADR 0009); nil deixa o produto sem ataque automatizado.
	Ataque *Ataque `yaml:"ataque"`
}

// Ataque é o bloco `ataque` do perfil: o que está exposto e como subir o ambiente efêmero que será atacado.
type Ataque struct {
	// Superficies são pastas ou arquivos, relativos à raiz: o ataque roda quando a story altera algum deles.
	Superficies []string `yaml:"superficies"`
	Subir       string   `yaml:"subir"`
	Derrubar    string   `yaml:"derrubar"`
	// Alvos são URLs do ambiente efêmero. Só loopback: a fábrica nunca ataca outra máquina.
	Alvos []string `yaml:"alvos"`
}

// AlvoLocal informa se a URL aponta para esta máquina (http ou https em loopback).
func AlvoLocal(alvo string) bool {
	u, err := url.Parse(alvo)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return false
	}
	if u.Hostname() == "localhost" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

// Problema é um achado da validação.
type Problema struct {
	Erro     bool
	Mensagem string
}

// Arquivo devolve o caminho do perfil dentro do repositório.
func Arquivo(repo string) string { return filepath.Join(repo, ".chronos", "projeto.yaml") }

// DirPacotes devolve onde ficam os pacotes fixados no produto.
func DirPacotes(repo string) string { return filepath.Join(repo, ".chronos", "ecossistemas") }

// Carregar lê o perfil do repositório.
func Carregar(repo string) (*Perfil, error) {
	b, err := os.ReadFile(Arquivo(repo))
	if err != nil {
		return nil, err
	}
	var p Perfil
	if err := yaml.Unmarshal(b, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

var idValido = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Validar aplica as regras de docs/squad/perfil-do-projeto.md.
func Validar(repo string, p *Perfil, pacotes []ecossistema.Pacote) []Problema {
	var ps []Problema
	erro := func(chave string, args ...any) { ps = append(ps, Problema{true, i18n.T(chave, args...)}) }
	aviso := func(chave string, args ...any) { ps = append(ps, Problema{false, i18n.T(chave, args...)}) }

	if p.Versao != 1 {
		erro("perfil.versao", p.Versao)
	}
	if strings.TrimSpace(p.Projeto) == "" {
		erro("perfil.projeto_vazio")
	}
	if len(p.Componentes) == 0 {
		erro("perfil.sem_componentes")
	}
	obrigatorios := p.Politicas.GatesObrigatorios
	if len(obrigatorios) == 0 {
		obrigatorios = ecossistema.GatesObrigatoriosPadrao
	}
	for _, g := range append(slices.Clone(obrigatorios), p.Politicas.GatesOpcionais...) {
		if !slices.Contains(ecossistema.Gates, g) {
			erro("perfil.gate_desconhecido", g)
		}
	}

	ids, caminhos := map[string]bool{}, map[string]bool{}
	for i, c := range p.Componentes {
		nome := c.ID
		if nome == "" {
			nome = fmt.Sprintf("#%d", i+1)
			erro("perfil.componente_sem_id", i+1)
		} else if !idValido.MatchString(c.ID) {
			erro("perfil.id_invalido", c.ID)
		}
		if ids[c.ID] && c.ID != "" {
			erro("perfil.id_duplicado", c.ID)
		}
		ids[c.ID] = true
		if c.Caminho == "" {
			erro("perfil.sem_caminho", nome)
		} else {
			if caminhos[c.Caminho] {
				erro("perfil.caminho_duplicado", c.Caminho)
			}
			caminhos[c.Caminho] = true
			if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(c.Caminho))); err != nil {
				aviso("perfil.caminho_inexistente", nome, c.Caminho)
			}
		}
		pac, ok := ecossistema.PorID(pacotes, c.Ecossistema)
		if !ok {
			erro("perfil.ecossistema_desconhecido", nome, c.Ecossistema)
			continue
		}
		if c.Arquitetura == "" {
			erro("perfil.sem_arquitetura", nome)
		} else if !slices.Contains(pac.Arquiteturas, c.Arquitetura) {
			erro("perfil.arquitetura_nao_suportada", nome, c.Arquitetura, pac.ID, strings.Join(pac.Arquiteturas, ", "))
		}
		if c.Framework != "" && !slices.Contains(pac.Frameworks, c.Framework) {
			aviso("perfil.framework_desconhecido", nome, c.Framework, pac.ID)
		}
		for g := range c.Comandos {
			if g != ecossistema.GateAtaque && !slices.Contains(ecossistema.Gates, g) {
				aviso("perfil.comando_gate_desconhecido", nome, g)
			}
		}
		cmds := ecossistema.Resolver(pac, []string{c.Framework, c.Build, c.GerenciadorPacotes}, c.Comandos)
		for _, g := range obrigatorios {
			if strings.TrimSpace(cmds[g]) == "" {
				erro("perfil.gate_sem_comando", nome, g)
			}
		}
	}
	if a := p.Ataque; a != nil {
		if len(a.Superficies) == 0 {
			erro("perfil.ataque_sem_superficies")
		}
		if strings.TrimSpace(a.Subir) == "" || strings.TrimSpace(a.Derrubar) == "" {
			erro("perfil.ataque_sem_ambiente")
		}
		if len(a.Alvos) == 0 {
			erro("perfil.ataque_sem_alvos")
		}
		for _, alvo := range a.Alvos {
			if !AlvoLocal(alvo) {
				erro("perfil.ataque_alvo_externo", alvo)
			}
		}
	}
	return ps
}

// TemErro informa se algum problema é bloqueante.
func TemErro(ps []Problema) bool {
	return slices.ContainsFunc(ps, func(p Problema) bool { return p.Erro })
}

// Sugerir monta o texto de um projeto.yaml a partir da detecção, com comentários para revisão.
func Sugerir(repo string, cands []ecossistema.Candidato, pacotes []ecossistema.Pacote) string {
	var b strings.Builder
	projeto := slug(filepath.Base(absoluto(repo)))
	fmt.Fprintf(&b, "# %s\n# %s\nversao: 1\nprojeto: %s\n", i18n.T("perfil.sugestao.cabecalho"), i18n.T("perfil.sugestao.revisar"), projeto)
	if len(cands) == 0 {
		fmt.Fprintf(&b, "# %s\ncomponentes: []\n", i18n.T("perfil.sugestao.nada"))
	} else {
		b.WriteString("componentes:\n")
		usados := map[string]bool{}
		for _, c := range cands {
			id := projeto
			if c.Caminho != "." {
				id = slug(filepath.Base(c.Caminho))
			}
			if id == "" {
				id = c.Pacote
			}
			base := id
			for n := 2; usados[id]; n++ {
				id = fmt.Sprintf("%s-%d", base, n)
			}
			usados[id] = true
			pac, _ := ecossistema.PorID(pacotes, c.Pacote)
			fmt.Fprintf(&b, "  - id: %s\n    caminho: %s\n    ecossistema: %s", id, c.Caminho, c.Pacote)
			if len(c.Alternativas) > 0 {
				fmt.Fprintf(&b, "   # %s", i18n.T("perfil.sugestao.alternativas", strings.Join(c.Alternativas, ", ")))
			}
			fmt.Fprintf(&b, "\n    # framework: %s   # %s\n", strings.Join(pac.Frameworks, " | "), i18n.T("perfil.sugestao.framework"))
			fmt.Fprintf(&b, "    arquitetura: %s   # %s\n", pac.ArquiteturaPadrao, i18n.T("perfil.sugestao.arquitetura"))
		}
	}
	fmt.Fprintf(&b, "politicas:\n  gates_obrigatorios: [%s]\n  gates_opcionais: [testar_integracao, testar_e2e, arquitetura]\n  limite_iteracoes: 2\n  branch_base: main\n",
		strings.Join(ecossistema.GatesObrigatoriosPadrao, ", "))
	return b.String()
}

func absoluto(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

var naoSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(naoSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}
