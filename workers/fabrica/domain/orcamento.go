package domain

import "strconv"

// Orçamento de custo por story (teto em USD). Funções puras: o StoryWorkflow as chama.
//
// Só somam as execuções que informam o custo (hoje, o Claude Code). Codex e Gemini chegam com
// CustoUSD zero e não contam para o teto.

// CustoDoConsumo soma o custo em USD informado por uma execução de CLI. Valores negativos não contam.
func CustoDoConsumo(consumo []ConsumoIA) float64 {
	total := 0.0
	for _, c := range consumo {
		if c.CustoUSD > 0 {
			total += c.CustoUSD
		}
	}
	return total
}

// OrcamentoEsgotado diz se o gasto já atingiu o teto. Teto zero ou negativo é sem teto.
func OrcamentoEsgotado(gasto, teto float64) bool {
	return teto > 0 && gasto >= teto
}

// DetalheOrcamento é o detalhe da pendência por orçamento, como dado: `12.34/10.00 USD`.
func DetalheOrcamento(gasto, teto float64) string {
	return strconv.FormatFloat(gasto, 'f', 2, 64) + "/" + strconv.FormatFloat(teto, 'f', 2, 64) + " USD"
}
