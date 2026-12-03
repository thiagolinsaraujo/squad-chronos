package painel

// Aba Saúde do painel: lê as métricas do servidor Temporal e dos workers (SDK) no Prometheus local (substitui o Grafana, ADR 0005).
// As consultas são fixas e montadas aqui; o navegador só escolhe o intervalo de tempo.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrMetricasDesligadas indica que a instalação não sobe o Prometheus (--observabilidade=false).
var ErrMetricasDesligadas = errors.New("observability disabled")

// Prometheus fala com a API HTTP do Prometheus.
type Prometheus struct {
	Base string // ex.: http://127.0.0.1:8235; vazio = desligado
	HTTP *http.Client
}

// NovoPrometheus cria o cliente; base vazia devolve nil (métricas desligadas).
func NovoPrometheus(base string) *Prometheus {
	if base == "" {
		return nil
	}
	return &Prometheus{Base: base, HTTP: &http.Client{Timeout: 8 * time.Second}}
}

// Serie é uma série temporal já nomeada. Pontos são pares [unix segundos, valor].
type Serie struct {
	Chave  string       `json:"chave"`            // id estável da série (cor e legenda seguem a chave)
	Nome   string       `json:"nome"`             // rótulo para exibir; vazio quando Chave já é uma chave de texto
	Outras bool         `json:"outras,omitempty"` // agrupa as séries que ficaram fora do limite
	Pontos [][2]float64 `json:"pontos"`
}

// PainelMetrica é um bloco da aba Saúde: um número (stat) ou um gráfico no tempo (serie).
type PainelMetrica struct {
	ID      string   `json:"id"`
	Tipo    string   `json:"tipo"`    // "stat" | "serie"
	Forma   string   `json:"forma"`   // "linha" | "colunas" (empilhadas)
	Unidade string   `json:"unidade"` // "n" (contagem), "rps" (por segundo), "s" (segundos)
	Valor   *float64 `json:"valor,omitempty"`
	Series  []Serie  `json:"series"`
	Erro    string   `json:"erro,omitempty"`
}

// RespostaMetricas é o corpo de /api/metricas.
type RespostaMetricas struct {
	Atualizado time.Time       `json:"atualizado"`
	Inicio     int64           `json:"inicio"`
	Fim        int64           `json:"fim"`
	Passo      int64           `json:"passo"`
	Disponivel bool            `json:"disponivel"`
	Paineis    []PainelMetrica `json:"paineis"`
	Erro       string          `json:"erro,omitempty"`
}

// consulta é uma expressão PromQL com marcadores: {ns} (filtro de namespace), {janela} (intervalo do stat),
// {passo} (largura de cada coluna) e {taxa} (janela de rate, nunca menor que 1m).
type consulta struct {
	chave   string   // chave fixa da série; vazia = nome vem dos rótulos
	expr    string   //
	rotulos []string // rótulos que formam o nome da série, juntados por " · "
}

type definicao struct {
	id, tipo, forma, unidade string
	valor                    string // stat: expressão instantânea sobre {janela}
	consultas                []consulta
}

// MaxSeries é o limite de séries por gráfico; o resto vira "outras".
const MaxSeries = 7

