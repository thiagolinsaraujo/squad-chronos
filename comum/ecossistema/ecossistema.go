// Package ecossistema lê os pacotes de docs/ecossistemas (ADR 0004): frontmatter, requisitos e detecção.
package ecossistema

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Gates são os nomes padronizados de gate (docs/squad/README.md).
var Gates = []string{"instalar", "formatar", "lint", "tipos", "build", "testar", "testar_integracao", "testar_e2e", "arquitetura", "seguranca"}

// GateAtaque é o gate do passo 8A (ADR 0009). Fica fora de Gates porque não roda com os demais: quem o liga
// é o bloco `ataque` do perfil, e o comando (opcional, uma varredura com relatório SARIF) vem do pacote ou do perfil.
const GateAtaque = "ataque"

// GatesObrigatoriosPadrao vale quando o perfil não define politicas.gates_obrigatorios.
var GatesObrigatoriosPadrao = []string{"instalar", "formatar", "lint", "build", "testar", "seguranca"}

// Pacote é o frontmatter de um pacote de ecossistema.
type Pacote struct {
	ID                 string              `yaml:"id"`
	Nome               string              `yaml:"nome"`
	Marcadores         []string            `yaml:"marcadores"`
	MarcadoresConteudo map[string][]string `yaml:"marcadores_conteudo"`
	Frameworks         []string            `yaml:"frameworks"`
	Requisitos         []string            `yaml:"requisitos_worker"`
	// Ambiente é o sufixo de fila exigido pelo pacote (ex.: "macos" → ia-claude-macos); vazio usa a fila comum (ADR 0006).
	Ambiente          string                       `yaml:"ambiente_worker"`
	Arquiteturas      []string                     `yaml:"arquiteturas"`
	ArquiteturaPadrao string                       `yaml:"arquitetura_padrao"`
	Comandos          map[string]string            `yaml:"comandos"`
	Variantes         map[string]map[string]string `yaml:"variantes"`
	// Grafo diz como ler as dependências entre arquivos (contexto em grafos, ADR 0011); vazio deixa o componente fora do grafo.
	Grafo Grafo `yaml:"grafo"`
}

// Grafo é o bloco `grafo` do pacote: quais arquivos entram e como achar o que cada um importa.
type Grafo struct {
	Extensoes []string `yaml:"extensoes"`
	// Importa são expressões regulares (RE2) aplicadas linha a linha; o primeiro grupo é o alvo do import.
	Importa []string `yaml:"importa"`
}

// ParseFrontmatter extrai e decodifica o bloco YAML entre os marcadores `---`.
func ParseFrontmatter(b []byte) (Pacote, error) {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return Pacote{}, errors.New("no frontmatter")
	}
	fim := bytes.Index(b[4:], []byte("\n---\n"))
	if fim < 0 {
		return Pacote{}, errors.New("unterminated frontmatter")
	}
	var p Pacote
	if err := yaml.Unmarshal(b[4:4+fim], &p); err != nil {
		return Pacote{}, err
	}
	if p.ID == "" {
		return Pacote{}, errors.New("missing id")
	}
	return p, nil
}

// Carregar lê todos os pacotes de um diretório, em ordem de id.
func Carregar(dir string) ([]Pacote, error) {
	arquivos, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	var ps []Pacote
	for _, a := range arquivos {
		if strings.EqualFold(filepath.Base(a), "README.md") {
			continue
		}
		b, err := os.ReadFile(a)
		if err != nil {
			return nil, err
		}
		p, err := ParseFrontmatter(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(a), err)
		}
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].ID < ps[j].ID })
	return ps, nil
}

// PorID procura um pacote pelo id.
func PorID(ps []Pacote, id string) (Pacote, bool) {
	for _, p := range ps {
		if p.ID == id {
			return p, true
		}
	}
	return Pacote{}, false
}

// Resolver aplica variantes (framework, build, gerenciador) e sobrescritas do perfil sobre os comandos do pacote.
func Resolver(p Pacote, variantes []string, sobrescritas map[string]string) map[string]string {
	r := map[string]string{}
	for k, v := range p.Comandos {
		r[k] = v
	}
	for _, nome := range variantes {
		for k, v := range p.Variantes[nome] {
			r[k] = v
		}
	}
	for k, v := range sobrescritas {
		r[k] = v
	}
	return r
}

// Requisito é uma entrada de requisitos_worker já interpretada.
type Requisito struct {
	Texto        string
	Opcional     bool       // tinha observação entre parênteses: falta vira aviso
	Alternativas [][]string // "a+b ou c" → [[a b] [c]]
}

// ParseRequisito interpreta textos como "jdk>=21", "macos+xcode (build iOS)" ou "terraform>=1.6 ou opentofu".
func ParseRequisito(s string) Requisito {
	r := Requisito{Texto: strings.TrimSpace(s)}
	base := r.Texto
	if i := strings.Index(base, "("); i >= 0 {
		r.Opcional = true
		base = base[:i]
	}
	for _, alt := range strings.Split(base, " ou ") {
		var nomes []string
		for _, n := range strings.Split(alt, "+") {
			n = strings.TrimSpace(n)
			if i := strings.IndexAny(n, "<>= "); i >= 0 {
				n = n[:i]
			}
			if n != "" {
				nomes = append(nomes, n)
			}
		}
		if len(nomes) > 0 {
			r.Alternativas = append(r.Alternativas, nomes)
		}
	}
	return r
}

