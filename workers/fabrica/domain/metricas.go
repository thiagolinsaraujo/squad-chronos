package domain

import "strings"

// Métricas da fábrica emitidas pelos workflows (emenda de 2026-12-02 ao ADR 0006).
// Nomes, rótulos e valores são contrato: o painel consulta por nome. Nenhum rótulo leva projeto,
// story, repositório, autor, comentário ou texto livre.
const (
	MetricaEtapaTransicoes      = "chronos_etapa_transicoes"       // counter {workflow, etapa}
	MetricaEtapaDuracao         = "chronos_etapa_duracao"          // timer {workflow, etapa}: tempo na etapa que terminou
	MetricaPendencias           = "chronos_pendencias"             // counter {workflow, motivo}
	MetricaEsperaHumana         = "chronos_espera_humana"          // timer {workflow, motivo}: da pausa até o fim dela, com ou sem decisão (cancelamento incluso)
	MetricaDecisoes             = "chronos_decisoes"               // counter {workflow, acao}
	MetricaEncerramentos        = "chronos_encerramentos"          // counter {workflow, etapa}: etapa final
	MetricaLeadTime             = "chronos_lead_time"              // timer {workflow, etapa}: desde o início do workflow
	MetricaStoryIteracoes       = "chronos_story_iteracoes"        // counter (soma) {resultado}
	MetricaStoryEncerradas      = "chronos_story_encerradas"       // counter {resultado}: divisor da média de iterações
	MetricaStoryPrimeiraPassada = "chronos_story_primeira_passada" // counter {resultado: verde|vermelho}
	MetricaGates                = "chronos_gates"                  // counter {componente, gate, status}
	MetricaRevisaoAchados       = "chronos_revisao_achados"        // counter {categoria}

	// Consumo das CLIs de IA, a partir do resultado de ExecutarSkill.
	MetricaIATokens    = "chronos_ia_tokens"             // counter {cli, modelo, etapa, tipo}
	MetricaIACusto     = "chronos_ia_custo_microdolares" // counter {cli, modelo, etapa}: USD × 1e6, arredondado
	MetricaIAExecucoes = "chronos_ia_execucoes"          // counter {cli, etapa, status}
	MetricaIADuracao   = "chronos_ia_duracao"            // timer {cli, etapa}: DuracaoSegundos do resultado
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
	RotuloCLI        = "cli"
	RotuloModelo     = "modelo"
	RotuloTipo       = "tipo"
)

// Valores do rótulo `tipo` de chronos_ia_tokens.
const (
	TipoTokenEntrada      = "entrada"
	TipoTokenSaida        = "saida"
	TipoTokenCacheLeitura = "cache_leitura"
	TipoTokenCacheEscrita = "cache_escrita"
)

// ModeloDesconhecido é o rótulo `modelo` quando a CLI não informa o modelo ou o nome não serve de rótulo.
const ModeloDesconhecido = "desconhecido"

// StatusExecucaoErro é o `status` de chronos_ia_execucoes quando a activity falha sem cancelamento.
// StatusExecucaoOutro agrupa status fora do contrato de ResultadoSkill.
const (
	StatusExecucaoErro  = "erro"
	StatusExecucaoOutro = "outro"
)

// ModeloDeRotulo devolve o nome do modelo se ele servir de rótulo (só [a-z0-9._-], até 64 caracteres)
// e ModeloDesconhecido caso contrário.
func ModeloDeRotulo(m string) string {
	if m == "" || len(m) > 64 {
		return ModeloDesconhecido
	}
	for i := 0; i < len(m); i++ {
		c := m[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-') {
			return ModeloDesconhecido
		}
	}
	return m
}

// ValorDeRotulo devolve o valor se ele servir de rótulo (mesma regra de ModeloDeRotulo, aceitando
// maiúsculas, que viram minúsculas) e "outro" caso contrário. Usado em componente e gate, que vêm do
// perfil do produto, um arquivo que a IA pode editar: assim nenhum texto arbitrário vira série.
func ValorDeRotulo(v string) string {
	v = strings.ToLower(v)
	if ModeloDeRotulo(v) == ModeloDesconhecido {
		return "outro"
	}
	return v
}

// StatusDeExecucao devolve o status do resultado para rótulo, sem deixar texto fora do contrato passar.
func StatusDeExecucao(s string) string {
	switch s {
	case StatusConcluido, StatusBloqueado, StatusMudancas:
		return s
	}
	return StatusExecucaoOutro
}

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
