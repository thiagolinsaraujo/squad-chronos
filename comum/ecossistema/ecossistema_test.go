package ecossistema

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

var dirRepo = filepath.Join("..", "..", "docs")

func pacotesDoRepo(t *testing.T) []Pacote {
	t.Helper()
	ps, err := Carregar(filepath.Join(dirRepo, "ecossistemas"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) < 13 {
		t.Fatalf("esperava ao menos 13 pacotes, veio %d", len(ps))
	}
	return ps
}

// TestPacotesDoRepositorioSaoCoerentes garante que os pacotes em docs/ecossistemas seguem o formato do README.
func TestPacotesDoRepositorioSaoCoerentes(t *testing.T) {
	catalogo, err := os.ReadFile(filepath.Join(dirRepo, "arquitetura", "padroes.md"))
	if err != nil {
		t.Fatal(err)
	}
	var arquiteturas []string
	for _, m := range regexp.MustCompile("(?m)^\\| `([a-z-]+)` \\|").FindAllStringSubmatch(string(catalogo), -1) {
		arquiteturas = append(arquiteturas, m[1])
	}
	for _, p := range pacotesDoRepo(t) {
		if len(p.Marcadores) == 0 {
			t.Errorf("%s: sem marcadores", p.ID)
		}
		if !slices.Contains(p.Arquiteturas, p.ArquiteturaPadrao) {
			t.Errorf("%s: arquitetura_padrao %q fora de arquiteturas", p.ID, p.ArquiteturaPadrao)
		}
		for _, a := range p.Arquiteturas {
			if !slices.Contains(arquiteturas, a) {
				t.Errorf("%s: arquitetura %q não está em docs/arquitetura/padroes.md", p.ID, a)
			}
		}
		for g := range p.Comandos {
			if !slices.Contains(Gates, g) {
				t.Errorf("%s: gate desconhecido %q", p.ID, g)
			}
		}
		for v, cmds := range p.Variantes {
			for g := range cmds {
				if !slices.Contains(Gates, g) {
					t.Errorf("%s/%s: gate desconhecido %q", p.ID, v, g)
				}
			}
		}
		for _, g := range GatesObrigatoriosPadrao {
			if p.Comandos[g] == "" {
				t.Errorf("%s: sem comando para o gate obrigatório %q", p.ID, g)
			}
		}
		for _, r := range p.Requisitos {
			if len(ParseRequisito(r).Alternativas) == 0 {
				t.Errorf("%s: requisito %q não interpretado", p.ID, r)
			}
		}
	}
}

func TestParseRequisito(t *testing.T) {
	casos := []struct {
		entrada  string
		opcional bool
		alts     [][]string
	}{
		{"jdk>=21", false, [][]string{{"jdk"}}},
		{"terraform>=1.6 ou opentofu", false, [][]string{{"terraform"}, {"opentofu"}}},
		{"macos+xcode (build iOS)", true, [][]string{{"macos", "xcode"}}},
		{"emulador-android (só para testar_e2e)", true, [][]string{{"emulador-android"}}},
		{"flutter-sdk ou node>=20", false, [][]string{{"flutter-sdk"}, {"node"}}},
	}
	for _, c := range casos {
		r := ParseRequisito(c.entrada)
		if r.Opcional != c.opcional || len(r.Alternativas) != len(c.alts) {
			t.Errorf("%q: %+v", c.entrada, r)
			continue
		}
		for i := range c.alts {
			if !slices.Equal(r.Alternativas[i], c.alts[i]) {
				t.Errorf("%q: alternativa %d = %v, esperado %v", c.entrada, i, r.Alternativas[i], c.alts[i])
			}
		}
	}
}

func escrever(t *testing.T, raiz string, arquivos map[string]string) {
	t.Helper()
	for p, conteudo := range arquivos {
		destino := filepath.Join(raiz, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(destino, []byte(conteudo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDetectarMonorepo(t *testing.T) {
	raiz := t.TempDir()
	escrever(t, raiz, map[string]string{
		"services/api/pom.xml":           "<project/>",
		"services/api/modulo/pom.xml":    "<project/>",
		"apps/web/package.json":          `{"dependencies":{"next":"15.0.0","react":"19.0.0"}}`,
		"apps/web/tsconfig.json":         "{}",
		"apps/bff/package.json":          `{"dependencies":{"fastify":"5.0.0"}}`,
		"apps/bff/tsconfig.json":         "{}",
		"mobile/settings.gradle.kts":     "",
		"mobile/build.gradle.kts":        `plugins { id("com.android.application") }`,
		"infra/main.tf":                  "",
		"node_modules/lixo/package.json": "{}",
	})
	cands, err := Detectar(raiz, pacotesDoRepo(t))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range cands {
		got[c.Caminho] = c.Pacote
	}
	esperado := map[string]string{
		"services/api": "jvm",
		"apps/web":     "web-frontend",
		"apps/bff":     "node-typescript",
		"mobile":       "mobile-android",
		"infra":        "iac",
	}
	for caminho, pacote := range esperado {
		if got[caminho] != pacote {
			t.Errorf("%s: detectado %q, esperado %q (todos: %v)", caminho, got[caminho], pacote, got)
		}
	}
	if len(got) != len(esperado) {
		t.Errorf("candidatos inesperados: %v", got)
	}
}

func TestResolverAplicaVarianteESobrescrita(t *testing.T) {
	p := Pacote{
		Comandos:  map[string]string{"testar": "npm test", "build": "npm run build"},
		Variantes: map[string]map[string]string{"pnpm": {"testar": "pnpm test"}},
	}
	r := Resolver(p, []string{"", "pnpm"}, map[string]string{"build": "make"})
	if r["testar"] != "pnpm test" || r["build"] != "make" {
		t.Errorf("resolução errada: %v", r)
	}
}
