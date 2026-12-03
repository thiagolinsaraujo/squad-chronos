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
	Unidade string   `json:"unidade"` // "n" (contagem), "rps" (por segundo), "s" (segundos), "B" (bytes), "usd" (dólares), "pct" (0 a 1)
	Valor   *float64 `json:"valor,omitempty"`
	Series  []Serie  `json:"series"`
	Erro    string   `json:"erro,omitempty"`
	Demo    bool     `json:"demo,omitempty"` // dados de exemplo (chronos painel --demo), não vieram do Prometheus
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
	grupo                    string // aba ou seção que mostra o painel: saude, workers, fluxo, ia, qualidade
	valor                    string // stat: expressão instantânea sobre {janela}
	consultas                []consulta
	exemplo                  exemplo // séries de exemplo do modo demo (só métricas chronos_*)
}

// exemplo descreve as séries de exemplo de um painel da fábrica no modo demo.
type exemplo struct {
	valor float64  // stat: número mostrado
	base  float64  // valor típico de cada ponto
	nomes []string // séries nomeadas por rótulos; vazio = uma série por consulta com chave fixa
}

// Grupos de painéis. Sem grupo na requisição, /api/metricas devolve GruposPadrao (aba Saúde).
const (
	GrupoSaude     = "saude"
	GrupoWorkers   = "workers"
	GrupoFluxo     = "fluxo"
	GrupoIA        = "ia"
	GrupoQualidade = "qualidade"
)

// GruposPadrao é o que /api/metricas devolve sem ?grupo.
var GruposPadrao = []string{GrupoSaude, GrupoWorkers}

// daFabrica indica se o grupo lê métricas chronos_* (as únicas com exemplos no modo demo).
func daFabrica(grupo string) bool {
	return grupo == GrupoFluxo || grupo == GrupoIA || grupo == GrupoQualidade
}

// MaxSeries é o limite de séries por gráfico; o resto vira "outras".
const MaxSeries = 7

