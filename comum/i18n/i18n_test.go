package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var verbo = regexp.MustCompile(`%(\[\d+\])?[a-z]`)

func TestCatalogosTemAsMesmasChaves(t *testing.T) {
	base := Chaves(fallback)
	for _, id := range Suportados {
		if got := Chaves(id); !slices.Equal(got, base) {
			faltam, sobram := diferenca(base, got), diferenca(got, base)
			t.Errorf("%s: faltam %v, sobram %v", id, faltam, sobram)
		}
	}
}

func TestCatalogosTemOsMesmosArgumentos(t *testing.T) {
	for _, k := range Chaves(fallback) {
		ref, _ := Texto(fallback, k)
		for _, id := range Suportados {
			s, _ := Texto(id, k)
			if a, b := len(verbo.FindAllString(ref, -1)), len(verbo.FindAllString(s, -1)); a != b {
				t.Errorf("%s/%s: %d argumentos, en tem %d", id, k, b, a)
			}
		}
	}
}

var (
	literal     = regexp.MustCompile(`"((?:ajuda|prompt|erro|dica|flag|install|up|down|status|doctor|guia|perfil|bmad|painel|fabrica|worker)\.[A-Za-z0-9_.]+)"`)
	geradoTeste = regexp.MustCompile(`_test\.go$`)
)

// TestChavesUsadasExistem procura literais de chave no código; prefixos dinâmicos ("doctor." + id) são cobertos nos testes de cli.
func TestChavesUsadasExistem(t *testing.T) {
	// Raiz do repositório: o instalador, os workers e o próprio módulo comum usam os catálogos.
	raiz := filepath.Join("..", "..")
	err := filepath.WalkDir(raiz, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != raiz && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") || d.Name() == "node_modules" || d.Name() == "bin") {
			return filepath.SkipDir
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || geradoTeste.MatchString(p) {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range literal.FindAllStringSubmatch(string(b), -1) {
			if strings.HasSuffix(m[1], ".") {
				continue
			}
			if _, ok := Texto(fallback, m[1]); !ok {
				t.Errorf("%s usa a chave %q, que não existe nos catálogos", p, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNormalizar(t *testing.T) {
	casos := map[string]string{
		"pt_BR.UTF-8": "pt-BR", "pt": "pt-BR", "pt-PT": "pt-BR", "es_MX.UTF-8": "es-419", "es-ES": "es-419",
		"es-419": "es-419", "en_US.UTF-8": "en", "EN": "en", "C": "", "C.UTF-8": "", "": "", "fr_FR": "",
	}
	for entrada, esperado := range casos {
		if got := Normalizar(entrada); got != esperado {
			t.Errorf("Normalizar(%q) = %q, esperado %q", entrada, got, esperado)
		}
	}
}

func TestFallbackParaIngles(t *testing.T) {
	Definir("es-419")
	defer Definir(fallback)
	if got := T("chave.que.nao.existe"); got != "chave.que.nao.existe" {
		t.Errorf("chave ausente deveria voltar como ela mesma, veio %q", got)
	}
	if got := T("up.ui", "http://x"); got != "Temporal UI: http://x" {
		t.Errorf("T com argumento: %q", got)
	}
}

func diferenca(a, b []string) []string {
	var r []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			r = append(r, x)
		}
	}
	return r
}
