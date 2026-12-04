package painel

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"html"
	"regexp"
	"squad-chronos/comum/i18n"
)

// Resposta real da API HTTP do Temporal 1.32 (search attributes com payload completo em base64).
const listaReal = `{"executions":[{"execution":{"workflowId":"demo-story-2","runId":"01a1db9c"},"type":{"name":"ChronosDemoWorkflow"},
"startTime":"2026-11-14T19:49:56.543545Z","status":"WORKFLOW_EXECUTION_STATUS_RUNNING","taskQueue":"chronos-demo",
"searchAttributes":{"indexedFields":{
"Etapa":{"metadata":{"encoding":"anNvbi9wbGFpbg==","type":"S2V5d29yZA=="},"data":"ImltcGxlbWVudGFjYW8i"},
"Pais":{"metadata":{"encoding":"anNvbi9wbGFpbg==","type":"S2V5d29yZA=="},"data":"IkJSIg=="},
"Squad":{"metadata":{"encoding":"anNvbi9wbGFpbg==","type":"S2V5d29yZA=="},"data":"InBhZ29zIg=="}}}},
{"execution":{"workflowId":"story-7","runId":"r2"},"type":{"name":"ImplementarStoryWorkflow"},"startTime":"2026-11-14T10:00:00Z",
"closeTime":"2026-11-14T11:00:00Z","status":"WORKFLOW_EXECUTION_STATUS_COMPLETED","searchAttributes":{"indexedFields":{"Etapa":"concluida","Story":"7"}}}],
"nextPageToken":"abc"}`

func TestDecodificarLista(t *testing.T) {
	es, prox, err := DecodificarLista([]byte(listaReal))
	if err != nil {
		t.Fatal(err)
	}
	if prox != "abc" || len(es) != 2 {
		t.Fatalf("prox=%q n=%d", prox, len(es))
	}
	a, b := es[0], es[1]
	if a.Etapa != "implementacao" || a.Squad != "pagos" || a.Pais != "BR" || !a.Demo || a.Status != "running" || a.Fim != nil {
		t.Errorf("payload completo mal decodificado: %+v", a)
	}
	if b.Etapa != "concluida" || b.Story != "7" || b.Demo || b.Status != "completed" || b.Fim == nil {
		t.Errorf("payload simplificado mal decodificado: %+v", b)
	}
}

func TestFiltrarRemoveDemoEncerrada(t *testing.T) {
	es := []Execucao{{WorkflowID: "a", Demo: true, Status: "running"}, {WorkflowID: "b", Demo: true, Status: "terminated"}, {WorkflowID: "c", Status: "completed"}}
	got := Filtrar(es)
	if len(got) != 2 || got[0].WorkflowID != "a" || got[1].WorkflowID != "c" {
		t.Errorf("Filtrar = %+v", got)
	}
}

func TestConsulta(t *testing.T) {
	agora := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	q := Consulta(agora, 48*time.Hour)
	if q != `Etapa IS NOT NULL AND (ExecutionStatus = "Running" OR CloseTime > "2026-11-12T12:00:00Z")` {
		t.Errorf("consulta: %s", q)
	}
}

func TestTextosDaPaginaExistemEmTodosOsIdiomas(t *testing.T) {
	var chaves []string
	for _, k := range chavesPagina {
		chaves = append(chaves, "painel."+k)
	}
	for _, e := range Etapas {
		chaves = append(chaves, "painel.etapa."+e)
	}
	for _, k := range chaves {
		for _, id := range i18n.Suportados {
			if _, ok := i18n.Texto(id, k); !ok {
				t.Errorf("%s: falta %q", id, k)
			}
		}
	}
}

func TestServidorDePontaAPonta(t *testing.T) {
	var consulta string
	temporal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consulta = r.URL.Query().Get("query")
		if !strings.HasPrefix(r.URL.Path, "/api/v1/namespaces/chronos-dev/workflows") {
			http.NotFound(w, r)
			return
		}
		io.WriteString(w, strings.Replace(listaReal, `"nextPageToken":"abc"`, `"nextPageToken":""`, 1))
	}))
	defer temporal.Close()

	i18n.Definir("es-419")
	defer i18n.Definir("en")
	s := &Servidor{Cliente: Cliente{Base: temporal.URL, Namespace: "chronos-dev", HTTP: temporal.Client()}, URLUI: "http://localhost:8233", Janela: time.Hour, Limite: 100}
	painel := httptest.NewServer(s.Handler())
	defer painel.Close()

	resp, err := http.Get(painel.URL + "/api/execucoes")
	if err != nil {
		t.Fatal(err)
	}
	var r Resposta
	json.NewDecoder(resp.Body).Decode(&r)
	resp.Body.Close()
	if r.Erro != "" || len(r.Execucoes) != 2 || !strings.Contains(consulta, "Etapa IS NOT NULL") {
		t.Errorf("resposta %+v, consulta %q", r, consulta)
	}

	resp, err = http.Get(painel.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	html, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(html), `lang="es-419"`) || !strings.Contains(string(html), "Panel de la squad") || !strings.Contains(string(html), "Esperando decisión") {
		t.Errorf("página sem o idioma esperado")
	}
}

// A página leva demo e os textos dos motivos na configuração: sem eles, o --demo não mostra exemplos
// com as métricas desligadas e os motivos aparecem como código.
func TestConfiguracaoDaPaginaTemDemoEMotivos(t *testing.T) {
	painel := httptest.NewServer((&Servidor{Demo: true}).Handler())
	defer painel.Close()
	resp, err := http.Get(painel.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	m := regexp.MustCompile(`data-config="([^"]*)"`).FindSubmatch(b)
	if m == nil {
		t.Fatalf("página sem data-config")
	}
	var cfg struct {
		Demo    bool              `json:"demo"`
		Motivos map[string]string `json:"motivos"`
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.Demo || cfg.Motivos["fabrica.motivo.limite"] == "" || cfg.Motivos["fabrica.motivo.limite"] == "fabrica.motivo.limite" {
		t.Errorf("config: demo=%v, motivo limite=%q", cfg.Demo, cfg.Motivos["fabrica.motivo.limite"])
	}
}