var definicoes = []definicao{
	{id: "concluidos", tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(workflow_success{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_completed", expr: `sum(increase(workflow_success{ns}[{passo}])) or vector(0)`}}},
	{id: "falhas", tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `(sum(increase(workflow_failed{ns}[{janela}])) or vector(0)) + (sum(increase(workflow_timeout{ns}[{janela}])) or vector(0))`,
		consultas: []consulta{{chave: "s_failed", expr: `(sum(increase(workflow_failed{ns}[{passo}])) or vector(0)) + (sum(increase(workflow_timeout{ns}[{passo}])) or vector(0))`}}},
	{id: "backlog", tipo: "stat", forma: "linha", unidade: "n",
		valor:     `sum(approximate_backlog_count{ns,taskqueue!~"temporal_sys.*"}) or vector(0)`,
		consultas: []consulta{{chave: "s_backlog", expr: `sum(approximate_backlog_count{ns,taskqueue!~"temporal_sys.*"}) or vector(0)`}}},
	{id: "latencia", tipo: "stat", forma: "linha", unidade: "s",
		valor:     `histogram_quantile(0.95, sum by (le) (rate(service_latency_bucket{service_name="frontend",operation!~"Poll.*"}[{janela}])))`,
		consultas: []consulta{{chave: "s_p95", expr: `histogram_quantile(0.95, sum by (le) (rate(service_latency_bucket{service_name="frontend",operation!~"Poll.*"}[{taxa}])))`}}},
	{id: "erros", tipo: "stat", forma: "linha", unidade: "rps",
		valor:     `sum(rate(service_error_with_type[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_erros", expr: `sum(rate(service_error_with_type[{taxa}])) or vector(0)`}}},
	{id: "sem_worker", tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(no_poller_tasks{ns,taskqueue!~"temporal_sys.*|chronos-demo"}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_sem_worker", expr: `sum(increase(no_poller_tasks{ns,taskqueue!~"temporal_sys.*|chronos-demo"}[{passo}])) or vector(0)`}}},
	{id: "timeouts", tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(activity_timeout{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_timeouts", expr: `sum(increase(activity_timeout{ns}[{passo}])) or vector(0)`}}},

	{id: "resultados", tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{chave: "s_completed", expr: `sum(increase(workflow_success{ns}[{passo}]))`},
		{chave: "s_failed", expr: `sum(increase(workflow_failed{ns}[{passo}]))`},
		{chave: "s_timed_out", expr: `sum(increase(workflow_timeout{ns}[{passo}]))`},
		{chave: "s_terminated", expr: `sum(increase(workflow_terminate{ns}[{passo}]))`},
		{chave: "s_canceled", expr: `sum(increase(workflow_cancel{ns}[{passo}]))`},
	}},
	{id: "continue_as_new", tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (workflowType) (increase(workflow_continued_as_new{ns}[{passo}]))`, rotulos: []string{"workflowType"}},
	}},
	{id: "duracao_workflow", tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, workflowType) (rate(workflow_schedule_to_close_latency_bucket{ns}[{taxa}])))`, rotulos: []string{"workflowType"}},
	}},
	{id: "backlog_fila", tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (taskqueue, task_type) (approximate_backlog_count{ns,taskqueue!~"temporal_sys.*"})`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "espera_fila", tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, taskqueue, task_type) (rate(task_schedule_to_start_latency_bucket{ns,taskqueue!~"temporal_sys.*"}[{taxa}])))`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "entregas_fila", tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (taskqueue, task_type) (rate(poll_success{ns,taskqueue!~"temporal_sys.*"}[{taxa}]))`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "polls_vazios", tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (taskqueue, task_type) (rate(poll_timeouts{ns,taskqueue!~"temporal_sys.*"}[{taxa}]))`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "timeouts_atividade", tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (activityType, timeout_type) (increase(activity_timeout{ns}[{passo}]))`, rotulos: []string{"activityType", "timeout_type"}},
	}},
	{id: "requisicoes", tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (operation) (rate(service_requests{service_name="frontend"}[{taxa}]))`, rotulos: []string{"operation"}},
	}},
	{id: "latencia_op", tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, operation) (rate(service_latency_bucket{service_name="frontend",operation!~"Poll.*"}[{taxa}])))`, rotulos: []string{"operation"}},
	}},
	{id: "erros_tipo", tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (service_name, error_type) (rate(service_error_with_type[{taxa}]))`, rotulos: []string{"service_name", "error_type"}},
	}},
	{id: "persistencia", tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, operation) (rate(persistence_latency_bucket[{taxa}])))`, rotulos: []string{"operation"}},
	}},
	{id: "historico", tipo: "serie", forma: "linha", unidade: "B", consultas: []consulta{
		{chave: "s_p99", expr: `histogram_quantile(0.99, sum by (le) (rate(history_size_bucket{ns,operation="CompletionStats"}[{taxa}])))`},
	}},
	{id: "historico_eventos", tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{chave: "s_p99", expr: `histogram_quantile(0.99, sum by (le) (rate(history_count_bucket{ns,operation="CompletionStats"}[{taxa}])))`},
	}},

	// Seção Workers: métricas do SDK expostas pelo chronos-worker em /metrics (job chronos-worker, ADR 0006).
	{id: "w_workers", tipo: "stat", forma: "linha", unidade: "n",
		valor:     `sum(up{job="chronos-worker"}) or vector(0)`,
		consultas: []consulta{{chave: "s_workers", expr: `sum(up{job="chronos-worker"}) or vector(0)`}}},
	{id: "w_falhas", tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(temporal_activity_execution_failed{ns,job="chronos-worker"}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_falhas_activity", expr: `sum(increase(temporal_activity_execution_failed{ns,job="chronos-worker"}[{passo}])) or vector(0)`}}},
	{id: "w_duracao_activity", tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, activity_type) (rate(temporal_activity_execution_latency_bucket{ns,job="chronos-worker"}[{taxa}])))`, rotulos: []string{"activity_type"}},
	}},
	{id: "w_falhas_activity", tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (activity_type) (increase(temporal_activity_execution_failed{ns,job="chronos-worker"}[{passo}]))`, rotulos: []string{"activity_type"}},
	}},
	{id: "w_vagas", tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (task_queue, worker_type) (temporal_worker_task_slots_available{ns,job="chronos-worker"})`, rotulos: []string{"task_queue", "worker_type"}},
	}},
	{id: "w_pollers", tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (task_queue, poller_type) (temporal_num_pollers{ns,job="chronos-worker"})`, rotulos: []string{"task_queue", "poller_type"}},
	}},
}

