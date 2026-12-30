package painel

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"squad-chronos/comum/i18n"
)

// Etapas na ordem do fluxo (contrato do ADR 0005).
var Etapas = []string{
	"onboarding", "analise", "planejamento", "solucao", "implementacao", "verificacao",
	"revisao", "aguardando-humano", "integracao", "concluida", "devolvida", "falhou",
}

//go:embed pagina.html
var paginaHTML string

// estatico guarda o CSS e o JS da página, servidos em /estatico/ (a CSP só aceita a própria origem).
//
//go:embed estatico
var estatico embed.FS

var pagina = template.Must(template.New("painel").Parse(paginaHTML))

// Servidor serve a página e a API do painel.
type Servidor struct {
	Cliente    Cliente
	URLUI      string      // base da Temporal UI, ex.: http://localhost:8233
	Prometheus *Prometheus // nil se a observabilidade estiver desligada (a aba Saúde explica como ligar)
	Squad      string      // squad desta instalação, pré-selecionada no filtro
	Demo       bool        // chronos painel --demo: painéis da fábrica sem dados mostram exemplos
	Janela     time.Duration
	Limite     int
}

// Resposta é o corpo de /api/execucoes.
type Resposta struct {
	Atualizado time.Time  `json:"atualizado"`
	Namespace  string     `json:"namespace"`
	Execucoes  []Execucao `json:"execucoes"`
	Erro       string     `json:"erro,omitempty"`
}

// Consulta monta o filtro de visibilidade: execuções com Etapa, abertas ou fechadas dentro da janela.
func Consulta(agora time.Time, janela time.Duration) string {
	desde := agora.Add(-janela).UTC().Format(time.RFC3339)
	return fmt.Sprintf(`Etapa IS NOT NULL AND (ExecutionStatus = "Running" OR CloseTime > "%s")`, desde)
}

// Filtrar remove demonstrações já encerradas: elas só existem para mostrar o painel funcionando.
func Filtrar(es []Execucao) []Execucao {
	out := es[:0:0]
	for _, e := range es {
		if e.Demo && e.Status != "running" {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Handler devolve as rotas do painel.
func (s *Servidor) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.pagina)
	mux.HandleFunc("/api/execucoes", s.execucoes)
	mux.HandleFunc("/api/pendencias", s.pendencias)
	mux.HandleFunc("/api/metricas", s.metricas)
	mux.Handle("/estatico/", http.FileServerFS(estatico))
	return soLocal(mux)
}

// soLocal recusa pedidos com Host de outro nome: o painel escuta só em 127.0.0.1, mas um site aberto no navegador
// poderia apontar o próprio domínio para cá (DNS rebinding) e ler os detalhes das pendências.
func soLocal(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch (&url.URL{Host: r.Host}).Hostname() {
		case "localhost", "127.0.0.1", "::1":
			h.ServeHTTP(w, r)
		default:
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
		}
	})
}

func (s *Servidor) pagina(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	etapas := make([]map[string]string, len(Etapas))
	for i, e := range Etapas {
		etapas[i] = map[string]string{"id": e, "nome": i18n.T("painel.etapa." + e)}
	}
	textos := map[string]string{}
	for _, k := range chavesPagina {
		textos[k] = i18n.T("painel." + k)
	}
	cfg, _ := json.Marshal(map[string]any{
		"idioma": i18n.Atual(), "namespace": s.Cliente.Namespace, "urlUI": s.URLUI, "metricas": s.Prometheus != nil,
		"squad": s.Squad, "etapas": etapas, "textos": textos, "motivos": TextosMotivos(), "demo": s.Demo,
	})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:")
	pagina.Execute(w, map[string]any{"Idioma": i18n.Atual(), "Titulo": i18n.T("painel.titulo"), "Config": string(cfg)})
}

// prefixoMotivo marca os códigos de motivo das pausas humanas (rótulo `motivo` das métricas chronos_*).
const prefixoMotivo = "fabrica.motivo."

// TextosMotivos traduz os códigos fabrica.motivo.* no idioma atual, para a página mostrar o rótulo `motivo` como texto.
func TextosMotivos() map[string]string {
	out := map[string]string{}
	for _, k := range i18n.Chaves("en") {
		if strings.HasPrefix(k, prefixoMotivo) {
			out[k] = i18n.T(k)
		}
	}
	return out
}

