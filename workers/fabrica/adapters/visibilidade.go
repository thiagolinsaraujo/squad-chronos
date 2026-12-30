package adapters

import (
	"context"
	"slices"

	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/converter"

	"squad-chronos/workers/fabrica/domain"
)

// Visibilidade lê execuções da fábrica pelo cliente do Temporal.
type Visibilidade struct{ Cliente client.Client }

// tipoDemo são as execuções de exemplo de `chronos painel --demo`: ninguém precisa decidir nada nelas.
const tipoDemo = "ChronosDemoWorkflow"

// Pendencias lista as execuções em `aguardando-humano`, com o motivo lido da query `estado`.
// Uma execução que não responde (sem worker, por exemplo) entra sem motivo: o aviso vale mesmo assim.
func (v Visibilidade) Pendencias(ctx context.Context) ([]domain.PendenciaAberta, error) {
	var out []domain.PendenciaAberta
	var pagina []byte
	for {
		r, err := v.Cliente.ListWorkflow(ctx, &workflowservice.ListWorkflowExecutionsRequest{
			Query:         domain.AtributoEtapa + ` = "` + domain.EtapaAguardandoHumano + `" AND ExecutionStatus = "Running" AND WorkflowType != "` + tipoDemo + `"`,
			NextPageToken: pagina,
		})
		if err != nil {
			return nil, err
		}
		for _, e := range r.GetExecutions() {
			campo := func(nome string) string {
				var s string
				if p := e.GetSearchAttributes().GetIndexedFields()[nome]; p != nil {
					_ = converter.GetDefaultDataConverter().FromPayload(p, &s)
				}
				return s
			}
			p := domain.PendenciaAberta{
				WorkflowID: e.GetExecution().GetWorkflowId(), RunID: e.GetExecution().GetRunId(),
				Projeto: campo(domain.AtributoProjeto), Story: campo(domain.AtributoStory),
			}
			var estado domain.Estado
			q, err := v.Cliente.QueryWorkflow(ctx, p.WorkflowID, p.RunID, domain.ConsultaEstado)
			if err == nil && q.Get(&estado) == nil {
				if estado.Pendencia == nil {
					continue // decidida entre a listagem e a consulta
				}
				p.Motivo, p.Opcoes = estado.Pendencia.Motivo, estado.Pendencia.Opcoes
				for _, h := range slices.Backward(estado.Historico) {
					if h.Resumo == domain.EventoAguardando {
						p.Desde = h.Quando
						break
					}
				}
			}
			out = append(out, p)
		}
		if pagina = r.GetNextPageToken(); len(pagina) == 0 {
			return out, nil
		}
	}
}