// Intervalo resolve o período pedido: fim e duração vêm do navegador, com limites para não pesar no Prometheus.
func Intervalo(agora time.Time, inicio, fim int64) (time.Time, time.Time, time.Duration) {
	f := agora
	if fim > 0 && fim < agora.Unix() {
		f = time.Unix(fim, 0)
	}
	i := f.Add(-time.Hour)
	if inicio > 0 && inicio < f.Unix() {
		i = time.Unix(inicio, 0)
	}
	if d := f.Sub(i); d < 5*time.Minute {
		i = f.Add(-5 * time.Minute)
	} else if d > 31*24*time.Hour {
		i = f.Add(-31 * 24 * time.Hour)
	}
	// ~90 colunas por gráfico, em múltiplos do scrape (15s).
	passo := f.Sub(i) / 90
	passo = ((passo + 15*time.Second - 1) / (15 * time.Second)) * 15 * time.Second
	if passo < 15*time.Second {
		passo = 15 * time.Second
	}
	return i, f, passo
}

func duracaoProm(d time.Duration) string { return strconv.FormatInt(int64(d.Seconds()), 10) + "s" }

// Expandir troca os marcadores de uma consulta.
func Expandir(expr, namespace string, janela, passo time.Duration) string {
	taxa := passo
	if taxa < time.Minute {
		taxa = time.Minute
	}
	ns := `namespace=` + strconv.Quote(namespace)
	return strings.NewReplacer(
		"{ns,", "{"+ns+",",
		"{ns}", "{"+ns+"}",
		"{janela}", duracaoProm(janela),
		"{passo}", duracaoProm(passo),
		"{taxa}", duracaoProm(taxa),
	).Replace(expr)
}

