package bmad

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoComBMAD(t *testing.T, custom string) string {
	t.Helper()
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, "_bmad", "custom"), 0o755)
	if custom != "" {
		os.WriteFile(Arquivo(repo), []byte(custom), 0o644)
	}
	return repo
}

func TestAplicarSubstituiBlocoEPreservaResto(t *testing.T) {
	repo := repoComBMAD(t, "# override da equipe\n[agents.bmad-agent-pm]\ndescription = \"x\"\n")
	if err := AplicarIdioma(repo, "Spanish (Latin America)"); err != nil {
		t.Fatal(err)
	}
	if err := AplicarIdioma(repo, "English"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(Arquivo(repo))
	s := string(b)
	if strings.Count(s, inicio) != 1 || strings.Contains(s, "Spanish") || !strings.Contains(s, `[agents.bmad-agent-pm]`) {
		t.Errorf("conteúdo inesperado:\n%s", s)
	}
	if IdiomaAtual(repo) != "English" {
		t.Errorf("IdiomaAtual = %q", IdiomaAtual(repo))
	}
}

func TestAplicarRecusaCoreExistente(t *testing.T) {
	repo := repoComBMAD(t, "[core]\nuser_name = \"Ana\"\n")
	if err := AplicarIdioma(repo, "English"); err != ErrCoreExistente {
		t.Errorf("esperava ErrCoreExistente, veio %v", err)
	}
}

func TestAplicarSemBMAD(t *testing.T) {
	if err := AplicarIdioma(t.TempDir(), "English"); err != ErrSemBMAD {
		t.Errorf("esperava ErrSemBMAD, veio %v", err)
	}
}
