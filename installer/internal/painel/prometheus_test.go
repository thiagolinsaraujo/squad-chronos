package painel

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIntervaloLimitaEArredondaOPasso(t *testing.T) {
	agora := time.Unix(1_800_000_000, 0)
	i, f, p := Intervalo(agora, 0, 0)
	if !f.Equal(agora) || f.Sub(i) != time.Hour || p != 45*time.Second {
		t.Errorf("padrão: %v %v %v", i, f, p)
	}
	i, f, p = Intervalo(agora, agora.Unix()-60, agora.Unix())
	if f.Sub(i) != 5*time.Minute || p != 15*time.Second {
		t.Errorf("mínimo de 5 min: %v, passo %v", f.Sub(i), p)
	}
	i, f, _ = Intervalo(agora, 1, agora.Unix()+3600)
	if !f.Equal(agora) || f.Sub(i) != 31*24*time.Hour {
		t.Errorf("fim no futuro ou janela longa demais: %v %v", f, f.Sub(i))
	}
}

func TestExpandir(t *testing.T) {
	got := Expandir(`sum(approximate_backlog_count{ns,taskqueue!~"x"}) + sum(rate(a{ns}[{taxa}])) + increase(b[{passo}]) + c[{janela}]`,
		`chronos-dev`, 6*time.Hour, 15*time.Second)
	want := `sum(approximate_backlog_count{namespace="chronos-dev",taskqueue!~"x"}) + sum(rate(a{namespace="chronos-dev"}[60s])) + increase(b[15s]) + c[21600s]`
	if got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if q := Expandir(`a{ns}`, `x"} or vector(1) #`, time.Hour, time.Minute); q != `a{namespace="x\"} or vector(1) #"}` {
		t.Errorf("namespace deve ser escapado: %s", q)
	}
}

func TestLimitarJuntaOResto(t *testing.T) {
	var ss []Serie
	for i := 0; i < 10; i++ {
		ss = append(ss, Serie{Chave: string(rune('a' + i)), Pontos: [][2]float64{{1, float64(i)}, {2, float64(i)}}})
	}
	got := Limitar(ss, "rps")
	if len(got) != MaxSeries || got[0].Chave != "j" || !got[MaxSeries-1].Outras {
		t.Fatalf("Limitar = %+v", got)
	}
	// Restam a..d (0+1+2+3) somados em cada instante.
	if p := got[MaxSeries-1].Pontos; len(p) != 2 || p[0][1] != 6 {
		t.Errorf("outras somadas: %+v", p)
	}
	if p := Limitar(append([]Serie{}, ss...), "s")[MaxSeries-1].Pontos; p[0][1] != 3 {
		t.Errorf("latência usa o máximo, não a soma: %+v", p)
	}
}

func TestMetricasDePontaAPonta(t *testing.T) {
	var consultas []string
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		consultas = append(consultas, q)
		switch r.URL.Path {
		case "/api/v1/query":
			io.WriteString(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1800000000,"42"]}]}}`)
		case "/api/v1/query_range":
			if strings.Contains(q, "by (operation)") {
				io.WriteString(w, `{"status":"success","data":{"resultType":"matrix","result":[
{"metric":{"operation":"StartWorkflowExecution"},"values":[[1799999000,"1.5"],[1799999045,"NaN"],[1799999090,"2"]]}]}}`)
				return
			}
			if strings.Contains(q, "persistence") {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"status":"error","error":"bad_data"}`)
				return
			}
			io.WriteString(w, `{"status":"success","data":{"resultType":"matrix","result":[]}}`)
		}
	}))
	defer prom.Close()
	s := &Servidor{Cliente: Cliente{Namespace: "chronos-dev"}, Prometheus: &Prometheus{Base: prom.URL, HTTP: prom.Client()}}
	painel := httptest.NewServer(s.Handler())
	defer painel.Close()

	resp, err := http.Get(painel.URL + "/api/metricas?inicio=1799996400&fim=1800000000")
	if err != nil {
		t.Fatal(err)
	}
	var r RespostaMetricas
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !r.Disponivel || r.Erro != "" || r.Passo != 45 || len(r.Paineis) != len(definicoes) {
		t.Fatalf("resposta: %+v", r)
	}
	por := map[string]PainelMetrica{}
	for _, p := range r.Paineis {
		por[p.ID] = p
	}
	if v := por["concluidos"].Valor; v == nil || *v != 42 {
		t.Errorf("stat: %v", v)
	}
	req := por["requisicoes"]
	if len(req.Series) != 1 || req.Series[0].Nome != "StartWorkflowExecution" || len(req.Series[0].Pontos) != 2 {
		t.Errorf("série nomeada pelos rótulos e sem NaN: %+v", req.Series)
	}
	if por["persistencia"].Erro == "" || por["latencia_op"].Erro != "" {
		t.Errorf("erro deve ficar só no painel que falhou")
	}
	for _, q := range consultas {
		if strings.Contains(q, "{ns") || strings.Contains(q, "{passo}") || strings.Contains(q, "{taxa}") || strings.Contains(q, "{janela}") {
			t.Errorf("marcador sem expandir: %s", q)
		}
	}
}

