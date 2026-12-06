package domain

import (
	"strings"
	"testing"
)

func TestLimparSaida(t *testing.T) {
	casos := []struct{ nome, entrada, esperado string }{
		{"ANSI", "\x1b[31mFAIL\x1b[0m TestX\n\x1b]0;título\x07ok", "FAIL TestX\nok"},
		{"progresso com \\r", "baixando 10%\rbaixando 50%\rbaixando 100%\nfim", "baixando 100%\nfim"},
		{"\\r no fim da linha", "compilando 3/3\r\nfeito", "compilando 3/3\nfeito"},
		{"\\r sozinho no fim", "passo 1\rpasso 2\r\npronto", "passo 2\npronto"},
		{"repetidas", "a\nwarn x\nwarn x\nwarn x\nb", "a\nwarn x (repeated 3 times)\nb"},
		{"vazias não colapsam", "a\n\n\nb", "a\n\n\nb"},
		{"sem mudança", "linha 1\nlinha 2", "linha 1\nlinha 2"},
		{"charset e escapes de um caractere", "\x1b(Bok\x1b7 salvo\x1b8\x1b=fim", "ok salvofim"},
		{"acentos intactos", "ação concluída — ✓", "ação concluída — ✓"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			if got := LimparSaida(c.entrada); got != c.esperado {
				t.Errorf("LimparSaida(%q) = %q, esperado %q", c.entrada, got, c.esperado)
			}
		})
	}
}

func gatesVermelhosGrandes(n int) SaidaVerificacoes {
	v := SaidaVerificacoes{Componentes: []string{"api"}}
	nomes := []string{"formatar", "lint", "tipos", "build", "testar", "seguranca"}
	for i := 0; i < n; i++ {
		saida := "erro-de-" + nomes[i] + "\n" + strings.Repeat("x", 4000)
		v.Gates = append(v.Gates, ResultadoGate{Componente: "api", Gate: nomes[i], Comando: "make " + nomes[i], Obrigatorio: true, Status: GateFalhou, Saida: saida})
	}
	return v
}

// Vários gates vermelhos com saída cheia: o cabeçalho e todos os gates chegam à correção, dentro do orçamento.
func TestContextoGatesDivideOOrcamentoEntreOsGates(t *testing.T) {
	v := gatesVermelhosGrandes(5)
	v.Gates = append(v.Gates,
		ResultadoGate{Componente: "api", Gate: "e2e", Obrigatorio: false, Status: GateFalhou, Saida: "opcional"},
		ResultadoGate{Componente: "api", Gate: "testar_integracao", Obrigatorio: true, Status: GateOK})
	got := ContextoGates(v)
	if !strings.HasPrefix(got, cabecalhoGates) {
		t.Errorf("o cabeçalho deveria abrir o contexto: %.120q", got)
	}
	for _, g := range v.Gates[:5] {
		if !strings.Contains(got, "gate `"+g.Gate+"`") {
			t.Errorf("o gate %s deveria aparecer no contexto", g.Gate)
		}
	}
	if strings.Contains(got, "opcional") || strings.Contains(got, "testar_integracao") {
		t.Error("só gates obrigatórios e vermelhos entram no contexto")
	}
	if len(got) > limiteContexto+5*len("…") {
		t.Errorf("contexto com %d bytes, acima do orçamento de %d", len(got), limiteContexto)
	}
	// O resumo antigo, com um corte só, perdia o cabeçalho e o primeiro gate com a mesma entrada.
	if legado := ContextoGatesLegado(v); strings.Contains(legado, "gate `formatar`") || strings.HasPrefix(legado, cabecalhoGates) {
		t.Error("o resumo legado deveria continuar igual ao anterior (corte único no texto inteiro)")
	}
}

func TestContextoGatesGateUnicoGuardaACaudaInteira(t *testing.T) {
	v := gatesVermelhosGrandes(1)
	if got := ContextoGates(v); !strings.Contains(got, v.Gates[0].Saida) {
		t.Error("um gate só cabe inteiro no orçamento")
	}
	if got := ContextoGates(SaidaVerificacoes{Aprovado: true}); got != cabecalhoGates {
		t.Errorf("sem gate vermelho fica só o cabeçalho: %q", got)
	}
}

// Comandos enormes não estouram o orçamento: os gates que não cabem são contados, não cortam o cabeçalho.
func TestContextoGatesComandosEnormes(t *testing.T) {
	v := SaidaVerificacoes{}
	for i := 0; i < 60; i++ {
		v.Gates = append(v.Gates, ResultadoGate{Componente: strings.Repeat("c", 250), Gate: "lint", Comando: strings.Repeat("y", 1000), Obrigatorio: true, Status: GateFalhou, Saida: "erro"})
	}
	got := ContextoGates(v)
	if !strings.HasPrefix(got, cabecalhoGates) || !strings.Contains(got, "Also failed (output omitted): ") || !strings.HasSuffix(strings.TrimSpace(got), "/lint") {
		t.Errorf("deveria manter o cabeçalho e nomear os gates omitidos: %.200q", got)
	}
	if len(got) > limiteContexto+2100 {
		t.Errorf("contexto com %d bytes, acima do orçamento", len(got))
	}
}

// O que um gate curto não usa vai para os gates com saída longa.
func TestContextoGatesRedistribuiASobra(t *testing.T) {
	v := SaidaVerificacoes{Gates: []ResultadoGate{
		{Componente: "api", Gate: "formatar", Obrigatorio: true, Status: GateFalhou, Saida: "main.go"},
		{Componente: "api", Gate: "lint", Obrigatorio: true, Status: GateFalhou, Saida: "x.go:1: unused"},
		{Componente: "api", Gate: "testar", Obrigatorio: true, Status: GateFalhou, Saida: strings.Repeat("t", 20000) + "FAIL TestX"},
	}}
	got := ContextoGates(v)
	for _, esperado := range []string{"main.go", "x.go:1: unused", "FAIL TestX"} {
		if !strings.Contains(got, esperado) {
			t.Errorf("deveria conter %q", esperado)
		}
	}
	if n := strings.Count(got, "t"); n < 11000 {
		t.Errorf("a saída longa deveria ficar com quase todo o orçamento, ficou com %d bytes", n)
	}
	if len(got) > limiteContexto+3*len("…") {
		t.Errorf("contexto com %d bytes, acima do orçamento", len(got))
	}
}