// Verificacao é o resultado de checar um requisito na máquina.
type Verificacao struct {
	Requisito
	Atendido bool
	Manual   bool // não dá para verificar automaticamente
}

var binarios = map[string][]string{
	"jdk": {"java"}, "python": {"python3", "python"}, "dotnet-sdk": {"dotnet"}, "rust-stable": {"cargo"},
	"bundler": {"bundle"}, "xcode": {"xcodebuild"}, "flutter-sdk": {"flutter"}, "opentofu": {"tofu"},
}

var manuais = map[string]bool{"playwright-browsers": true, "emulador-android": true, "simulador-ios": true}

func checar(nome string) (ok, manual bool) {
	switch {
	case nome == "macos":
		return runtime.GOOS == "darwin", false
	case nome == "android-sdk":
		return os.Getenv("ANDROID_HOME") != "" || os.Getenv("ANDROID_SDK_ROOT") != "", false
	case manuais[nome]:
		return false, true
	}
	cands := binarios[nome]
	if cands == nil {
		cands = []string{nome}
	}
	for _, b := range cands {
		if _, err := exec.LookPath(b); err == nil {
			return true, false
		}
	}
	return false, false
}

// VerificarRequisitos checa cada requisito do pacote. Versões mínimas não são verificadas.
func VerificarRequisitos(p Pacote) []Verificacao {
	var vs []Verificacao
	for _, s := range p.Requisitos {
		v := Verificacao{Requisito: ParseRequisito(s), Manual: true}
		for _, alt := range v.Alternativas {
			todos := true
			for _, n := range alt {
				ok, manual := checar(n)
				v.Manual = v.Manual && manual
				todos = todos && ok
			}
			v.Atendido = v.Atendido || todos
		}
		vs = append(vs, v)
	}
	return vs
}

// Candidato é um componente sugerido pela detecção.
type Candidato struct {
	Caminho      string // relativo à raiz, com "/"; "." para a raiz
	Pacote       string
	Pontos       int
	Alternativas []string // outros pacotes com a mesma pontuação
}

var ignorados = map[string]bool{
	"node_modules": true, "vendor": true, "target": true, "build": true, "dist": true, "bin": true, "obj": true,
	"Pods": true, "_bmad": true, "_bmad-output": true, "coverage": true, "__pycache__": true,
}

// Detectar procura marcadores na raiz e em até dois níveis de subpastas (ver docs/ecossistemas/README.md).
func Detectar(raiz string, ps []Pacote) ([]Candidato, error) {
	var cands []Candidato
	nivel := []string{"."}
	for profundidade := 0; profundidade <= 2 && len(nivel) > 0; profundidade++ {
		var proximo []string
		for _, rel := range nivel {
			dir := filepath.Join(raiz, filepath.FromSlash(rel))
			if c, ok := avaliar(dir, rel, ps); ok && !cobertoPorAncestral(cands, c) {
				cands = append(cands, c)
			}
			entradas, err := os.ReadDir(dir)
			if err != nil {
				if rel == "." {
					return nil, err
				}
				continue
			}
			for _, e := range entradas {
				if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !ignorados[e.Name()] {
					proximo = append(proximo, path(rel, e.Name()))
				}
			}
		}
		sort.Strings(proximo)
		nivel = proximo
	}
	return cands, nil
}

func path(rel, nome string) string {
	if rel == "." {
		return nome
	}
	return rel + "/" + nome
}

func avaliar(dir, rel string, ps []Pacote) (Candidato, bool) {
	melhor := Candidato{Caminho: rel}
	for _, p := range ps {
		pts := pontuar(dir, p)
		switch {
		case pts == 0:
		case pts > melhor.Pontos:
			melhor.Pacote, melhor.Pontos, melhor.Alternativas = p.ID, pts, nil
		case pts == melhor.Pontos:
			melhor.Alternativas = append(melhor.Alternativas, p.ID)
		}
	}
	return melhor, melhor.Pontos > 0
}

// pontuar: 1 se algum marcador existe na pasta, 3 se também casa um marcador de conteúdo.
func pontuar(dir string, p Pacote) int {
	casou := false
	for _, m := range p.Marcadores {
		if achados, _ := filepath.Glob(filepath.Join(dir, m)); len(achados) > 0 {
			casou = true
			break
		}
	}
	if !casou {
		return 0
	}
	for arquivo, termos := range p.MarcadoresConteudo {
		b, err := os.ReadFile(filepath.Join(dir, arquivo))
		if err != nil {
			continue
		}
		for _, t := range termos {
			alvo := t
			if strings.HasSuffix(arquivo, ".json") {
				alvo = `"` + t + `"`
			}
			if bytes.Contains(b, []byte(alvo)) {
				return 3
			}
		}
	}
	return 1
}

func cobertoPorAncestral(cands []Candidato, c Candidato) bool {
	for _, a := range cands {
		if a.Pacote == c.Pacote && (a.Caminho == "." || strings.HasPrefix(c.Caminho, a.Caminho+"/")) {
			return true
		}
	}
	return false
}
