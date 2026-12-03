package painel

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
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
	var mu sync.Mutex // Coletar consulta em paralelo
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		mu.Lock()
		consultas = append(consultas, q)
		mu.Unlock()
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
	if !r.Disponivel || r.Erro != "" || r.Passo != 45 || len(r.Paineis) != len(filtrarDefinicoes(GruposPadrao)) {
		t.Fatalf("resposta: %+v", r)
	}
	por := map[string]PainelMetrica{}
	for _, p := range r.Paineis {
		por[p.ID] = p
		if p.Demo {
			t.Errorf("%s: sem --demo nada é exemplo", p.ID)
		}
	}
	if _, ok := por["w_workers"]; !ok {
		t.Errorf("sem grupo, a resposta traz saúde e workers")
	}
	if _, ok := por["ia_custo"]; ok {
		t.Errorf("sem grupo, a resposta não traz as métricas da fábrica")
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
	// Lê os ids das listas STATS* ([['id', 'chave'], …]) e SERIES* (['id', …]) do painel.js.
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
	// Cada grupo tem as suas listas no painel.js; um painel na lista de outro grupo não aparece na vista certa.
	sufixos := map[string]string{GrupoSaude: "", GrupoWorkers: "_W", GrupoFluxo: "_F", GrupoIA: "_IA", GrupoQualidade: "_Q"}
	// Grupos que as vistas pedem em /api/metricas (campo grupo: 'a,b' de METRICAS).
	pedidos := map[string]bool{}
	for _, m := range regexp.MustCompile(`grupo: '([a-z,]+)'`).FindAllSubmatch(js, -1) {
		for _, g := range strings.Split(string(m[1]), ",") {
			pedidos[g] = true
		}
	}
	chaves := map[string]bool{}
	for _, k := range chavesPagina {
		chaves[k] = true
	}
	for _, d := range definicoes {
		suf, ok := sufixos[d.grupo]
		if !ok {
			t.Errorf("%s: grupo %q desconhecido", d.id, d.grupo)
			continue
		}
		stats, series := lista("STATS"+suf), lista("SERIES"+suf)
		if !pedidos[d.grupo] {
			t.Errorf("%s: o painel.js não pede o grupo %q (pedidos: %v)", d.id, d.grupo, pedidos)
		}
		if daFabrica(d.grupo) && d.exemplo.base == 0 {
			t.Errorf("%s: painel da fábrica sem exemplo para o modo demo", d.id)
		}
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

func TestLimitarUsaOMaximoParaPorcentagem(t *testing.T) {
	var ss []Serie
	for i := 0; i < 10; i++ {
		ss = append(ss, Serie{Chave: string(rune('a' + i)), Pontos: [][2]float64{{1, float64(i) / 10}}})
	}
	if p := Limitar(ss, "pct")[MaxSeries-1].Pontos; p[0][1] != 0.3 {
		t.Errorf("%% usa o máximo, não a soma: %+v", p)
	}
}

func TestGrupos(t *testing.T) {
	if g := Grupos(nil); !slices.Equal(g, GruposPadrao) {
		t.Errorf("sem grupo: %v", g)
	}
	if g := Grupos([]string{"saude, workers", "ia"}); !slices.Equal(g, []string{"saude", "workers", "ia"}) {
		t.Errorf("vírgulas e repetição: %v", g)
	}
	if d := filtrarDefinicoes([]string{"nada"}); len(d) != 0 {
		t.Errorf("grupo desconhecido não devolve painéis: %d", len(d))
	}
}

// pedirMetricas chama /api/metricas no servidor e decodifica a resposta.
func pedirMetricas(t *testing.T, s *Servidor, consulta string) RespostaMetricas {
	t.Helper()
	painel := httptest.NewServer(s.Handler())
	defer painel.Close()
	resp, err := http.Get(painel.URL + "/api/metricas?inicio=1799996400&fim=1800000000" + consulta)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r RespostaMetricas
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMetricasPorGrupo(t *testing.T) {
	var consultas []string
	var mu sync.Mutex
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		consultas = append(consultas, r.URL.Query().Get("query"))
		mu.Unlock()
		io.WriteString(w, `{"status":"success","data":{"resultType":"matrix","result":[]}}`)
	}))
	defer prom.Close()
	s := &Servidor{Cliente: Cliente{Namespace: "chronos-dev"}, Prometheus: &Prometheus{Base: prom.URL, HTTP: prom.Client()}}
	for _, g := range []string{GrupoFluxo, GrupoIA, GrupoQualidade} {
		consultas = nil
		r := pedirMetricas(t, s, "&grupo="+g)
		if len(r.Paineis) == 0 || len(r.Paineis) != len(filtrarDefinicoes([]string{g})) {
			t.Errorf("%s: %d painéis", g, len(r.Paineis))
		}
		for _, q := range consultas {
			if !strings.Contains(q, "chronos_") {
				t.Errorf("%s consultou fora das métricas da fábrica: %s", g, q)
			}
		}
	}
	padrao, par := pedirMetricas(t, s, ""), pedirMetricas(t, s, "&grupo=saude,workers")
	if len(padrao.Paineis) != len(par.Paineis) {
		t.Errorf("a aba Saúde pede saude,workers e recebe o mesmo de antes: %d x %d", len(padrao.Paineis), len(par.Paineis))
	}
	for i := range padrao.Paineis {
		if padrao.Paineis[i].ID != par.Paineis[i].ID {
			t.Errorf("ordem diferente em %d: %s x %s", i, padrao.Paineis[i].ID, par.Paineis[i].ID)
		}
	}
}