var definicoes = []definicao{
	{id: "concluidos", grupo: GrupoSaude, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(workflow_success{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_completed", expr: `sum(increase(workflow_success{ns}[{passo}])) or vector(0)`}}},
	{id: "falhas", grupo: GrupoSaude, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `(sum(increase(workflow_failed{ns}[{janela}])) or vector(0)) + (sum(increase(workflow_timeout{ns}[{janela}])) or vector(0))`,
		consultas: []consulta{{chave: "s_failed", expr: `(sum(increase(workflow_failed{ns}[{passo}])) or vector(0)) + (sum(increase(workflow_timeout{ns}[{passo}])) or vector(0))`}}},
	{id: "backlog", grupo: GrupoSaude, tipo: "stat", forma: "linha", unidade: "n",
		valor:     `sum(approximate_backlog_count{ns,taskqueue!~"temporal_sys.*"}) or vector(0)`,
		consultas: []consulta{{chave: "s_backlog", expr: `sum(approximate_backlog_count{ns,taskqueue!~"temporal_sys.*"}) or vector(0)`}}},
	{id: "latencia", grupo: GrupoSaude, tipo: "stat", forma: "linha", unidade: "s",
		valor:     `histogram_quantile(0.95, sum by (le) (rate(service_latency_bucket{service_name="frontend",operation!~"Poll.*"}[{janela}])))`,
		consultas: []consulta{{chave: "s_p95", expr: `histogram_quantile(0.95, sum by (le) (rate(service_latency_bucket{service_name="frontend",operation!~"Poll.*"}[{taxa}])))`}}},
	{id: "erros", grupo: GrupoSaude, tipo: "stat", forma: "linha", unidade: "rps",
		valor:     `sum(rate(service_error_with_type[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_erros", expr: `sum(rate(service_error_with_type[{taxa}])) or vector(0)`}}},
	{id: "sem_worker", grupo: GrupoSaude, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(no_poller_tasks{ns,taskqueue!~"temporal_sys.*|chronos-demo"}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_sem_worker", expr: `sum(increase(no_poller_tasks{ns,taskqueue!~"temporal_sys.*|chronos-demo"}[{passo}])) or vector(0)`}}},
	{id: "timeouts", grupo: GrupoSaude, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(activity_timeout{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_timeouts", expr: `sum(increase(activity_timeout{ns}[{passo}])) or vector(0)`}}},

	{id: "resultados", grupo: GrupoSaude, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{chave: "s_completed", expr: `sum(increase(workflow_success{ns}[{passo}]))`},
		{chave: "s_failed", expr: `sum(increase(workflow_failed{ns}[{passo}]))`},
		{chave: "s_timed_out", expr: `sum(increase(workflow_timeout{ns}[{passo}]))`},
		{chave: "s_terminated", expr: `sum(increase(workflow_terminate{ns}[{passo}]))`},
		{chave: "s_canceled", expr: `sum(increase(workflow_cancel{ns}[{passo}]))`},
	}},
	{id: "continue_as_new", grupo: GrupoSaude, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (workflowType) (increase(workflow_continued_as_new{ns}[{passo}]))`, rotulos: []string{"workflowType"}},
	}},
	{id: "duracao_workflow", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, workflowType) (rate(workflow_schedule_to_close_latency_bucket{ns}[{taxa}])))`, rotulos: []string{"workflowType"}},
	}},
	{id: "backlog_fila", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (taskqueue, task_type) (approximate_backlog_count{ns,taskqueue!~"temporal_sys.*"})`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "espera_fila", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, taskqueue, task_type) (rate(task_schedule_to_start_latency_bucket{ns,taskqueue!~"temporal_sys.*"}[{taxa}])))`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "entregas_fila", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (taskqueue, task_type) (rate(poll_success{ns,taskqueue!~"temporal_sys.*"}[{taxa}]))`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "polls_vazios", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (taskqueue, task_type) (rate(poll_timeouts{ns,taskqueue!~"temporal_sys.*"}[{taxa}]))`, rotulos: []string{"taskqueue", "task_type"}},
	}},
	{id: "timeouts_atividade", grupo: GrupoSaude, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (activityType, timeout_type) (increase(activity_timeout{ns}[{passo}]))`, rotulos: []string{"activityType", "timeout_type"}},
	}},
	{id: "requisicoes", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (operation) (rate(service_requests{service_name="frontend"}[{taxa}]))`, rotulos: []string{"operation"}},
	}},
	{id: "latencia_op", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, operation) (rate(service_latency_bucket{service_name="frontend",operation!~"Poll.*"}[{taxa}])))`, rotulos: []string{"operation"}},
	}},
	{id: "erros_tipo", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "rps", consultas: []consulta{
		{expr: `sum by (service_name, error_type) (rate(service_error_with_type[{taxa}]))`, rotulos: []string{"service_name", "error_type"}},
	}},
	{id: "persistencia", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, operation) (rate(persistence_latency_bucket[{taxa}])))`, rotulos: []string{"operation"}},
	}},
	{id: "historico", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "B", consultas: []consulta{
		{chave: "s_p99", expr: `histogram_quantile(0.99, sum by (le) (rate(history_size_bucket{ns,operation="CompletionStats"}[{taxa}])))`},
	}},
	{id: "historico_eventos", grupo: GrupoSaude, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{chave: "s_p99", expr: `histogram_quantile(0.99, sum by (le) (rate(history_count_bucket{ns,operation="CompletionStats"}[{taxa}])))`},
	}},

	// Seção Workers: métricas do SDK expostas pelo chronos-worker em /metrics (job chronos-worker, ADR 0006).
	{id: "w_workers", grupo: GrupoWorkers, tipo: "stat", forma: "linha", unidade: "n",
		valor:     `sum(up{job="chronos-worker"}) or vector(0)`,
		consultas: []consulta{{chave: "s_workers", expr: `sum(up{job="chronos-worker"}) or vector(0)`}}},
	{id: "w_falhas", grupo: GrupoWorkers, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(temporal_activity_execution_failed{ns,job="chronos-worker"}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_falhas_activity", expr: `sum(increase(temporal_activity_execution_failed{ns,job="chronos-worker"}[{passo}])) or vector(0)`}}},
	{id: "w_duracao_activity", grupo: GrupoWorkers, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, activity_type) (rate(temporal_activity_execution_latency_bucket{ns,job="chronos-worker"}[{taxa}])))`, rotulos: []string{"activity_type"}},
	}},
	{id: "w_falhas_activity", grupo: GrupoWorkers, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (activity_type) (increase(temporal_activity_execution_failed{ns,job="chronos-worker"}[{passo}]))`, rotulos: []string{"activity_type"}},
	}},
	{id: "w_vagas", grupo: GrupoWorkers, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (task_queue, worker_type) (temporal_worker_task_slots_available{ns,job="chronos-worker"})`, rotulos: []string{"task_queue", "worker_type"}},
	}},
	{id: "w_pollers", grupo: GrupoWorkers, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (task_queue, poller_type) (temporal_num_pollers{ns,job="chronos-worker"})`, rotulos: []string{"task_queue", "poller_type"}},
	}},

	// Métricas da fábrica (chronos_*, emenda de 2026-12-02 ao ADR 0006), emitidas pelos workflows e coletadas no job chronos-worker.
	// Contadores saem sem _total; timers viram histogramas em segundos (_bucket).

	// Aba Fluxo, seção "Métricas da fábrica".
	{id: "fl_lead", grupo: GrupoFluxo, tipo: "stat", forma: "linha", unidade: "s",
		valor:     `histogram_quantile(0.95, sum by (le) (increase(chronos_lead_time_bucket{ns,workflow="StoryWorkflow",etapa="concluida"}[{janela}])))`,
		consultas: []consulta{{chave: "s_p95", expr: `histogram_quantile(0.95, sum by (le) (rate(chronos_lead_time_bucket{ns,workflow="StoryWorkflow",etapa="concluida"}[{taxa}])))`}},
		exemplo:   exemplo{valor: 5400, base: 5000}},
	{id: "fl_espera", grupo: GrupoFluxo, tipo: "stat", forma: "linha", unidade: "s",
		valor:     `histogram_quantile(0.95, sum by (le) (increase(chronos_espera_humana_bucket{ns}[{janela}])))`,
		consultas: []consulta{{chave: "s_p95", expr: `histogram_quantile(0.95, sum by (le) (rate(chronos_espera_humana_bucket{ns}[{taxa}])))`}},
		exemplo:   exemplo{valor: 1500, base: 1200}},
	{id: "fl_pendencias", grupo: GrupoFluxo, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_pendencias{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_pendencias", expr: `sum(increase(chronos_pendencias{ns}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 12, base: 1}},
	{id: "fl_decisoes", grupo: GrupoFluxo, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_decisoes{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_decisoes", expr: `sum(increase(chronos_decisoes{ns}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 10, base: 1}},
	{id: "fl_lead_workflow", grupo: GrupoFluxo, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, workflow) (rate(chronos_lead_time_bucket{ns}[{taxa}])))`, rotulos: []string{"workflow"}},
	}, exemplo: exemplo{base: 4000, nomes: []string{"StoryWorkflow", "PlanejamentoWorkflow", "OnboardingProjetoWorkflow"}}},
	{id: "fl_etapa_duracao", grupo: GrupoFluxo, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, etapa) (rate(chronos_etapa_duracao_bucket{ns}[{taxa}])))`, rotulos: []string{"etapa"}},
	}, exemplo: exemplo{base: 900, nomes: []string{"implementacao", "verificacao", "revisao", "integracao"}}},
	{id: "fl_espera_motivo", grupo: GrupoFluxo, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, motivo) (rate(chronos_espera_humana_bucket{ns}[{taxa}])))`, rotulos: []string{"motivo"}},
	}, exemplo: exemplo{base: 1200, nomes: []string{"fabrica.motivo.artefato", "fabrica.motivo.decisao_revisao", "fabrica.motivo.limite"}}},
	{id: "fl_pendencias_motivo", grupo: GrupoFluxo, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (motivo) (increase(chronos_pendencias{ns}[{passo}]))`, rotulos: []string{"motivo"}},
	}, exemplo: exemplo{base: 1, nomes: []string{"fabrica.motivo.artefato", "fabrica.motivo.decisao_revisao", "fabrica.motivo.limite"}}},
	{id: "fl_encerramentos", grupo: GrupoFluxo, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (etapa) (increase(chronos_encerramentos{ns}[{passo}]))`, rotulos: []string{"etapa"}},
	}, exemplo: exemplo{base: 1, nomes: []string{"concluida", "devolvida", "falhou"}}},

	// Aba IA: consumo das CLIs de IA (ExecutarSkill).
	{id: "ia_custo", grupo: GrupoIA, tipo: "stat", forma: "colunas", unidade: "usd",
		valor:     `(sum(increase(chronos_ia_custo_microdolares{ns}[{janela}])) or vector(0)) / 1e6`,
		consultas: []consulta{{chave: "s_custo", expr: `(sum(increase(chronos_ia_custo_microdolares{ns}[{passo}])) or vector(0)) / 1e6`}},
		exemplo:   exemplo{valor: 18.42, base: 0.2}},
	{id: "ia_tokens", grupo: GrupoIA, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_ia_tokens{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_tokens", expr: `sum(increase(chronos_ia_tokens{ns}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 4_820_000, base: 50_000}},
	{id: "ia_execucoes", grupo: GrupoIA, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_ia_execucoes{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_execucoes", expr: `sum(increase(chronos_ia_execucoes{ns}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 46, base: 1}},
	{id: "ia_erros", grupo: GrupoIA, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_ia_execucoes{ns,status="erro"}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_erros_ia", expr: `sum(increase(chronos_ia_execucoes{ns,status="erro"}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 2, base: 0.3}},
	{id: "ia_custo_modelo", grupo: GrupoIA, tipo: "serie", forma: "colunas", unidade: "usd", consultas: []consulta{
		{expr: `sum by (modelo) (increase(chronos_ia_custo_microdolares{ns}[{passo}])) / 1e6`, rotulos: []string{"modelo"}},
	}, exemplo: exemplo{base: 0.15, nomes: []string{"claude-opus-4-5", "claude-sonnet-4-5", "claude-haiku-4-5"}}},
	{id: "ia_custo_etapa", grupo: GrupoIA, tipo: "serie", forma: "colunas", unidade: "usd", consultas: []consulta{
		{expr: `sum by (etapa) (increase(chronos_ia_custo_microdolares{ns}[{passo}])) / 1e6`, rotulos: []string{"etapa"}},
	}, exemplo: exemplo{base: 0.15, nomes: []string{"implementacao", "revisao", "planejamento"}}},
	{id: "ia_tokens_tipo", grupo: GrupoIA, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (tipo) (increase(chronos_ia_tokens{ns}[{passo}]))`, rotulos: []string{"tipo"}},
	}, exemplo: exemplo{base: 30_000, nomes: []string{"cache_leitura", "entrada", "saida", "cache_escrita"}}},
	{id: "ia_tokens_cli", grupo: GrupoIA, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (cli) (increase(chronos_ia_tokens{ns}[{passo}]))`, rotulos: []string{"cli"}},
	}, exemplo: exemplo{base: 40_000, nomes: []string{"claude", "codex", "gemini"}}},
	{id: "ia_execucoes_status", grupo: GrupoIA, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (status) (increase(chronos_ia_execucoes{ns}[{passo}]))`, rotulos: []string{"status"}},
	}, exemplo: exemplo{base: 1, nomes: []string{"concluido", "mudancas", "bloqueado", "erro"}}},
	{id: "ia_duracao", grupo: GrupoIA, tipo: "serie", forma: "linha", unidade: "s", consultas: []consulta{
		{expr: `histogram_quantile(0.95, sum by (le, cli, etapa) (rate(chronos_ia_duracao_bucket{ns}[{taxa}])))`, rotulos: []string{"cli", "etapa"}},
	}, exemplo: exemplo{base: 600, nomes: []string{"claude · implementacao", "codex · revisao", "claude · planejamento"}}},

	// Aba Qualidade: gates, primeira passada, revisão e iterações das stories.
	{id: "q_primeira_verde", grupo: GrupoQualidade, tipo: "stat", forma: "linha", unidade: "pct",
		valor:     `sum(increase(chronos_story_primeira_passada{ns,resultado="verde"}[{janela}])) / sum(increase(chronos_story_primeira_passada{ns}[{janela}]))`,
		consultas: []consulta{{chave: "s_verde", expr: `sum(increase(chronos_story_primeira_passada{ns,resultado="verde"}[{taxa}])) / sum(increase(chronos_story_primeira_passada{ns}[{taxa}]))`}},
		exemplo:   exemplo{valor: 0.68, base: 0.65}},
	{id: "q_gates_falhos", grupo: GrupoQualidade, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_gates{ns,status!="ok"}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_gates_falhos", expr: `sum(increase(chronos_gates{ns,status!="ok"}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 9, base: 0.5}},
	{id: "q_achados", grupo: GrupoQualidade, tipo: "stat", forma: "colunas", unidade: "n",
		valor:     `sum(increase(chronos_revisao_achados{ns}[{janela}])) or vector(0)`,
		consultas: []consulta{{chave: "s_achados", expr: `sum(increase(chronos_revisao_achados{ns}[{passo}])) or vector(0)`}},
		exemplo:   exemplo{valor: 23, base: 1}},
	// A soma das iterações só conta stories concluídas ou devolvidas; o divisor usa as mesmas etapas finais.
	{id: "q_iteracoes", grupo: GrupoQualidade, tipo: "stat", forma: "linha", unidade: "n",
		valor:     `sum(increase(chronos_story_iteracoes{ns}[{janela}])) / sum(increase(chronos_encerramentos{ns,workflow="StoryWorkflow",etapa=~"concluida|devolvida"}[{janela}]))`,
		consultas: []consulta{{chave: "s_iteracoes", expr: `sum(increase(chronos_story_iteracoes{ns}[{taxa}])) / sum(increase(chronos_encerramentos{ns,workflow="StoryWorkflow",etapa=~"concluida|devolvida"}[{taxa}]))`}},
		exemplo:   exemplo{valor: 1.8, base: 1.7}},
	{id: "q_gates", grupo: GrupoQualidade, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (gate, status) (increase(chronos_gates{ns}[{passo}]))`, rotulos: []string{"gate", "status"}},
	}, exemplo: exemplo{base: 1, nomes: []string{"testes · ok", "lint · ok", "build · ok", "testes · falhou", "lint · pulado"}}},
	{id: "q_gates_componente", grupo: GrupoQualidade, tipo: "serie", forma: "linha", unidade: "n", consultas: []consulta{
		{expr: `sum by (componente) (increase(chronos_gates{ns,status="falhou"}[{passo}]))`, rotulos: []string{"componente"}},
	}, exemplo: exemplo{base: 0.6, nomes: []string{"api", "web", "mobile"}}},
	{id: "q_achados_categoria", grupo: GrupoQualidade, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{expr: `sum by (categoria) (increase(chronos_revisao_achados{ns}[{passo}]))`, rotulos: []string{"categoria"}},
	}, exemplo: exemplo{base: 1, nomes: []string{"patch", "defer", "decision-needed"}}},
	{id: "q_primeira_passada", grupo: GrupoQualidade, tipo: "serie", forma: "colunas", unidade: "n", consultas: []consulta{
		{chave: "s_verde", expr: `sum(increase(chronos_story_primeira_passada{ns,resultado="verde"}[{passo}]))`},
		{chave: "s_vermelho", expr: `sum(increase(chronos_story_primeira_passada{ns,resultado="vermelho"}[{passo}]))`},
	}, exemplo: exemplo{base: 1}},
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
	// Somar latências, tamanhos ou proporções não faz sentido; para segundos, bytes e %, "outras" mostra o pior valor de cada instante.
	acc := map[float64]float64{}
	var tempos []float64
	for _, s := range resto {
		for _, p := range s.Pontos {
			v, existe := acc[p[0]]
			if !existe {
				tempos = append(tempos, p[0])
			}
			if unidade == "s" || unidade == "B" || unidade == "pct" {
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

// filtrarDefinicoes devolve as definições dos grupos pedidos, na ordem de definicoes. Grupo desconhecido não devolve nada.
func filtrarDefinicoes(grupos []string) []definicao {
	var out []definicao
	for _, d := range definicoes {
		for _, g := range grupos {
			if d.grupo == g {
				out = append(out, d)
				break
			}
		}
	}
	return out
}

// semDados indica que o painel não tem nada a mostrar: número ausente ou zero e todos os pontos em zero.
func semDados(pm PainelMetrica) bool {
	if pm.Valor != nil && *pm.Valor != 0 {
		return false
	}
	for _, s := range pm.Series {
		for _, p := range s.Pontos {
			if p[1] != 0 {
				return false
			}
		}
	}
	return true
}

// pontosExemplo gera uma série determinística (sem aleatório) em torno de base, um ponto por passo.
// Contagens são arredondadas e os zeros ficam de fora, como nas colunas reais.
func pontosExemplo(inicio, fim time.Time, passo time.Duration, base, fase float64, contagem bool) [][2]float64 {
	pontos := [][2]float64{}
	if passo <= 0 {
		return pontos
	}
	p := int64(passo.Seconds())
	for t, i := (inicio.Unix()+p-1)/p*p, 0; t <= fim.Unix(); t, i = t+p, i+1 {
		x := float64(i)
		v := base * (1 + 0.35*math.Sin(x*0.23+fase) + 0.15*math.Sin(x*0.071+2*fase))
		if contagem {
			v = math.Round(v * (0.6 + 0.6*math.Sin(x*1.7+fase)))
			if v <= 0 {
				continue
			}
		} else {
			v = math.Round(v*1000) / 1000
		}
		pontos = append(pontos, [2]float64{float64(t), v})
	}
	return pontos
}

// painelExemplo monta o painel de exemplo de uma definição da fábrica (modo demo).
func painelExemplo(d definicao, inicio, fim time.Time, passo time.Duration) PainelMetrica {
	pm := PainelMetrica{ID: d.id, Tipo: d.tipo, Forma: d.forma, Unidade: d.unidade, Series: []Serie{}, Demo: true}
	contagem := d.unidade == "n" && d.forma == "colunas"
	if d.tipo == "stat" {
		v := d.exemplo.valor
		pm.Valor = &v
		if len(d.consultas) > 0 {
			pm.Series = append(pm.Series, Serie{Chave: d.consultas[0].chave, Pontos: pontosExemplo(inicio, fim, passo, d.exemplo.base, 0, contagem)})
		}
		return pm
	}
	if len(d.exemplo.nomes) == 0 {
		for i, c := range d.consultas {
			pm.Series = append(pm.Series, Serie{Chave: c.chave, Pontos: pontosExemplo(inicio, fim, passo, d.exemplo.base/float64(i+1), float64(i), contagem)})
		}
		return pm
	}
	for i, n := range d.exemplo.nomes {
		escala := 1 - 0.15*float64(i)
		pm.Series = append(pm.Series, Serie{Chave: "r:" + n, Nome: n, Pontos: pontosExemplo(inicio, fim, passo, d.exemplo.base*escala, float64(i)*1.3, contagem)})
	}
	return pm
}

// Coletar roda as consultas dos grupos pedidos em paralelo. Um painel com erro não derruba os outros.
// Com demo, os painéis da fábrica sem dados (ou sem Prometheus) recebem séries de exemplo marcadas com Demo.
func (p *Prometheus) Coletar(ctx context.Context, namespace string, inicio, fim time.Time, passo time.Duration, grupos []string, demo bool) RespostaMetricas {
	resp := RespostaMetricas{Atualizado: time.Now(), Inicio: inicio.Unix(), Fim: fim.Unix(), Passo: int64(passo.Seconds()), Paineis: []PainelMetrica{}}
	defs := filtrarDefinicoes(grupos)
	soFabrica := len(defs) > 0
	for _, d := range defs {
		soFabrica = soFabrica && daFabrica(d.grupo)
	}
	if p == nil && !(demo && soFabrica) {
		resp.Erro = ErrMetricasDesligadas.Error()
		return resp
	}
	resp.Disponivel = true
	if p == nil {
		for _, d := range defs {
			resp.Paineis = append(resp.Paineis, painelExemplo(d, inicio, fim, passo))
		}
		return resp
	}
	janela := fim.Sub(inicio)
	paineis := make([]PainelMetrica, len(defs))
	var wg sync.WaitGroup
	for i, d := range defs {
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
	if demo {
		trocarPorExemplos(defs, paineis, inicio, fim, passo)
	}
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

// trocarPorExemplos põe exemplos num grupo da fábrica só quando o grupo inteiro está sem dados e sem erro.
// Assim um zero real ao lado de outros dados reais continua zero, e um erro do Prometheus continua visível.
func trocarPorExemplos(defs []definicao, paineis []PainelMetrica, inicio, fim time.Time, passo time.Duration) {
	vazio := map[string]bool{}
	var ordem []string
	for i, d := range defs {
		if !daFabrica(d.grupo) {
			continue
		}
		if _, visto := vazio[d.grupo]; !visto {
			vazio[d.grupo] = true
			ordem = append(ordem, d.grupo)
		}
		if paineis[i].Erro != "" || !semDados(paineis[i]) {
			vazio[d.grupo] = false
		}
	}
	for _, g := range ordem {
		if !vazio[g] {
			continue
		}
		for i, d := range defs {
			if d.grupo == g {
				paineis[i] = painelExemplo(d, inicio, fim, passo)
			}
		}
	}
}