type respostaProm struct {
	Status string `json:"status"`
	Error  string `json:"error"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"`
			Values [][]any           `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func (p *Prometheus) chamar(ctx context.Context, caminho string, q url.Values) (*respostaProm, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Base+caminho+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	var r respostaProm
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("prometheus: HTTP %d", resp.StatusCode)
	}
	if r.Status != "success" {
		return nil, fmt.Errorf("prometheus: %s", r.Error)
	}
	return &r, nil
}

// numero converte o valor textual do Prometheus; NaN e infinito não vão para o JSON.
func numero(v any) (float64, bool) {
	s, ok := v.(string)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func (p *Prometheus) instantanea(ctx context.Context, expr string, em time.Time) (*float64, error) {
	r, err := p.chamar(ctx, "/api/v1/query", url.Values{"query": {expr}, "time": {strconv.FormatInt(em.Unix(), 10)}})
	if err != nil {
		return nil, err
	}
	for _, x := range r.Data.Result {
		if len(x.Value) == 2 {
			if f, ok := numero(x.Value[1]); ok {
				return &f, nil
			}
		}
	}
	return nil, nil
}

func (p *Prometheus) intervalo(ctx context.Context, c consulta, expr string, inicio, fim time.Time, passo time.Duration) ([]Serie, error) {
	r, err := p.chamar(ctx, "/api/v1/query_range", url.Values{
		"query": {expr}, "start": {strconv.FormatInt(inicio.Unix(), 10)}, "end": {strconv.FormatInt(fim.Unix(), 10)},
		"step": {duracaoProm(passo)},
	})
	if err != nil {
		return nil, err
	}
	var out []Serie
	for _, x := range r.Data.Result {
		s := Serie{Chave: c.chave, Pontos: [][2]float64{}}
		if c.chave == "" {
			var partes []string
			for _, k := range c.rotulos {
				if v := x.Metric[k]; v != "" {
					partes = append(partes, v)
				}
			}
			s.Nome = strings.Join(partes, " · ")
			s.Chave = "r:" + s.Nome
		}
		for _, v := range x.Values {
			if len(v) != 2 {
				continue
			}
			t, ok := v[0].(float64)
			f, ok2 := numero(v[1])
			if ok && ok2 {
				s.Pontos = append(s.Pontos, [2]float64{t, f})
			}
		}
		if len(s.Pontos) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// Limitar mantém as MaxSeries séries de maior soma e junta o resto em uma série "outras".
func Limitar(series []Serie, unidade string) []Serie {
	soma := func(s Serie) float64 {
		t := 0.0
		for _, p := range s.Pontos {
			t += p[1]
		}
		return t
	}
	sort.SliceStable(series, func(i, j int) bool { return soma(series[i]) > soma(series[j]) })
	if len(series) <= MaxSeries {
		return series
	}
	manter, resto := series[:MaxSeries-1], series[MaxSeries-1:]
	// Somar latências ou tamanhos não faz sentido; para segundos e bytes, "outras" mostra o pior valor de cada instante.
	acc := map[float64]float64{}
	var tempos []float64
	for _, s := range resto {
		for _, p := range s.Pontos {
			v, existe := acc[p[0]]
			if !existe {
				tempos = append(tempos, p[0])
			}
			if unidade == "s" || unidade == "B" {
				acc[p[0]] = math.Max(v, p[1])
			} else {
				acc[p[0]] = v + p[1]
			}
		}
	}
	sort.Float64s(tempos)
	outras := Serie{Chave: "outras", Outras: true, Pontos: make([][2]float64, 0, len(tempos))}
	for _, t := range tempos {
		outras.Pontos = append(outras.Pontos, [2]float64{t, acc[t]})
	}
	return append(append([]Serie{}, manter...), outras)
}

// Coletar roda todas as consultas em paralelo. Um painel com erro não derruba os outros.
func (p *Prometheus) Coletar(ctx context.Context, namespace string, inicio, fim time.Time, passo time.Duration) RespostaMetricas {
	resp := RespostaMetricas{Atualizado: time.Now(), Inicio: inicio.Unix(), Fim: fim.Unix(), Passo: int64(passo.Seconds()), Paineis: []PainelMetrica{}}
	if p == nil {
		resp.Erro = ErrMetricasDesligadas.Error()
		return resp
	}
	resp.Disponivel = true
	janela := fim.Sub(inicio)
	paineis := make([]PainelMetrica, len(definicoes))
	var wg sync.WaitGroup
	for i, d := range definicoes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pm := PainelMetrica{ID: d.id, Tipo: d.tipo, Forma: d.forma, Unidade: d.unidade, Series: []Serie{}}
			var falhas []string
			if d.valor != "" {
				v, err := p.instantanea(ctx, Expandir(d.valor, namespace, janela, passo), fim)
				if err != nil {
					falhas = append(falhas, err.Error())
				}
				pm.Valor = v
			}
			for _, c := range d.consultas {
				ss, err := p.intervalo(ctx, c, Expandir(c.expr, namespace, janela, passo), inicio, fim, passo)
				if err != nil {
					falhas = append(falhas, err.Error())
					continue
				}
				pm.Series = append(pm.Series, ss...)
			}
			if d.tipo == "serie" {
				pm.Series = Limitar(pm.Series, d.unidade)
			}
			if len(falhas) > 0 {
				pm.Erro = falhas[0]
			}
			paineis[i] = pm
		}()
	}
	wg.Wait()
	resp.Paineis = paineis
	todos := true
	for _, pm := range paineis {
		if pm.Erro == "" {
			todos = false
			break
		}
	}
	if todos && len(paineis) > 0 {
		resp.Erro = paineis[0].Erro
	}
	return resp
}
