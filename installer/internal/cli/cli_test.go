package cli

import (
	"testing"

	"squad-chronos/comum/i18n"
)

// As chaves montadas em tempo de execução ("doctor."+id, "guia."+id+".titulo") não aparecem como literais no código.
func TestChavesDinamicasExistem(t *testing.T) {
	var chaves []string
	for _, p := range passosDoGuia() {
		chaves = append(chaves, "guia."+p.id+".titulo", "guia."+p.id+".porque")
	}
	for _, id := range []string{"docker", "compose", "git", "instalacao", "temporal", "ui", "api", "prometheus", "ia", "toolchains"} {
		chaves = append(chaves, "doctor."+id)
	}
	for _, c := range comandos() {
		chaves = append(chaves, c.ajuda)
	}
	for _, k := range chaves {
		for _, id := range i18n.Suportados {
			if _, ok := i18n.Texto(id, k); !ok {
				t.Errorf("%s: falta a chave %q", id, k)
			}
		}
	}
}

func TestDefinirIdiomaRemoveFlag(t *testing.T) {
	t.Setenv("CHRONOS_IDIOMA", "")
	t.Setenv("CHRONOS_HOME", t.TempDir())
	resto := definirIdioma([]string{"doctor", "--idioma", "es-419", "--json"})
	if i18n.Atual() != "es-419" || len(resto) != 2 || resto[1] != "--json" {
		t.Errorf("idioma %s, resto %v", i18n.Atual(), resto)
	}
	resto = definirIdioma([]string{"--idioma=en", "status"})
	if i18n.Atual() != "en" || len(resto) != 1 {
		t.Errorf("idioma %s, resto %v", i18n.Atual(), resto)
	}
}
