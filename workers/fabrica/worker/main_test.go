package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"squad-chronos/workers/fabrica/metricas"
)

// Matriz da spec 2/6: porta ocupada não derruba o worker; ele segue sem métricas.
func TestServirMetricasComPortaOcupada(t *testing.T) {
	ocupada, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ocupada.Close()
	if srv := servirMetricas(ocupada.Addr().String(), metricas.Novo()); srv != nil {
		srv.Close()
		t.Fatal("com a porta ocupada, servirMetricas deve devolver nil")
	}
}

func TestServirMetricasExpoeOEndpoint(t *testing.T) {
	livre, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endereco := livre.Addr().String()
	livre.Close()
	reg := metricas.Novo()
	reg.Handler().Counter("temporal_request").Inc(1)
	srv := servirMetricas(endereco, reg)
	if srv == nil {
		t.Fatal("endpoint não abriu")
	}
	defer srv.Shutdown(context.Background())
	var b []byte
	for i := 0; i < 2; i++ { // a primeira coleta mostra a série nova zerada (ver metricas.Registro)
		resp, err := http.Get("http://" + endereco + "/metrics")
		if err != nil {
			t.Fatal(err)
		}
		b, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	if !strings.Contains(string(b), "temporal_request 1") {
		t.Errorf("/metrics: %s", b)
	}
}

// Matriz da spec 2/6: CHRONOS_METRICAS definida e vazia desliga; ausente usa o padrão.
func TestEnderecoMetricas(t *testing.T) {
	t.Setenv("CHRONOS_METRICAS", "x") // registra a restauração; em seguida, remove
	os.Unsetenv("CHRONOS_METRICAS")
	if e := enderecoMetricas(); e != "127.0.0.1:8236" {
		t.Errorf("ausente deve usar o padrão coletado pelo prometheus.yml: %q", e)
	}
	t.Setenv("CHRONOS_METRICAS", "")
	if e := enderecoMetricas(); e != "" {
		t.Errorf("vazia deve desligar: %q", e)
	}
	t.Setenv("CHRONOS_METRICAS", " 0.0.0.0:9999 ")
	if e := enderecoMetricas(); e != "0.0.0.0:9999" {
		t.Errorf("valor definido: %q", e)
	}
}
