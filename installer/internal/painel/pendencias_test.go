package painel

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const pendentesFalsos = `{"executions":[
 {"execution":{"workflowId":"story-2","runId":"r2"},"type":{"name":"StoryWorkflow"},"startTime":"2026-12-30T10:00:00Z","status":"WORKFLOW_EXECUTION_STATUS_RUNNING"},
 {"execution":{"workflowId":"story-1","runId":"r1"},"type":{"name":"StoryWorkflow"},"startTime":"2026-12-30T09:00:00Z","status":"WORKFLOW_EXECUTION_STATUS_RUNNING"},
 {"execution":{"workflowId":"story-3","runId":"r3"},"type":{"name":"StoryWorkflow"},"startTime":"2026-12-30T08:00:00Z","status":"WORKFLOW_EXECUTION_STATUS_RUNNING"}]}`

// temporalFalso responde listagens e queries; `estados` guarda o resultado da query por workflow.
func temporalFalso(t *testing.T, operando bool, estados map[string]string) *Servidor {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			switch q := r.URL.Query().Get("query"); {
			case strings.Contains(q, "aguardando-humano"):
				io.WriteString(w, pendentesFalsos)
			case strings.Contains(q, `"operacao"`) && operando:
				io.WriteString(w, `{"executions":[{"execution":{"workflowId":"operacao","runId":"o"},"status":"WORKFLOW_EXECUTION_STATUS_RUNNING"}]}`)
			default:
				io.WriteString(w, `{}`)
			}
			return
		}
		for id, e := range estados {
			if strings.HasSuffix(r.URL.Path, "/workflows/"+id+"/query/estado") {
				io.WriteString(w, `{"queryResult":[`+e+`]}`)
				return
			}
		}
		http.Error(w, `{"message":"no poller"}`, http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)
	return &Servidor{Cliente: Cliente{Base: srv.URL, Namespace: "default", HTTP: srv.Client()}}
}

func pedirPendencias(t *testing.T, s *Servidor) RespostaPendencias {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8234/api/pendencias", nil)
	s.Handler().ServeHTTP(w, r)
	var out RespostaPendencias
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return out
}

func TestPendenciasTrazemOQueFaltaParaDecidir(t *testing.T) {
	s := temporalFalso(t, true, map[string]string{
		"story-1": `{"pendencia":{"motivo":"fabrica.motivo.risco","detalhe":"mexe em pagamento","opcoes":["aprovar","devolver"],"proposta":"p"},
			"historico":[{"quando":"2026-12-30T11:00:00Z","resumo":"fabrica.evento.aguardando"},{"quando":"2026-12-30T12:00:00Z","resumo":"fabrica.evento.aguardando"}]}`,
		"story-3":  `{"etapa":"implementacao"}`, // decidida entre a listagem e a consulta
		"operacao": `{"operacao":{"ultimoBackup":"2026-12-30T10:00:00Z","falhaBackup":"sem docker","erros":3}}`,
	})
	r := pedirPendencias(t, s)
	if r.Erro != "" || len(r.Pendencias) != 2 {
		t.Fatalf("resposta %+v", r)
	}
	// story-2 não respondeu: continua na lista, sem o motivo. Começou antes de a story-1 pausar, então vem primeiro.
	if p := r.Pendencias[0]; p.Execucao.WorkflowID != "story-2" || !p.SemResposta {
		t.Errorf("sem resposta: %+v", p)
	}
	p := r.Pendencias[1]
	if p.Execucao.WorkflowID != "story-1" || p.Motivo != "fabrica.motivo.risco" || p.Detalhe == "" || p.Proposta != "p" || len(p.Opcoes) != 2 || p.Desde.Hour() != 12 {
		t.Errorf("pendência: %+v", p)
	}
	if o := r.Operacao; o == nil || !o.Ligada || o.Progresso == nil || o.Progresso.FalhaBackup != "sem docker" || o.Progresso.Erros != 3 {
		t.Errorf("operação: %+v", o)
	}
}

func TestOperacaoDesligadaESemResposta(t *testing.T) {
	if o := pedirPendencias(t, temporalFalso(t, false, nil)).Operacao; o == nil || o.Ligada {
		t.Errorf("desligada: %+v", o)
	}
	if o := pedirPendencias(t, temporalFalso(t, true, nil)).Operacao; o == nil || !o.Ligada || o.Progresso != nil {
		t.Errorf("sem resposta: %+v", o)
	}
}

// Sem a conferência do Host, um site aberto no navegador leria as propostas por DNS rebinding.
func TestPainelSoAtendeHostLocal(t *testing.T) {
	h := (&Servidor{}).Handler()
	for host, codigo := range map[string]int{
		"127.0.0.1:8234": 200, "localhost:8234": 200, "[::1]:8234": 200, "localhost": 200,
		"exemplo.com:8234": 403, "127.0.0.1.exemplo.com": 403, "": 403,
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/", nil)
		r.Host = host
		h.ServeHTTP(w, r)
		if w.Code != codigo {
			t.Errorf("host %q: %d, esperado %d", host, w.Code, codigo)
		}
	}
}
