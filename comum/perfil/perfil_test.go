package perfil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"squad-chronos/comum/ecossistema"
)

func pacotes(t *testing.T) []ecossistema.Pacote {
	t.Helper()
	ps, err := ecossistema.Carregar(filepath.Join("..", "..", "docs", "ecossistemas"))
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

func TestValidarExemploDaDocumentacao(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "squad", "perfil-do-projeto.md"))
	if err != nil {
		t.Fatal(err)
	}
	ini := strings.Index(string(doc), "```yaml\n")
	fim := strings.Index(string(doc)[ini+8:], "```")
	var p Perfil
	if err := yaml.Unmarshal(doc[ini+8:ini+8+fim], &p); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	for _, c := range p.Componentes {
		os.MkdirAll(filepath.Join(repo, c.Caminho), 0o755)
	}
	for _, pr := range Validar(repo, &p, pacotes(t)) {
		t.Errorf("exemplo da documentação deveria ser válido: %s", pr.Mensagem)
	}
}

func TestValidarAcusaErros(t *testing.T) {
	p := &Perfil{
		Versao:  2,
		Projeto: "x",
		Componentes: []Componente{
			{ID: "api", Caminho: "a", Ecossistema: "go", Arquitetura: "mvvm"},
			{ID: "api", Caminho: "a", Ecossistema: "cobol", Arquitetura: "camadas"},
			{ID: "Web App", Caminho: "w", Ecossistema: "go", Arquitetura: "hexagonal", Comandos: map[string]string{"seguranca": " "}},
		},
	}
	ps := Validar(t.TempDir(), p, pacotes(t))
	if !TemErro(ps) {
		t.Fatal("esperava erros")
	}
	var erros int
	for _, pr := range ps {
		if pr.Erro {
			erros++
		}
	}
	// versao, arquitetura não suportada, id duplicado, caminho duplicado, ecossistema desconhecido, id inválido, gate sem comando
	if erros != 7 {
		for _, pr := range ps {
			t.Log(pr.Erro, pr.Mensagem)
		}
		t.Errorf("esperava 7 erros, vieram %d", erros)
	}
}

func TestSugestaoGeradaEValida(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "Loja Online")
	os.MkdirAll(filepath.Join(repo, "api"), 0o755)
	os.WriteFile(filepath.Join(repo, "api", "go.mod"), []byte("module x\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, "web"), 0o755)
	os.WriteFile(filepath.Join(repo, "web", "package.json"), []byte(`{"dependencies":{"react":"19"}}`), 0o644)

	ps := pacotes(t)
	cands, err := ecossistema.Detectar(repo, ps)
	if err != nil {
		t.Fatal(err)
	}
	texto := Sugerir(repo, cands, ps)
	var p Perfil
	if err := yaml.Unmarshal([]byte(texto), &p); err != nil {
		t.Fatalf("sugestão não é YAML válido: %v\n%s", err, texto)
	}
	if p.Projeto != "loja-online" || len(p.Componentes) != 2 {
		t.Fatalf("sugestão inesperada:\n%s", texto)
	}
	for _, pr := range Validar(repo, &p, ps) {
		if pr.Erro {
			t.Errorf("sugestão inválida: %s\n%s", pr.Mensagem, texto)
		}
	}
}

func TestAlvoDeAtaqueSoNestaMaquina(t *testing.T) {
	for alvo, quer := range map[string]bool{
		"http://localhost:8080": true, "https://127.0.0.1": true, "http://[::1]:3000/api": true,
		"http://example.com": false, "http://10.0.0.5": false, "http://localhost.example.com": false,
		"http://localhost@example.com": false, "file:///etc/passwd": false, "": false,
	} {
		if got := AlvoLocal(alvo); got != quer {
			t.Errorf("%q: %v", alvo, got)
		}
	}
}

func TestValidarBlocoAtaque(t *testing.T) {
	erros := func(a *Ataque) int {
		n := 0
		for _, p := range Validar(t.TempDir(), &Perfil{Versao: 1, Projeto: "x", Ataque: a}, pacotes(t)) {
			if p.Erro {
				n++
			}
		}
		return n
	}
	base := erros(nil)
	if n := erros(&Ataque{Superficies: []string{"api"}, Subir: "a", Derrubar: "b", Alvos: []string{"http://localhost:1"}}); n != base {
		t.Errorf("bloco válido acrescentou %d erros", n-base)
	}
	if n := erros(&Ataque{Alvos: []string{"http://example.com"}}); n != base+3 {
		t.Errorf("esperava 3 erros a mais, veio %d", n-base)
	}
}
