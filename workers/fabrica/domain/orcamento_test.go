package domain

import "testing"

func TestCustoDoConsumo(t *testing.T) {
	if got := CustoDoConsumo(nil); got != 0 {
		t.Errorf("sem consumo = %v", got)
	}
	consumo := []ConsumoIA{
		{Modelo: "claude-opus-4-5", CustoUSD: 1.25},
		{Modelo: "claude-haiku-4-5", CustoUSD: 0.25},
		{Modelo: "gpt-5"}, // Codex e Gemini não informam custo: não somam
		{Modelo: "x", CustoUSD: -3},
	}
	if got := CustoDoConsumo(consumo); got != 1.5 {
		t.Errorf("custo = %v, esperado 1.5", got)
	}
}

func TestOrcamentoEsgotado(t *testing.T) {
	casos := []struct {
		gasto, teto float64
		esgotado    bool
	}{
		{100, 0, false}, // sem teto
		{100, -1, false},
		{3, 10, false},
		{10, 10, true},
		{10.5, 10, true},
	}
	for _, c := range casos {
		if got := OrcamentoEsgotado(c.gasto, c.teto); got != c.esgotado {
			t.Errorf("OrcamentoEsgotado(%v, %v) = %v", c.gasto, c.teto, got)
		}
	}
}

func TestDetalheOrcamento(t *testing.T) {
	if got := DetalheOrcamento(12.344, 10); got != "12.34/10.00 USD" {
		t.Errorf("detalhe = %q", got)
	}
	if got := DetalheOrcamento(0, 2.5); got != "0.00/2.50 USD" {
		t.Errorf("detalhe = %q", got)
	}
}
