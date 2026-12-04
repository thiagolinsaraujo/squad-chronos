package adapters

import (
	"encoding/json"
	"sort"
	"strings"

	"squad-chronos/workers/fabrica/domain"
)

// LerConsumo extrai tokens, custo e turnos da saída JSON de uma CLI de IA.
//
// A saída disponível é só a cauda do stdout+stderr, então o começo pode vir cortado: o parser procura a
// chave do consumo e decodifica a partir dela. Saída ilegível devolve consumo vazio, nunca erro.
// Os nomes de modelo já saem prontos para rótulo (domain.ModeloDeRotulo).
func LerConsumo(cli, saida string) ([]domain.ConsumoIA, int) {
	switch cli {
	case "claude":
		return consumoClaude(saida)
	case "codex":
		return consumoCodex(saida), 0
	case "gemini":
		return consumoGemini(saida), 0
	}
	return nil, 0
}

// Claude Code (-p --output-format json): um objeto com modelUsage (um item por modelo, inclusive os de
// subagentes), usage, total_cost_usd e num_turns, sem ordem fixa.
func consumoClaude(saida string) ([]domain.ConsumoIA, int) {
	var turnos int
	decodificarChave(saida, "num_turns", &turnos)

	var porModelo map[string]struct {
		InputTokens              int64   `json:"inputTokens"`
		OutputTokens             int64   `json:"outputTokens"`
		CacheReadInputTokens     int64   `json:"cacheReadInputTokens"`
		CacheCreationInputTokens int64   `json:"cacheCreationInputTokens"`
		CostUSD                  float64 `json:"costUSD"`
		CanonicalModel           string  `json:"canonicalModel"`
	}
	if decodificarChave(saida, "modelUsage", &porModelo) && len(porModelo) > 0 {
		nomes := make([]string, 0, len(porModelo))
		for n := range porModelo {
			nomes = append(nomes, n)
		}
		sort.Strings(nomes)
		var c []domain.ConsumoIA
		for _, n := range nomes {
			u := porModelo[n]
			c = acrescentar(c, domain.ConsumoIA{
				// canonicalModel tira sufixos como "[1m]", que o rótulo não aceita.
				Modelo: domain.ModeloDeRotulo(primeiroNome(u.CanonicalModel, n)), TokensEntrada: u.InputTokens, TokensSaida: u.OutputTokens,
				TokensCacheLeitura: u.CacheReadInputTokens, TokensCacheEscrita: u.CacheCreationInputTokens,
				CustoUSD: u.CostUSD,
			})
		}
		return c, turnos
	}

	var uso struct {
		InputTokens              int64 `json:"input_tokens"`
		OutputTokens             int64 `json:"output_tokens"`
		CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
		CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	}
	var custo float64
	temUso := decodificarChave(saida, "usage", &uso)
	temCusto := decodificarChave(saida, "total_cost_usd", &custo)
	if !temUso && !temCusto {
		return nil, turnos
	}
	return acrescentar(nil, domain.ConsumoIA{
		Modelo: domain.ModeloDesconhecido, TokensEntrada: uso.InputTokens, TokensSaida: uso.OutputTokens,
		TokensCacheLeitura: uso.CacheReadInputTokens, TokensCacheEscrita: uso.CacheCreationInputTokens,
		CustoUSD: custo,
	}), turnos
}

// Codex (exec --json): JSONL; o consumo vem em cada evento turn.completed e é somado. Sem modelo nem custo.
func consumoCodex(saida string) []domain.ConsumoIA {
	total := domain.ConsumoIA{Modelo: domain.ModeloDesconhecido}
	for _, l := range strings.Split(saida, "\n") {
		l = strings.TrimSpace(l)
		if !strings.Contains(l, `"turn.completed"`) {
			continue
		}
		var ev struct {
			Type  string `json:"type"`
			Usage struct {
				InputTokens           int64 `json:"input_tokens"`
				CachedInputTokens     int64 `json:"cached_input_tokens"`
				CacheWriteInputTokens int64 `json:"cache_write_input_tokens"`
				OutputTokens          int64 `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(l), &ev) != nil || ev.Type != "turn.completed" {
			continue // a primeira linha da cauda pode vir cortada
		}
		// No Codex, input_tokens inclui os lidos do cache: entrada fica só com o que não veio do cache.
		total.TokensEntrada += max(0, ev.Usage.InputTokens-ev.Usage.CachedInputTokens)
		total.TokensSaida += ev.Usage.OutputTokens
		total.TokensCacheLeitura += ev.Usage.CachedInputTokens
		total.TokensCacheEscrita += ev.Usage.CacheWriteInputTokens
	}
	return acrescentar(nil, total)
}

// Gemini (--output-format json): stats.models.<modelo>.tokens. Sem custo.
func consumoGemini(saida string) []domain.ConsumoIA {
	var stats struct {
		Models map[string]struct {
			Tokens struct {
				Prompt     int64 `json:"prompt"`
				Candidates int64 `json:"candidates"`
				Cached     int64 `json:"cached"`
				Thoughts   int64 `json:"thoughts"`
			} `json:"tokens"`
		} `json:"models"`
	}
	if !decodificarChave(saida, "stats", &stats) {
		return nil
	}
	nomes := make([]string, 0, len(stats.Models))
	for n := range stats.Models {
		nomes = append(nomes, n)
	}
	sort.Strings(nomes)
	var c []domain.ConsumoIA
	for _, n := range nomes {
		t := stats.Models[n].Tokens
		c = acrescentar(c, domain.ConsumoIA{
			// prompt inclui o cache; thoughts é cobrado como saída.
			Modelo: domain.ModeloDeRotulo(n), TokensEntrada: max(0, t.Prompt-t.Cached), TokensSaida: t.Candidates + t.Thoughts, TokensCacheLeitura: t.Cached,
		})
	}
	return c
}

// acrescentar junta o item à lista se ele tiver algum consumo.
func acrescentar(c []domain.ConsumoIA, item domain.ConsumoIA) []domain.ConsumoIA {
	if item.TokensEntrada == 0 && item.TokensSaida == 0 && item.TokensCacheLeitura == 0 &&
		item.TokensCacheEscrita == 0 && item.CustoUSD == 0 {
		return c
	}
	return append(c, item)
}

// decodificarChave procura `"chave":` na saída, da última ocorrência para a primeira, e decodifica o
// valor que vem depois dela em v. Devolve false se nenhuma ocorrência decodifica.
func decodificarChave(saida, chave string, v any) bool {
	alvo := `"` + chave + `"`
	fim := len(saida)
	for fim > 0 {
		i := strings.LastIndex(saida[:fim], alvo)
		if i < 0 {
			return false
		}
		fim = i
		resto := strings.TrimLeft(saida[i+len(alvo):], " \t\r\n")
		if !strings.HasPrefix(resto, ":") {
			continue
		}
		if json.NewDecoder(strings.NewReader(resto[1:])).Decode(v) == nil {
			return true
		}
	}
	return false
}

// primeiroNome devolve o primeiro valor não vazio.
func primeiroNome(nomes ...string) string {
	for _, n := range nomes {
		if n != "" {
			return n
		}
	}
	return ""
}
