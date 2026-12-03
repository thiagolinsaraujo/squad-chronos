package domain

// Métricas da fábrica emitidas pelos workflows (emenda de 2026-12-02 ao ADR 0006).
// Nomes, rótulos e valores são contrato: o painel consulta por nome. Nenhum rótulo leva projeto,
// story, repositório, autor, comentário ou texto livre.
const (
	MetricaEtapaTransicoes      = "chronos_etapa_transicoes"       // counter {workflow, etapa}
	MetricaEtapaDuracao         = "chronos_etapa_duracao"          // timer {workflow, etapa}: tempo na etapa que terminou
	MetricaPendencias           = "chronos_pendencias"             // counter {workflow, motivo}
	MetricaEsperaHumana         = "chronos_espera_humana"          // timer {workflow, motivo}: da pausa até a decisão válida
	MetricaDecisoes             = "chronos_decisoes"               // counter {workflow, acao}
	MetricaEncerramentos        = "chronos_encerramentos"          // counter {workflow, etapa}: etapa final
	MetricaLeadTime             = "chronos_lead_time"              // timer {workflow, etapa}: desde o início do workflow
	MetricaStoryIteracoes       = "chronos_story_iteracoes"        // counter (soma) {resultado}
	MetricaStoryPrimeiraPassada = "chronos_story_primeira_passada" // counter {resultado: verde|vermelho}
	MetricaGates                = "chronos_gates"                  // counter {componente, gate, status}
	MetricaRevisaoAchados       = "chronos_revisao_achados"        // counter {categoria}
)

// Rótulos das métricas da fábrica.
const (
	RotuloWorkflow   = "workflow"
	RotuloEtapa      = "etapa"
	RotuloMotivo     = "motivo"
	RotuloAcao       = "acao"
	RotuloResultado  = "resultado"
	RotuloComponente = "componente"
	RotuloGate       = "gate"
	RotuloStatus     = "status"
	RotuloCategoria  = "categoria"
)

// Valores do rótulo `resultado` da primeira passada.
const (
	ResultadoVerde    = "verde"
	ResultadoVermelho = "vermelho"
)

// CategoriaOutra agrupa categorias de achado fora do contrato da revisão.
const CategoriaOutra = "outra"

// CategoriaDeAchado devolve a categoria do achado para rótulo de métrica. A categoria vem da saída da IA:
// o que não for do contrato vira CategoriaOutra, para nenhum texto livre chegar ao rótulo.
func CategoriaDeAchado(c string) string {
	switch c {
	case "decision-needed", "patch", "defer":
		return c
	}
	return CategoriaOutra
}
