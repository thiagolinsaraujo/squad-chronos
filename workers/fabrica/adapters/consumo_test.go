package adapters

import (
	"testing"

	"github.com/stretchr/testify/require"

	"squad-chronos/workers/fabrica/domain"
)

const saidaClaude = `{"type":"result","subtype":"success","is_error":false,"duration_ms":5300,"num_turns":4,` +
	`"result":"Pronto. O arquivo \"modelUsage\" não é chave aqui.","session_id":"abc","total_cost_usd":0.25,` +
	`"usage":{"input_tokens":9,"cache_creation_input_tokens":100,"cache_read_input_tokens":200,"output_tokens":30,"server_tool_use":{"web_search_requests":0}},` +
	`"modelUsage":{"claude-opus-5-5":{"inputTokens":1200,"outputTokens":340,"cacheReadInputTokens":5000,"cacheCreationInputTokens":800,"webSearchRequests":0,"costUSD":0.2,"contextWindow":200000},` +
	`"claude-haiku-4-5":{"inputTokens":10,"outputTokens":5,"cacheReadInputTokens":0,"cacheCreationInputTokens":0,"costUSD":0.05}},"permission_denials":[]}`

func TestLerConsumoClaudeDoisModelos(t *testing.T) {
	c, turnos := LerConsumo("claude", "aviso no stderr\n"+saidaClaude+"\n")
	require.Equal(t, 4, turnos)
	require.Equal(t, []domain.ConsumoIA{
		{Modelo: "claude-haiku-4-5", TokensEntrada: 10, TokensSaida: 5, CustoUSD: 0.05},
		{Modelo: "claude-opus-5-5", TokensEntrada: 1200, TokensSaida: 340, TokensCacheLeitura: 5000, TokensCacheEscrita: 800, CustoUSD: 0.2},
	}, c)
}

func TestLerConsumoClaudeTruncadoNoInicio(t *testing.T) {
	i := len(`{"type":"result","subtype":"success","is_error":false,"duration_ms":5300,"num_turns":4,"result":"Pron`)
	c, _ := LerConsumo("claude", saidaClaude[i:])
	require.Len(t, c, 2)
	require.Equal(t, int64(1200), c[1].TokensEntrada)
}

func TestLerConsumoClaudeSemModelUsage(t *testing.T) {
	s := `{"type":"result","total_cost_usd":0.75,"num_turns":2,"usage":{"input_tokens":9,"cache_creation_input_tokens":100,"cache_read_input_tokens":200,"output_tokens":30}}`
	c, turnos := LerConsumo("claude", s)
	require.Equal(t, 2, turnos)
	require.Equal(t, []domain.ConsumoIA{{Modelo: domain.ModeloDesconhecido, TokensEntrada: 9, TokensSaida: 30,
		TokensCacheLeitura: 200, TokensCacheEscrita: 100, CustoUSD: 0.75}}, c)
}

func TestLerConsumoCodex(t *testing.T) {
	s := `ype":"item.completed","item":{"type":"agent_message","text":"cortado"}}
{"type":"thread.started","thread_id":"t1"}
{"type":"turn.completed","usage":{"input_tokens":1000,"cached_input_tokens":400,"cache_write_input_tokens":0,"output_tokens":50,"reasoning_output_tokens":20}}
{"type":"item.completed","item":{"type":"agent_message","text":"mais"}}
{"type":"turn.completed","usage":{"input_tokens":500,"cached_input_tokens":100,"cache_write_input_tokens":30,"output_tokens":25,"reasoning_output_tokens":0}}
`
	c, turnos := LerConsumo("codex", s)
	require.Equal(t, 0, turnos)
	require.Equal(t, []domain.ConsumoIA{{Modelo: domain.ModeloDesconhecido, TokensEntrada: 1000, TokensSaida: 75,
		TokensCacheLeitura: 500, TokensCacheEscrita: 30}}, c)
}

func TestLerConsumoGemini(t *testing.T) {
	s := `{"response":"ok","stats":{"models":{"gemini-2.5-pro":{"api":{"totalRequests":1},"tokens":{"prompt":800,"candidates":60,"total":900,"cached":300,"thoughts":40}}}}}`
	c, _ := LerConsumo("gemini", s)
	require.Equal(t, []domain.ConsumoIA{{Modelo: "gemini-2.5-pro", TokensEntrada: 500, TokensSaida: 100, TokensCacheLeitura: 300}}, c)
}

func TestLerConsumoIlegivel(t *testing.T) {
	for _, cli := range []string{"claude", "codex", "gemini", "cobol"} {
		for _, s := range []string{"", "texto qualquer", `{"type":"result","usage":{"input_tokens":9,"out`, `{"modelUsage": "x"}`,
			`{"type":"turn.completed","usage":{"input_tok`} {
			c, _ := LerConsumo(cli, s)
			require.Empty(t, c, "%s: %q", cli, s)
		}
	}
}

// modelUsage cortado no fim cai no usage, que veio inteiro antes dele.
func TestLerConsumoClaudeCortadoNoFim(t *testing.T) {
	c, _ := LerConsumo("claude", saidaClaude[:len(saidaClaude)-200])
	require.Equal(t, []domain.ConsumoIA{{Modelo: domain.ModeloDesconhecido, TokensEntrada: 9, TokensSaida: 30,
		TokensCacheLeitura: 200, TokensCacheEscrita: 100, CustoUSD: 0.25}}, c)
}

func TestLerConsumoModeloEstranho(t *testing.T) {
	s := `{"modelUsage":{"modelo com espaço/../x":{"inputTokens":3},"MAIUSCULO":{"outputTokens":1}}}`
	c, _ := LerConsumo("claude", s)
	require.Len(t, c, 2)
	for _, i := range c {
		require.Equal(t, domain.ModeloDesconhecido, i.Modelo)
	}
}
