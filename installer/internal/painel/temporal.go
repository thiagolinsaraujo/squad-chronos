// Package painel serve o quadro de etapas das stories, lendo a visibilidade do Temporal pela API HTTP (ADR 0005).
// Não depende de SDK: só do contrato de search attributes (Squad, Pais, Projeto, Componente, Story, Etapa).
package painel

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TipoDemo é o workflow type das execuções de demonstração (sem worker; só carregam search attributes).
const TipoDemo = "ChronosDemoWorkflow"

// Execucao é uma execução já normalizada para o painel.
type Execucao struct {
	WorkflowID string     `json:"workflowId"`
	RunID      string     `json:"runId"`
	Tipo       string     `json:"tipo"`
	Status     string     `json:"status"`
	Inicio     time.Time  `json:"inicio"`
	Fim        *time.Time `json:"fim,omitempty"`
	Etapa      string     `json:"etapa"`
	Squad      string     `json:"squad"`
	Pais       string     `json:"pais"`
	Projeto    string     `json:"projeto"`
	Componente string     `json:"componente"`
	Story      string     `json:"story"`
	Demo       bool       `json:"demo"`
}

// Cliente fala com a API HTTP do frontend do Temporal.
type Cliente struct {
	Base      string // ex.: http://127.0.0.1:7243
	Namespace string
	HTTP      *http.Client
}

// NovoCliente cria um cliente com timeout curto, adequado a um painel local.
func NovoCliente(porta int, namespace string) Cliente {
	return Cliente{Base: fmt.Sprintf("http://127.0.0.1:%d", porta), Namespace: namespace, HTTP: &http.Client{Timeout: 5 * time.Second}}
}

func (c Cliente) url(caminho string) string {
	return c.Base + "/api/v1/namespaces/" + url.PathEscape(c.Namespace) + caminho
}

// erroAPI é o corpo de erro da API HTTP do Temporal.
type erroAPI struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (c Cliente) fazer(ctx context.Context, metodo, destino string, corpo any) ([]byte, int, error) {
	var leitor io.Reader
	if corpo != nil {
		b, err := json.Marshal(corpo)
		if err != nil {
			return nil, 0, err
		}
		leitor = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, destino, leitor)
	if err != nil {
		return nil, 0, err
	}
	if corpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode >= 400 {
		var e erroAPI
		if json.Unmarshal(b, &e) == nil && e.Message != "" {
			return b, resp.StatusCode, fmt.Errorf("temporal: %s", e.Message)
		}
		return b, resp.StatusCode, fmt.Errorf("temporal: HTTP %d", resp.StatusCode)
	}
	return b, resp.StatusCode, nil
}

// Saudavel verifica se a API responde e o namespace existe.
func (c Cliente) Saudavel(ctx context.Context) error {
	_, _, err := c.fazer(ctx, http.MethodGet, c.url(""), nil)
	return err
}

type respostaLista struct {
	Executions []struct {
		Execution struct {
			WorkflowID string `json:"workflowId"`
			RunID      string `json:"runId"`
		} `json:"execution"`
		Type struct {
			Name string `json:"name"`
		} `json:"type"`
		StartTime        time.Time  `json:"startTime"`
		CloseTime        *time.Time `json:"closeTime"`
		Status           string     `json:"status"`
		SearchAttributes struct {
			IndexedFields map[string]json.RawMessage `json:"indexedFields"`
		} `json:"searchAttributes"`
	} `json:"executions"`
	NextPageToken string `json:"nextPageToken"`
}

// Listar devolve as execuções que casam a consulta de visibilidade, seguindo a paginação até `limite`.
func (c Cliente) Listar(ctx context.Context, consulta string, limite int) ([]Execucao, error) {
	var todas []Execucao
	token := ""
	for len(todas) < limite {
		q := url.Values{"query": {consulta}, "pageSize": {"500"}}
		if token != "" {
			q.Set("nextPageToken", token)
		}
		b, _, err := c.fazer(ctx, http.MethodGet, c.url("/workflows?"+q.Encode()), nil)
		if err != nil {
			return nil, err
		}
		pagina, prox, err := DecodificarLista(b)
		if err != nil {
			return nil, err
		}
		todas = append(todas, pagina...)
		if prox == "" {
			break
		}
		token = prox
	}
	if len(todas) > limite {
		todas = todas[:limite]
	}
	return todas, nil
}

// DecodificarLista converte a resposta de ListWorkflowExecutions.
func DecodificarLista(b []byte) ([]Execucao, string, error) {
	var r respostaLista
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, "", err
	}
	out := make([]Execucao, 0, len(r.Executions))
	for _, e := range r.Executions {
		sa := e.SearchAttributes.IndexedFields
		out = append(out, Execucao{
			WorkflowID: e.Execution.WorkflowID,
			RunID:      e.Execution.RunID,
			Tipo:       e.Type.Name,
			Status:     strings.ToLower(strings.TrimPrefix(e.Status, "WORKFLOW_EXECUTION_STATUS_")),
			Inicio:     e.StartTime,
			Fim:        e.CloseTime,
			Etapa:      valorPayload(sa["Etapa"]),
			Squad:      valorPayload(sa["Squad"]),
			Pais:       valorPayload(sa["Pais"]),
			Projeto:    valorPayload(sa["Projeto"]),
			Componente: valorPayload(sa["Componente"]),
			Story:      valorPayload(sa["Story"]),
			Demo:       e.Type.Name == TipoDemo,
		})
	}
	return out, r.NextPageToken, nil
}

// valorPayload aceita o payload completo ({metadata, data em base64}) ou o valor já em JSON.
func valorPayload(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var p struct {
		Data string `json:"data"`
	}
	if raw[0] == '{' && json.Unmarshal(raw, &p) == nil && p.Data != "" {
		if dados, err := base64.StdEncoding.DecodeString(p.Data); err == nil {
			raw = dados
		}
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []any:
		var partes []string
		for _, i := range x {
			partes = append(partes, fmt.Sprint(i))
		}
		return strings.Join(partes, ", ")
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

// Iniciar começa uma execução com search attributes; uma execução já em andamento com o mesmo id não é erro.
func (c Cliente) Iniciar(ctx context.Context, id, tipo, fila string, atributos map[string]string, timeout time.Duration) error {
	corpo := map[string]any{
		"workflowType":             map[string]string{"name": tipo},
		"taskQueue":                map[string]string{"name": fila},
		"searchAttributes":         map[string]any{"indexedFields": atributos},
		"workflowExecutionTimeout": fmt.Sprintf("%ds", int(timeout.Seconds())),
	}
	_, status, err := c.fazer(ctx, http.MethodPost, c.url("/workflows/"+url.PathEscape(id)), corpo)
	if status == http.StatusConflict {
		return nil
	}
	return err
}

// Encerrar termina uma execução em andamento.
func (c Cliente) Encerrar(ctx context.Context, id, motivo string) error {
	_, _, err := c.fazer(ctx, http.MethodPost, c.url("/workflows/"+url.PathEscape(id)+"/terminate"), map[string]string{"reason": motivo})
	return err
}