func TestDemoPreencheAFabricaSemDados(t *testing.T) {
	// Prometheus sem séries chronos_*: stats em zero (or vector(0)) e gráficos vazios.
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/query" {
			io.WriteString(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1800000000,"0"]}]}}`)
			return
		}
		io.WriteString(w, `{"status":"success","data":{"resultType":"matrix","result":[]}}`)
	}))
	defer prom.Close()
	s := &Servidor{Cliente: Cliente{Namespace: "chronos-dev"}, Prometheus: &Prometheus{Base: prom.URL, HTTP: prom.Client()}, Demo: true}
	for _, g := range []string{GrupoFluxo, GrupoIA, GrupoQualidade} {
		a, b := pedirMetricas(t, s, "&grupo="+g), pedirMetricas(t, s, "&grupo="+g)
		for i, p := range a.Paineis {
			if !p.Demo || len(p.Series) == 0 || len(p.Series[0].Pontos) == 0 {
				t.Errorf("%s: sem exemplo: %+v", p.ID, p)
			}
			if p.Tipo == "stat" && (p.Valor == nil || *p.Valor == 0) {
				t.Errorf("%s: stat de exemplo sem valor", p.ID)
			}
			if p.Unidade == "pct" && p.Valor != nil && *p.Valor > 1 {
				t.Errorf("%s: %% acima de 1", p.ID)
			}
			ja, _ := json.Marshal(p)
			jb, _ := json.Marshal(b.Paineis[i])
			if string(ja) != string(jb) {
				t.Errorf("%s: exemplo não é determinístico", p.ID)
			}
		}
	}
	for _, p := range pedirMetricas(t, s, "").Paineis {
		if p.Demo {
			t.Errorf("%s: a Saúde nunca mostra exemplo", p.ID)
		}
	}
}

func TestDemoNaoEscondeDadoReal(t *testing.T) {
	prom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/query" {
			io.WriteString(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1800000000,"3.5"]}]}}`)
			return
		}
		io.WriteString(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"modelo":"claude-opus-4-5"},"values":[[1799999000,"0.25"]]}]}}`)
	}))
	defer prom.Close()
	s := &Servidor{Cliente: Cliente{Namespace: "chronos-dev"}, Prometheus: &Prometheus{Base: prom.URL, HTTP: prom.Client()}, Demo: true}
	por := map[string]PainelMetrica{}
	for _, p := range pedirMetricas(t, s, "&grupo=ia").Paineis {
		por[p.ID] = p
		if p.Demo {
			t.Errorf("%s: com dados reais não vira exemplo", p.ID)
		}
	}
	if v := por["ia_custo"].Valor; v == nil || *v != 3.5 || por["ia_custo"].Unidade != "usd" {
		t.Errorf("custo: %+v", por["ia_custo"])
	}
	if ss := por["ia_custo_modelo"].Series; len(ss) != 1 || ss[0].Nome != "claude-opus-4-5" {
		t.Errorf("custo por modelo: %+v", ss)
	}
}

func TestDemoSemPrometheus(t *testing.T) {
	s := &Servidor{Cliente: Cliente{Namespace: "chronos-dev"}, Demo: true}
	r := pedirMetricas(t, s, "&grupo=qualidade")
	if !r.Disponivel || r.Erro != "" || len(r.Paineis) == 0 || !r.Paineis[0].Demo {
		t.Errorf("fábrica com --demo e sem Prometheus mostra exemplos: %+v", r)
	}
	if r := pedirMetricas(t, s, ""); r.Disponivel || r.Erro != ErrMetricasDesligadas.Error() {
		t.Errorf("Saúde sem Prometheus continua desligada: %+v", r)
	}
}

func TestTextosMotivos(t *testing.T) {
	m := TextosMotivos()
	if m["fabrica.motivo.limite"] == "" || m["fabrica.motivo.limite"] == "fabrica.motivo.limite" {
		t.Errorf("motivos: %v", m)
	}
	for k := range m {
		if !strings.HasPrefix(k, prefixoMotivo) {
			t.Errorf("chave fora dos motivos: %s", k)
		}
	}
}

// Contrato entre o worker e o painel: todo nome chronos_* que o painel consulta existe entre as
// constantes do worker (workers/fabrica/domain/metricas.go). São módulos separados e os nomes são
// repetidos à mão; sem isso, renomear uma métrica deixaria abas vazias com os testes verdes.
func TestNomesDaFabricaExistemNoWorker(t *testing.T) {
	b, err := os.ReadFile("../../../workers/fabrica/domain/metricas.go")
	if err != nil {
		t.Skip("worker fora deste checkout: ", err)
	}
	doWorker := map[string]bool{}
	for _, m := range regexp.MustCompile(`"(chronos_[a-z_]+)"`).FindAllSubmatch(b, -1) {
		doWorker[string(m[1])] = true
	}
	sufixo := regexp.MustCompile(`_(bucket|sum|count)$`)
	for _, d := range definicoes {
		exprs := []string{d.valor}
		for _, c := range d.consultas {
			exprs = append(exprs, c.expr)
		}
		for _, e := range exprs {
			for _, nome := range regexp.MustCompile(`chronos_[a-z_]+`).FindAllString(e, -1) {
				if base := sufixo.ReplaceAllString(nome, ""); !doWorker[base] && !doWorker[nome] {
					t.Errorf("%s consulta %s, que o worker não emite", d.id, nome)
				}
			}
		}
	}
}
