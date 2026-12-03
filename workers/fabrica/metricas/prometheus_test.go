package metricas

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
)

var _ client.MetricsHandler = (&Registro{}).Handler()
var _ http.Handler = (*Registro)(nil)

func TestFormatoEOrdenacao(t *testing.T) {
	r := Novo()
	h := r.Handler().WithTags(map[string]string{"namespace": "chronos-dev", "client_name": "temporal_go"})
	h.WithTags(map[string]string{"task_queue": "ia-claude", "poller_type": "activity_task"}).Gauge("temporal_num_pollers").Update(2)
	h.Counter("temporal_worker_start").Inc(1)
	h.Counter("temporal_worker_start").Inc(2)
	h.Counter("temporal_worker_start").Inc(-5) // ignorado

	esperado := `# TYPE temporal_num_pollers gauge
temporal_num_pollers{client_name="temporal_go",namespace="chronos-dev",poller_type="activity_task",task_queue="ia-claude"} 2
# TYPE temporal_worker_start counter
temporal_worker_start{client_name="temporal_go",namespace="chronos-dev"} 3
`
	if got := r.Texto(); got != esperado {
		t.Fatalf("saída:\n%s\nesperado:\n%s", got, esperado)
	}
}

func TestSaidaDeterministica(t *testing.T) {
	r := Novo()
	for _, a := range []string{"Zeta", "Alfa", "Meio"} {
		r.Handler().WithTags(map[string]string{"activity_type": a, "b": "1", "a": "2"}).Counter("c_" + strings.ToLower(a)).Inc(1)
		r.Handler().WithTags(map[string]string{"activity_type": a}).Counter("todas").Inc(1)
	}
	primeira := r.Texto()
	for i := 0; i < 20; i++ {
		if r.Texto() != primeira {
			t.Fatal("saída mudou entre chamadas")
		}
	}
	if !(strings.Index(primeira, "c_alfa") < strings.Index(primeira, "c_meio") && strings.Index(primeira, "c_meio") < strings.Index(primeira, "c_zeta")) {
		t.Errorf("famílias fora de ordem:\n%s", primeira)
	}
	if !strings.Contains(primeira, `c_alfa{a="2",activity_type="Alfa",b="1"} 1`) {
		t.Errorf("rótulos fora de ordem:\n%s", primeira)
	}
	if !(strings.Index(primeira, `todas{activity_type="Alfa"}`) < strings.Index(primeira, `todas{activity_type="Meio"}`)) {
		t.Errorf("séries fora de ordem:\n%s", primeira)
	}
}

func TestEscapeDeRotulo(t *testing.T) {
	r := Novo()
	r.Handler().WithTags(map[string]string{"x": "a\"b\\c\nd"}).Counter("m").Inc(1)
	if got := r.Texto(); !strings.Contains(got, `m{x="a\"b\\c\nd"} 1`) {
		t.Fatalf("escape errado:\n%s", got)
	}
}

func TestNomesSaneados(t *testing.T) {
	r := Novo()
	r.Handler().WithTags(map[string]string{"tipo-x": "1", "le": "reservado"}).Counter("fabrica.gates-total").Inc(1)
	if got := r.Texto(); !strings.Contains(got, `fabrica_gates_total{tipo_x="1"} 1`) {
		t.Fatalf("nomes não saneados:\n%s", got)
	}
}

func TestWithTagsSobrepoeSemAlterarOriginal(t *testing.T) {
	r := Novo()
	base := r.Handler().WithTags(map[string]string{"activity_type": "none", "namespace": "ns"})
	base.WithTags(map[string]string{"activity_type": "ExecutarSkill"}).Counter("temporal_activity_execution_failed").Inc(1)
	base.Counter("temporal_activity_execution_failed").Inc(4)
	got := r.Texto()
	for _, l := range []string{
		`temporal_activity_execution_failed{activity_type="ExecutarSkill",namespace="ns"} 1`,
		`temporal_activity_execution_failed{activity_type="none",namespace="ns"} 4`,
	} {
		if !strings.Contains(got, l) {
			t.Errorf("falta %q em:\n%s", l, got)
		}
	}
}

func TestHistogramaEmSegundos(t *testing.T) {
	r := Novo()
	tm := r.Handler().WithTags(map[string]string{"activity_type": "ExecutarSkill"}).Timer("temporal_activity_execution_latency")
	tm.Record(5 * time.Millisecond) // no limite: entra em le=0.005
	tm.Record(90 * time.Minute)     // entre 1 h e 2 h
	tm.Record(40 * 24 * time.Hour)  // acima de 30 dias: só em +Inf
	got := r.Texto()
	rot := `activity_type="ExecutarSkill"`
	for _, l := range []string{
		"# TYPE temporal_activity_execution_latency histogram",
		`temporal_activity_execution_latency_bucket{` + rot + `,le="0.005"} 1`,
		`temporal_activity_execution_latency_bucket{` + rot + `,le="3600"} 1`,
		`temporal_activity_execution_latency_bucket{` + rot + `,le="7200"} 2`,
		`temporal_activity_execution_latency_bucket{` + rot + `,le="2.592e+06"} 2`,
		`temporal_activity_execution_latency_bucket{` + rot + `,le="+Inf"} 3`,
		`temporal_activity_execution_latency_sum{` + rot + `} 3.461400005e+06`,
		`temporal_activity_execution_latency_count{` + rot + `} 3`,
	} {
		if !strings.Contains(got, l+"\n") {
			t.Errorf("falta %q em:\n%s", l, got)
		}
	}
	if n := strings.Count(got, "_bucket{"); n != len(Buckets)+1 {
		t.Errorf("esperava %d buckets, veio %d", len(Buckets)+1, n)
	}
	if Buckets[0] != 0.005 || Buckets[len(Buckets)-1] != 30*24*3600 {
		t.Errorf("buckets devem ir de 5 ms a 30 dias: %v", Buckets)
	}
}

