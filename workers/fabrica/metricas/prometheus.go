// Pacote metricas expõe as métricas do SDK do Temporal e as da fábrica (chronos_*) no formato texto
// do Prometheus (0.0.4), sem dependência nova: o Registro implementa client.MetricsHandler e http.Handler.
//
// Contadores e gauges viram as famílias counter e gauge. Timers viram histogramas em segundos, com
// buckets de 5 ms a 30 dias, porque activities de IA duram horas e workflows esperam dias por uma pessoa.
// A saída é determinística: famílias, séries e rótulos ordenados.
package metricas

import (
	"bufio"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.temporal.io/sdk/client"
)

// Buckets são os limites superiores (em segundos) dos histogramas, de 5 ms a 30 dias.
var Buckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30,
	60, 120, 300, 600, 1800, 3600, 7200, 14400, 28800, 86400, 172800, 604800, 1209600, 2592000,
}

const (
	tipoContador  = "counter"
	tipoGauge     = "gauge"
	tipoHistogram = "histogram"
)

// Registro guarda as séries em memória. É seguro para uso concorrente.
type Registro struct {
	mu       sync.Mutex
	familias map[string]*familia
}

type familia struct {
	tipo   string
	series map[string]*serie // chave: rótulos já formatados e ordenados
}

type serie struct {
	rotulos  string // {a="1",b="2"} sem as chaves, ex.: a="1",b="2"
	valor    float64
	buckets  []uint64 // não cumulativos; acumulados na escrita
	soma     float64
	contagem uint64
	// exposta marca a série já mostrada numa coleta HTTP. Antes disso, contador e histograma saem
	// zerados: o increase() do Prometheus só conta a partir da segunda amostra, e sem o zero o
	// primeiro evento de cada combinação de rótulos se perderia (quase todas as chronos_* são raras).
	exposta bool
}

// Novo cria um registro vazio.
func Novo() *Registro { return &Registro{familias: map[string]*familia{}} }

// Handler devolve o client.MetricsHandler raiz (sem tags) para o client.Dial.
func (r *Registro) Handler() client.MetricsHandler { return &handler{r: r} }

// obter devolve (criando se preciso) a série do nome e das tags. Nil se o nome já existe com outro tipo.
func (r *Registro) obter(nome, tipo string, tags map[string]string) *serie {
	nome = sanear(nome)
	rot := formatarRotulos(nome, tags)
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.familias[nome]
	if f == nil {
		f = &familia{tipo: tipo, series: map[string]*serie{}}
		r.familias[nome] = f
	} else if f.tipo != tipo {
		return nil
	}
	s := f.series[rot]
	if s == nil {
		s = &serie{rotulos: rot}
		if tipo == tipoHistogram {
			s.buckets = make([]uint64, len(Buckets))
		}
		f.series[rot] = s
	}
	return s
}

// handler implementa client.MetricsHandler com um conjunto fixo de tags.
type handler struct {
	r    *Registro
	tags map[string]string
}

func (h *handler) WithTags(tags map[string]string) client.MetricsHandler {
	novas := make(map[string]string, len(h.tags)+len(tags))
	for k, v := range h.tags {
		novas[k] = v
	}
	for k, v := range tags {
		novas[k] = v
	}
	return &handler{r: h.r, tags: novas}
}

func (h *handler) Counter(nome string) client.MetricsCounter {
	s := h.r.obter(nome, tipoContador, h.tags)
	return contador{r: h.r, s: s}
}

func (h *handler) Gauge(nome string) client.MetricsGauge {
	s := h.r.obter(nome, tipoGauge, h.tags)
	return gauge{r: h.r, s: s}
}

func (h *handler) Timer(nome string) client.MetricsTimer {
	s := h.r.obter(nome, tipoHistogram, h.tags)
	return timer{r: h.r, s: s}
}

type contador struct {
	r *Registro
	s *serie
}

// Inc ignora valores negativos: contador só cresce.
func (c contador) Inc(d int64) {
	if c.s == nil || d <= 0 {
		return
	}
	c.r.mu.Lock()
	c.s.valor += float64(d)
	c.r.mu.Unlock()
}

type gauge struct {
	r *Registro
	s *serie
}

func (g gauge) Update(v float64) {
	if g.s == nil {
		return
	}
	g.r.mu.Lock()
	g.s.valor = v
	g.r.mu.Unlock()
}

type timer struct {
	r *Registro
	s *serie
}

func (t timer) Record(d time.Duration) {
	if t.s == nil || d < 0 {
		return // duração negativa corromperia o primeiro bucket e a soma
	}
	seg := d.Seconds()
	i := sort.SearchFloat64s(Buckets, seg) // primeiro limite >= seg
	t.r.mu.Lock()
	if i < len(t.s.buckets) {
		t.s.buckets[i]++
	}
	t.s.soma += seg
	t.s.contagem++
	t.r.mu.Unlock()
}

