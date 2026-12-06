package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"squad-chronos/installer/internal/config"
	"squad-chronos/installer/internal/painel"
)

// servidorFalso simula a API HTTP do Temporal e guarda a entrada de cada workflow iniciado.
func servidorFalso(t *testing.T) (painel.Cliente, *[]map[string]any) {
	t.Helper()
	var entradas []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var corpo struct {
			Input struct {
				Payloads []struct {
					Data string `json:"data"`
				} `json:"payloads"`
			} `json:"input"`
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &corpo); err != nil || len(corpo.Input.Payloads) == 0 {
			t.Errorf("corpo inesperado: %s", b)
			return
		}
		dados, _ := base64.StdEncoding.DecodeString(corpo.Input.Payloads[0].Data)
		var entrada map[string]any
		_ = json.Unmarshal(dados, &entrada)
		entradas = append(entradas, entrada)
		_, _ = w.Write([]byte(`{"runId":"r1"}`))
	}))
	t.Cleanup(srv.Close)
	return painel.Cliente{Base: srv.URL, Namespace: "default", HTTP: srv.Client()}, &entradas
}

func TestFabricaOrcamento(t *testing.T) {
	t.Setenv("CHRONOS_IDIOMA", "en")
	cfg := &config.Config{Squad: "chronos", Pais: "BR", Namespace: "default"}
	repo := t.TempDir()

	t.Run("vai para a entrada da story e da sprint", func(t *testing.T) {
		cliente, entradas := servidorFalso(t)
		if cod := fabricaIniciar(context.Background(), cliente, cfg, "story", []string{repo, "1", "--projeto", "loja", "--orcamento", "12.5"}); cod != 0 {
			t.Fatalf("story: código %d", cod)
		}
		if cod := fabricaIniciar(context.Background(), cliente, cfg, "sprint", []string{repo, "--projeto", "loja", "--orcamento=3"}); cod != 0 {
			t.Fatalf("sprint: código %d", cod)
		}
		if len(*entradas) != 2 || (*entradas)[0]["orcamentoUsd"] != 12.5 || (*entradas)[1]["orcamentoUsd"] != 3.0 {
			t.Errorf("entradas: %v", *entradas)
		}
	})
	t.Run("ausente é zero, sem teto", func(t *testing.T) {
		cliente, entradas := servidorFalso(t)
		if cod := fabricaIniciar(context.Background(), cliente, cfg, "story", []string{repo, "1", "--projeto", "loja"}); cod != 0 {
			t.Fatalf("código %d", cod)
		}
		if len(*entradas) != 1 || (*entradas)[0]["orcamentoUsd"] != 0.0 {
			t.Errorf("entradas: %v", *entradas)
		}
	})
	t.Run("negativo é erro de uso e não inicia", func(t *testing.T) {
		cliente, entradas := servidorFalso(t)
		for _, v := range []string{"-1", "NaN", "Inf"} {
			if cod := fabricaIniciar(context.Background(), cliente, cfg, "story", []string{repo, "1", "--projeto", "loja", "--orcamento", v}); cod != 2 {
				t.Errorf("--orcamento %s: código %d, esperado 2", v, cod)
			}
		}
		if len(*entradas) != 0 {
			t.Errorf("nenhum workflow deveria iniciar: %v", *entradas)
		}
	})
	t.Run("fora de story e sprint é erro de uso", func(t *testing.T) {
		cliente, entradas := servidorFalso(t)
		casos := [][]string{
			{"onboarding", repo, "--projeto", "loja", "--orcamento", "5"},
			{"planejar", repo, "--projeto", "loja", "--briefing", "ideia", "--orcamento", "5"},
		}
		for _, c := range casos {
			if cod := fabricaIniciar(context.Background(), cliente, cfg, c[0], c[1:]); cod != 2 {
				t.Errorf("%s --orcamento: código %d, esperado 2", c[0], cod)
			}
		}
		if len(*entradas) != 0 {
			t.Errorf("nenhum workflow deveria iniciar: %v", *entradas)
		}
	})
}