// chavesPagina são os textos que a página usa no navegador (prefixo "painel.").
var chavesPagina = []string{
	"titulo", "atualizado", "atualizando", "ativas", "aguardando", "falhas", "concluidas",
	"filtro_squad", "filtro_pais", "filtro_projeto", "filtro_busca", "todos", "mostrar_demo", "demo",
	"vazio_titulo", "vazio_texto", "vazio_demo", "coluna_vazia", "erro", "abrir_temporal",
	// O que espera uma pessoa (Quadro) e a operação (Saúde)
	"a_titulo", "a_ha", "a_detalhe", "a_decidir", "a_copiar", "a_copiado", "a_sem_resposta", "a_mais",
	"o_titulo", "o_desligada", "o_sem_resposta", "o_backup", "o_logs", "o_contagem", "o_nunca", "o_falhou",
	"o_backup_falhou", "o_logs_falhou",
	"iniciada", "status_running", "status_completed", "status_failed", "status_terminated", "status_canceled",
	"status_timed_out", "status_continued_as_new", "sem_story", "outra_etapa",
	// Navegação e controles
	"pular", "aba_quadro", "aba_fluxo", "aba_saude", "tema", "tema_auto", "tema_claro", "tema_escuro",
	"auto_atualizar", "desligado", "atualizar_agora", "periodo", "personalizado", "redefinir_zoom", "zoom_dica",
	"ver_tabela", "expandir", "recolher", "sem_dados", "outras", "atalhos", "atalhos_texto", "fechar",
	"col_instante", "col_story", "col_espera", "col_projeto",
	// Fluxo (calculado das execuções)
	"f_funil", "f_funil_desc", "f_idade", "f_idade_desc", "f_vazao", "f_vazao_desc", "f_squads", "f_squads_desc",
	"f_espera", "f_espera_desc", "f_sem_espera", "f_lead", "f_lead_vazio", "f_em_fluxo",
	// Saúde (Prometheus)
	"m_desligado_titulo", "m_desligado_texto", "m_erro", "m_concluidos", "m_falhas", "m_backlog", "m_latencia", "m_erros",
	"p_resultados", "p_resultados_desc", "p_backlog_fila", "p_backlog_fila_desc", "p_requisicoes", "p_requisicoes_desc",
	"p_latencia_op", "p_latencia_op_desc", "p_erros_tipo", "p_erros_tipo_desc", "p_persistencia", "p_persistencia_desc",
	"s_completed", "s_failed", "s_timed_out", "s_terminated", "s_canceled", "s_backlog", "s_p95", "s_erros",
	"m_sem_worker", "m_timeouts", "p_duracao_workflow", "p_duracao_workflow_desc", "p_espera_fila", "p_espera_fila_desc",
	"p_entregas_fila", "p_entregas_fila_desc", "p_polls_vazios", "p_polls_vazios_desc", "p_timeouts_atividade",
	"p_timeouts_atividade_desc", "p_historico", "p_historico_desc", "p_historico_eventos", "p_historico_eventos_desc",
	"p_continue_as_new", "p_continue_as_new_desc", "s_sem_worker", "s_timeouts", "s_p99",
	// Saúde, seção Workers (métricas do SDK)
	"w_secao", "w_secao_desc", "m_w_workers", "m_w_falhas", "s_workers", "s_falhas_activity",
	"p_w_duracao_activity", "p_w_duracao_activity_desc", "p_w_falhas_activity", "p_w_falhas_activity_desc",
	"p_w_vagas", "p_w_vagas_desc", "p_w_pollers", "p_w_pollers_desc",
	// Métricas da fábrica (chronos_*): abas IA e Qualidade e seção da aba Fluxo
	"aba_ia", "aba_qualidade", "dados_exemplo", "m_desligado_fabrica", "fl_secao", "fl_secao_desc", "ia_secao_desc", "q_secao_desc",
	"m_fl_lead", "m_fl_espera", "m_fl_pendencias", "m_fl_decisoes",
	"p_fl_lead_workflow", "p_fl_lead_workflow_desc", "p_fl_etapa_duracao", "p_fl_etapa_duracao_desc",
	"p_fl_espera_motivo", "p_fl_espera_motivo_desc", "p_fl_pendencias_motivo", "p_fl_pendencias_motivo_desc",
	"p_fl_encerramentos", "p_fl_encerramentos_desc", "s_pendencias", "s_decisoes",
	"m_ia_custo", "m_ia_tokens", "m_ia_execucoes", "m_ia_erros",
	"p_ia_custo_modelo", "p_ia_custo_modelo_desc", "p_ia_custo_etapa", "p_ia_custo_etapa_desc",
	"p_ia_tokens_tipo", "p_ia_tokens_tipo_desc", "p_ia_tokens_cli", "p_ia_tokens_cli_desc",
	"p_ia_execucoes_status", "p_ia_execucoes_status_desc", "p_ia_duracao", "p_ia_duracao_desc",
	"s_custo", "s_tokens", "s_execucoes", "s_erros_ia",
	"m_q_primeira_verde", "m_q_gates_falhos", "m_q_achados", "m_q_iteracoes",
	"p_q_gates", "p_q_gates_desc", "p_q_gates_componente", "p_q_gates_componente_desc",
	"p_q_achados_categoria", "p_q_achados_categoria_desc", "p_q_primeira_passada", "p_q_primeira_passada_desc",
	"s_verde", "s_vermelho", "s_gates_falhos", "s_achados", "s_iteracoes",
}

func (s *Servidor) execucoes(w http.ResponseWriter, r *http.Request) {
	ctx, cancelar := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancelar()
	resp := Resposta{Atualizado: time.Now(), Namespace: s.Cliente.Namespace, Execucoes: []Execucao{}}
	es, err := s.Cliente.Listar(ctx, Consulta(time.Now(), s.Janela), s.Limite)
	if err != nil {
		resp.Erro = err.Error()
	} else {
		resp.Execucoes = Filtrar(es)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(resp)
}

// Grupos lê ?grupo (vírgulas ou repetido); sem grupo, devolve GruposPadrao.
func Grupos(q []string) []string {
	var out []string
	for _, v := range q {
		for _, g := range strings.Split(v, ",") {
			if g = strings.TrimSpace(g); g != "" {
				out = append(out, g)
			}
		}
	}
	if len(out) == 0 {
		return GruposPadrao
	}
	return out
}

// metricas devolve os painéis dos grupos pedidos para o intervalo pedido (?grupo=&inicio=&fim=, em segundos Unix).
func (s *Servidor) metricas(w http.ResponseWriter, r *http.Request) {
	ctx, cancelar := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancelar()
	num := func(k string) int64 { n, _ := strconv.ParseInt(r.URL.Query().Get(k), 10, 64); return n }
	inicio, fim, passo := Intervalo(time.Now(), num("inicio"), num("fim"))
	resp := s.Prometheus.Coletar(ctx, s.Cliente.Namespace, inicio, fim, passo, Grupos(r.URL.Query()["grupo"]), s.Demo)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(resp)
}