func TestTipoConflitanteIgnorado(t *testing.T) {
	r := Novo()
	r.Handler().Counter("x").Inc(1)
	r.Handler().Gauge("x").Update(9)
	r.Handler().Timer("x").Record(time.Second)
	if got := r.Texto(); got != "# TYPE x counter\nx 1\n" {
		t.Fatalf("tipo conflitante alterou a família:\n%s", got)
	}
}

func TestConcorrencia(t *testing.T) {
	r := Novo()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h := r.Handler().WithTags(map[string]string{"worker_type": "ActivityWorker"})
			for j := 0; j < 500; j++ {
				h.Counter("c").Inc(1)
				h.Gauge("g").Update(float64(j))
				h.Timer("t").Record(time.Millisecond)
				if j%100 == 0 {
					_ = r.Texto()
				}
			}
		}()
	}
	wg.Wait()
	got := r.Texto()
	for _, l := range []string{`c{worker_type="ActivityWorker"} 8000`, `t_count{worker_type="ActivityWorker"} 8000`} {
		if !strings.Contains(got, l+"\n") {
			t.Errorf("falta %q em:\n%s", l, got)
		}
	}
}

func TestHTTP(t *testing.T) {
	r := Novo()
	r.Handler().Counter("temporal_worker_start").Inc(1)
	srv := httptest.NewServer(r)
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if ct := resp.Header.Get("Content-Type"); ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Errorf("Content-Type: %q", ct)
	}
	if string(b) != "# TYPE temporal_worker_start counter\ntemporal_worker_start 0\n" { // primeira coleta: série nova zerada
		t.Errorf("corpo:\n%s", b)
	}
}

func TestRotulosColidentesSaoDeterministicos(t *testing.T) {
	for i := 0; i < 50; i++ {
		if got := formatarRotulos("m", map[string]string{"tipo-x": "a", "tipo_x": "b"}); got != `tipo_x="a"` {
			t.Fatalf("vale a menor chave original (tipo-x): %s", got)
		}
	}
}

func TestTimerIgnoraDuracaoNegativa(t *testing.T) {
	r := Novo()
	r.Handler().Timer("t").Record(-time.Second)
	if strings.Contains(r.Texto(), "t_count 1") {
		t.Errorf("duração negativa não deve contar: %s", r.Texto())
	}
}

func TestRotulosDaFabricaSoDaListaPermitida(t *testing.T) {
	r := Novo()
	h := r.Handler().WithTags(map[string]string{"namespace": "ns", "task_queue": "chronos-orquestracao", "workflow_type": "StoryWorkflow"})
	h.WithTags(map[string]string{"workflow": "StoryWorkflow", "etapa": "concluida", "projeto": "loja", "story": "1"}).
		Counter("chronos_encerramentos").Inc(1)
	// Fora do prefixo chronos_, nada é filtrado.
	h.WithTags(map[string]string{"projeto": "loja"}).Counter("temporal_outra").Inc(1)
	got := r.Texto()
	if !strings.Contains(got, `chronos_encerramentos{etapa="concluida",namespace="ns",task_queue="chronos-orquestracao",workflow="StoryWorkflow",workflow_type="StoryWorkflow"} 1`) {
		t.Fatalf("rótulos da fábrica errados:\n%s", got)
	}
	if !strings.Contains(got, `temporal_outra{namespace="ns",projeto="loja",task_queue="chronos-orquestracao",workflow_type="StoryWorkflow"} 1`) {
		t.Fatalf("métrica do SDK filtrada:\n%s", got)
	}
}

// A primeira coleta HTTP mostra contador e histograma novos zerados; a seguinte, o valor real.
// Sem isso, o increase() do Prometheus perde o primeiro evento de cada série.
func TestPrimeiraColetaZeraSerieNova(t *testing.T) {
	r := Novo()
	h := r.Handler()
	h.Counter("c").Inc(3)
	h.Timer("t").Record(time.Second)
	h.Gauge("g").Update(7)
	coletar := func() string {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		return rec.Body.String()
	}
	primeira := coletar()
	for _, l := range []string{"c 0\n", "t_count 0\n", "g 7\n"} {
		if !strings.Contains(primeira, l) {
			t.Errorf("primeira coleta sem %q:\n%s", l, primeira)
		}
	}
	segunda := coletar()
	for _, l := range []string{"c 3\n", "t_count 1\n"} {
		if !strings.Contains(segunda, l) {
			t.Errorf("segunda coleta sem %q:\n%s", l, segunda)
		}
	}
	if !strings.Contains(r.Texto(), "c 3\n") {
		t.Errorf("Texto mostra o valor atual: %s", r.Texto())
	}
}