// ServeHTTP escreve todas as séries no formato texto 0.0.4.
func (r *Registro) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	if req.Method == http.MethodHead {
		return
	}
	bw := bufio.NewWriter(w)
	bw.WriteString(r.exposicao(true))
	bw.Flush()
}

// Texto devolve a exposição completa com os valores atuais, em ordem estável (sem o zero da primeira coleta).
func (r *Registro) Texto() string { return r.exposicao(false) }

// exposicao monta o texto. Em coleta (coleta=true), série nova de contador ou histograma sai zerada uma vez.
func (r *Registro) exposicao(coleta bool) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	nomes := make([]string, 0, len(r.familias))
	for n := range r.familias {
		nomes = append(nomes, n)
	}
	sort.Strings(nomes)
	var b strings.Builder
	for _, n := range nomes {
		f := r.familias[n]
		chaves := make([]string, 0, len(f.series))
		for k := range f.series {
			chaves = append(chaves, k)
		}
		sort.Strings(chaves)
		b.WriteString("# TYPE " + n + " " + f.tipo + "\n")
		for _, k := range chaves {
			s := f.series[k]
			zerar := coleta && !s.exposta && f.tipo != tipoGauge
			if coleta {
				s.exposta = true
			}
			if f.tipo != tipoHistogram {
				v := s.valor
				if zerar {
					v = 0
				}
				linha(&b, n, s.rotulos, "", v)
				continue
			}
			var acc uint64
			for i, lim := range Buckets {
				acc += s.buckets[i]
				v := float64(acc)
				if zerar {
					v = 0
				}
				linha(&b, n+"_bucket", s.rotulos, `le="`+numero(lim)+`"`, v)
			}
			soma, contagem := s.soma, float64(s.contagem)
			if zerar {
				soma, contagem = 0, 0
			}
			linha(&b, n+"_bucket", s.rotulos, `le="+Inf"`, contagem)
			linha(&b, n+"_sum", s.rotulos, "", soma)
			linha(&b, n+"_count", s.rotulos, "", contagem)
		}
	}
	return b.String()
}

func linha(b *strings.Builder, nome, rotulos, extra string, v float64) {
	b.WriteString(nome)
	if rotulos != "" || extra != "" {
		b.WriteByte('{')
		b.WriteString(rotulos)
		if rotulos != "" && extra != "" {
			b.WriteByte(',')
		}
		b.WriteString(extra)
		b.WriteByte('}')
	}
	b.WriteByte(' ')
	b.WriteString(numero(v))
	b.WriteByte('\n')
}

func numero(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// prefixoFabrica marca as métricas da fábrica (emenda de 2026-12-02 ao ADR 0006).
const prefixoFabrica = "chronos_"

// rotulosFabrica são os únicos rótulos aceitos nas métricas da fábrica. Qualquer outro é descartado na
// exposição, para nenhum dado sensível (projeto, story, repositório, autor, texto livre) vazar.
var rotulosFabrica = map[string]bool{
	"namespace": true, "task_queue": true, "workflow_type": true,
	"workflow": true, "etapa": true, "motivo": true, "acao": true, "resultado": true,
	"componente": true, "gate": true, "status": true, "categoria": true,
	"cli": true, "modelo": true, "tipo": true,
}

// formatarRotulos ordena as tags pelo nome e escapa os valores. Rótulo "le" é reservado ao histograma.
// Nas métricas da fábrica (nome com prefixo chronos_), só passam os rótulos de rotulosFabrica.
// Se duas chaves viram o mesmo nome depois de saneadas, vale a menor chave original: a saída não depende
// da ordem do mapa.
func formatarRotulos(nome string, tags map[string]string) string {
	fabrica := strings.HasPrefix(nome, prefixoFabrica)
	originais := make([]string, 0, len(tags))
	for k := range tags {
		originais = append(originais, k)
	}
	sort.Strings(originais)
	nomes := make([]string, 0, len(tags))
	vals := make(map[string]string, len(tags))
	for _, o := range originais {
		k := sanear(o)
		if k == "le" || strings.HasPrefix(k, "__") || (fabrica && !rotulosFabrica[k]) {
			continue
		}
		if _, existe := vals[k]; existe {
			continue
		}
		nomes = append(nomes, k)
		vals[k] = tags[o]
	}
	sort.Strings(nomes)
	var b strings.Builder
	for i, k := range nomes {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k + `="` + escapar(vals[k]) + `"`)
	}
	return b.String()
}

// escapar segue o formato texto: barra invertida, aspas e quebra de linha.
func escapar(v string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(v)
}

// sanear troca o que não é [a-zA-Z0-9_] por "_" e evita começar com dígito.
func sanear(n string) string {
	if n == "" {
		return "_"
	}
	b := []byte(n)
	for i, c := range b {
		ok := c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (i > 0 && c >= '0' && c <= '9')
		if !ok {
			b[i] = '_'
		}
	}
	return string(b)
}
