package painel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"
)

// Contrato da fábrica (ADR 0006, ADR 0011), repetido aqui para o instalador não depender do SDK do Temporal.
const (
	FilaOrquestracao     = "chronos-orquestracao"
	WorkflowStory        = "StoryWorkflow"
	WorkflowSprint       = "SprintWorkflow"
	WorkflowOnboarding   = "OnboardingProjetoWorkflow"
	WorkflowPlanejamento = "PlanejamentoWorkflow"
	WorkflowAnaliseIssue = "AnaliseIssueWorkflow"
	WorkflowOperacao     = "OperacaoWorkflow"
	IDOperacao           = "operacao"
	SinalDecidir         = "decidir"
	SinalRoteamento      = "alterarRoteamento"
	ConsultaEstado       = "estado"
)

// ErrJaExiste indica que já há uma execução em andamento com o mesmo id.
var ErrJaExiste = errors.New("workflow already running")

// payloads embrulha um valor no formato explícito da API (json/plain), que não depende da forma abreviada.
func payloads(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return map[string]any{"payloads": []map[string]any{{
		"metadata": map[string]string{"encoding": base64.StdEncoding.EncodeToString([]byte("json/plain"))},
		"data":     base64.StdEncoding.EncodeToString(b),
	}}}, nil
}

// IniciarWorkflow começa um workflow da fábrica com entrada e search attributes.
func (c Cliente) IniciarWorkflow(ctx context.Context, id, tipo string, entrada any, atributos map[string]string) (string, error) {
	in, err := payloads(entrada)
	if err != nil {
		return "", err
	}
	corpo := map[string]any{
		"workflowType":     map[string]string{"name": tipo},
		"taskQueue":        map[string]string{"name": FilaOrquestracao},
		"input":            in,
		"searchAttributes": map[string]any{"indexedFields": atributos},
		"requestId":        id + "-" + time.Now().UTC().Format("20060102T150405"),
	}
	b, status, err := c.fazer(ctx, http.MethodPost, c.url("/workflows/"+url.PathEscape(id)), corpo)
	if status == http.StatusConflict {
		return "", ErrJaExiste
	}
	if err != nil {
		return "", err
	}
	var r struct {
		RunID string `json:"runId"`
	}
	_ = json.Unmarshal(b, &r)
	return r.RunID, nil
}

// Sinalizar envia um signal a uma execução em andamento.
func (c Cliente) Sinalizar(ctx context.Context, id, sinal string, valor any) error {
	in, err := payloads(valor)
	if err != nil {
		return err
	}
	_, _, err = c.fazer(ctx, http.MethodPost, c.url("/workflows/"+url.PathEscape(id)+"/signal/"+url.PathEscape(sinal)), map[string]any{"input": in})
	return err
}

// Cancelar pede o cancelamento de uma execução em andamento.
func (c Cliente) Cancelar(ctx context.Context, id string) error {
	_, _, err := c.fazer(ctx, http.MethodPost, c.url("/workflows/"+url.PathEscape(id)+"/cancel"), map[string]any{})
	return err
}

// Consultar executa uma query e decodifica o primeiro valor da resposta em `saida`.
func (c Cliente) Consultar(ctx context.Context, id, consulta string, saida any) error {
	b, _, err := c.fazer(ctx, http.MethodPost, c.url("/workflows/"+url.PathEscape(id)+"/query/"+url.PathEscape(consulta)), map[string]any{})
	if err != nil {
		return err
	}
	return DecodificarConsulta(b, saida)
}

// DecodificarConsulta aceita o resultado como payload explícito ou na forma abreviada (valor JSON direto).
func DecodificarConsulta(b []byte, saida any) error {
	var r struct {
		QueryResult json.RawMessage `json:"queryResult"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	bruto := r.QueryResult
	var comPayloads struct {
		Payloads []json.RawMessage `json:"payloads"`
	}
	if json.Unmarshal(bruto, &comPayloads) == nil && len(comPayloads.Payloads) > 0 {
		bruto = comPayloads.Payloads[0]
	} else {
		var lista []json.RawMessage
		if json.Unmarshal(bruto, &lista) == nil && len(lista) > 0 {
			bruto = lista[0]
		}
	}
	var p struct {
		Data string `json:"data"`
	}
	if json.Unmarshal(bruto, &p) == nil && p.Data != "" {
		if dados, err := base64.StdEncoding.DecodeString(p.Data); err == nil {
			bruto = dados
		}
	}
	if len(bruto) == 0 {
		return errors.New("empty query result")
	}
	return json.Unmarshal(bruto, saida)
}
