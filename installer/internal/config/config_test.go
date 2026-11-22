package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEscreverEnvPreservaSenha(t *testing.T) {
	home := t.TempDir()
	c := Padrao()
	if err := EscreverEnv(home, c); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(home, ".env")
	senha := LerEnv(env, "POSTGRES_PASSWORD")
	if len(senha) < 24 {
		t.Fatalf("senha curta demais: %q", senha)
	}
	c.PortaUI = 9999
	if err := EscreverEnv(home, c); err != nil {
		t.Fatal(err)
	}
	if LerEnv(env, "POSTGRES_PASSWORD") != senha || LerEnv(env, "TEMPORAL_UI_PORT") != "9999" {
		t.Error("a reinstalação deveria manter a senha e atualizar as portas")
	}
	if fi, _ := os.Stat(env); fi.Mode().Perm() != 0o600 {
		t.Errorf("permissão do .env = %v, esperado 0600", fi.Mode().Perm())
	}
}

func TestSalvarECarregar(t *testing.T) {
	home := filepath.Join(t.TempDir(), "nova")
	c := Padrao()
	c.Idioma, c.Squad, c.Ecossistemas = "es-419", "pagos", []string{"go"}
	if err := c.Salvar(home); err != nil {
		t.Fatal(err)
	}
	lido, err := Carregar(home)
	if err != nil || lido.Squad != "pagos" || lido.PortaUI != 8233 || len(lido.Ecossistemas) != 1 {
		t.Errorf("Carregar = %+v, %v", lido, err)
	}
	if _, err := Carregar(t.TempDir()); !os.IsNotExist(err) {
		t.Errorf("sem instalação deveria dar IsNotExist, veio %v", err)
	}
}
