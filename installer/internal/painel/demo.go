package painel

import (
	"context"
	"time"
)

// filaDemo não tem worker: as execuções ficam abertas só para exibir os search attributes.
const filaDemo = "chronos-demo"

type itemDemo struct{ squad, pais, projeto, componente, story, etapa string }

// Três squads fictícias em três países, cobrindo todas as etapas do fluxo.
var itensDemo = []itemDemo{
	{"pagos", "MX", "loja-online", "api", "1.1", "concluida"},
	{"pagos", "MX", "loja-online", "web", "1.2", "integracao"},
	{"pagos", "MX", "loja-online", "api", "1.3", "revisao"},
	{"pagos", "MX", "loja-online", "web", "1.4", "aguardando-humano"},
	{"pagos", "MX", "loja-online", "app", "1.5", "implementacao"},
	{"pagos", "MX", "loja-online", "api", "1.6", "verificacao"},
	{"cartoes", "BR", "conta-digital", "api", "2.1", "implementacao"},
	{"cartoes", "BR", "conta-digital", "mobile", "2.2", "aguardando-humano"},
	{"cartoes", "BR", "conta-digital", "api", "2.3", "falhou"},
	{"cartoes", "BR", "conta-digital", "", "", "solucao"},
	{"credito", "CO", "portal-credito", "", "", "planejamento"},
	{"credito", "CO", "portal-credito", "", "", "analise"},
	{"credito", "CO", "portal-credito", "infra", "3.1", "devolvida"},
	{"credito", "CO", "portal-credito", "", "", "onboarding"},
}

func idDemo(i itemDemo) string {
	if i.story == "" {
		return "demo-" + i.squad + "-" + i.projeto + "-" + i.etapa
	}
	return "demo-" + i.squad + "-story-" + i.story
}

// SemearDemo cria as execuções de demonstração (expiram sozinhas em 24 h). Devolve quantas criou ou já existiam.
func SemearDemo(ctx context.Context, c Cliente) (int, error) {
	n := 0
	for _, i := range itensDemo {
		attrs := map[string]string{"Squad": i.squad, "Pais": i.pais, "Projeto": i.projeto, "Etapa": i.etapa}
		if i.componente != "" {
			attrs["Componente"] = i.componente
		}
		if i.story != "" {
			attrs["Story"] = i.story
		}
		if err := c.Iniciar(ctx, idDemo(i), TipoDemo, filaDemo, attrs, 24*time.Hour); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// LimparDemo encerra as execuções de demonstração ainda abertas.
func LimparDemo(ctx context.Context, c Cliente) (int, error) {
	es, err := c.Listar(ctx, `WorkflowType = "`+TipoDemo+`" AND ExecutionStatus = "Running"`, 1000)
	if err != nil {
		return 0, err
	}
	for i, e := range es {
		if err := c.Encerrar(ctx, e.WorkflowID, "chronos painel --limpar-demo"); err != nil {
			return i, err
		}
	}
	return len(es), nil
}