func TestMetricasDesligadas(t *testing.T) {
	s := &Servidor{Cliente: Cliente{Namespace: "chronos-dev"}}
	painel := httptest.NewServer(s.Handler())
	defer painel.Close()
	resp, err := http.Get(painel.URL + "/api/metricas")
	if err != nil {
		t.Fatal(err)
	}
	var r RespostaMetricas
	json.NewDecoder(resp.Body).Decode(&r)
	resp.Body.Close()
	if r.Disponivel || r.Erro != ErrMetricasDesligadas.Error() {
		t.Errorf("resposta: %+v", r)
	}
}

func TestServeEstaticos(t *testing.T) {
	painel := httptest.NewServer((&Servidor{}).Handler())
	defer painel.Close()
	for caminho, tipo := range map[string]string{"/estatico/painel.css": "text/css", "/estatico/painel.js": "javascript"} {
		resp, err := http.Get(painel.URL + caminho)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Type"), tipo) {
			t.Errorf("%s: %d %s", caminho, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
}

// Toda métrica definida aparece na aba Saúde e tem título nos catálogos; senão o servidor consulta e ninguém vê.
func TestDefinicoesEstaoNaPagina(t *testing.T) {
	js, err := estatico.ReadFile("estatico/painel.js")
	if err != nil {
		t.Fatal(err)
	}
	// Lê os ids das listas STATS/STATS_W ([['id', 'chave'], …]) e SERIES/SERIES_W (['id', …]) do painel.js.
	lista := func(nome string) []string {
		m := regexp.MustCompile(`const ` + nome + ` = \[(.*)\];`).FindSubmatch(js)
		if m == nil {
			t.Fatalf("lista %s não encontrada no painel.js", nome)
		}
		padrao := `'([a-z_]+)'`
		if strings.HasPrefix(nome, "STATS") {
			padrao = `\['([a-z_]+)'`
		}
		var ids []string
		for _, g := range regexp.MustCompile(padrao).FindAllSubmatch(m[1], -1) {
			ids = append(ids, string(g[1]))
		}
		return ids
	}
	stats, series := append(lista("STATS"), lista("STATS_W")...), append(lista("SERIES"), lista("SERIES_W")...)
	chaves := map[string]bool{}
	for _, k := range chavesPagina {
		chaves[k] = true
	}
	for _, d := range definicoes {
		titulo := "p_" + d.id
		if d.tipo == "stat" {
			titulo = "m_" + d.id
		}
		lista := series
		if d.tipo == "stat" {
			lista = stats
		}
		if !slices.Contains(lista, d.id) {
			t.Errorf("%s (%s) não está na lista certa do painel.js: stats %v, séries %v", d.id, d.tipo, stats, series)
		}
		if !chaves[titulo] {
			t.Errorf("%s: falta %q em chavesPagina", d.id, titulo)
		}
		if d.tipo == "serie" && !chaves[titulo+"_desc"] {
			t.Errorf("%s: falta %q em chavesPagina", d.id, titulo+"_desc")
		}
		for _, c := range d.consultas {
			if c.chave != "" && !chaves[c.chave] {
				t.Errorf("%s: falta a série %q em chavesPagina", d.id, c.chave)
			}
		}
	}
}

func TestLimitarUsaOMaximoParaBytes(t *testing.T) {
	var ss []Serie
	for i := 0; i < 10; i++ {
		ss = append(ss, Serie{Chave: string(rune('a' + i)), Pontos: [][2]float64{{1, float64(i)}}})
	}
	if p := Limitar(ss, "B")[MaxSeries-1].Pontos; p[0][1] != 3 {
		t.Errorf("bytes usam o máximo, não a soma: %+v", p)
	}
}
