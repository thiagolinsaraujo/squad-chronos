// Comando chronos-worker: sobe os workers Temporal da fábrica (ADR 0002, ADR 0006).
//
// Um processo atende a fila de orquestração (só workflows) e uma fila `ia-<cli>` por CLI de IA
// encontrada na máquina (só activities). Com --ops, atende também a fila de operação (ADR 0011). Em produção, rode um processo por fila, em máquinas separadas.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/worker"

	"squad-chronos/comum/i18n"
	"squad-chronos/workers/fabrica/activities"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
	"squad-chronos/workers/fabrica/metricas"
	"squad-chronos/workers/fabrica/workflows"
)

// instalacao é a parte do CHRONOS_HOME/config.json que o worker usa.
type instalacao struct {
	Idioma        string `json:"idioma"`
	Namespace     string `json:"namespace"`
	PortaTemporal int    `json:"porta_temporal"`
}

func home() string {
	if h := os.Getenv("CHRONOS_HOME"); h != "" {
		return h
	}
	u, err := os.UserHomeDir()
	if err != nil {
		return ".chronos"
	}
	return filepath.Join(u, ".chronos")
}

func primeiro(valores ...string) string {
	for _, v := range valores {
		if v != "" {
			return v
		}
	}
	return ""
}

// EnderecoMetricas é onde o worker expõe /metrics por padrão (ADR 0006, emenda de 2026-12-02).
const EnderecoMetricas = "127.0.0.1:8236"

// enderecoMetricas lê CHRONOS_METRICAS; definida e vazia desliga o endpoint.
func enderecoMetricas() string {
	if v, ok := os.LookupEnv("CHRONOS_METRICAS"); ok {
		return strings.TrimSpace(v)
	}
	return EnderecoMetricas
}

// servirMetricas abre o endpoint /metrics. Se a porta estiver ocupada, avisa e devolve nil: o worker segue sem métricas.
func servirMetricas(endereco string, reg *metricas.Registro) *http.Server {
	ln, err := net.Listen("tcp", endereco)
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("worker.metricas_indisponivel", endereco, err.Error()))
		return nil
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", reg)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, i18n.T("worker.metricas_indisponivel", endereco, err.Error()))
		}
	}()
	fmt.Println(i18n.T("worker.metricas", "http://"+ln.Addr().String()+"/metrics"))
	return srv
}

// opsPadrao liga a fila de operação quando há uma instalação local em CHRONOS_HOME; CHRONOS_OPS decide se definida.
func opsPadrao(dir string) bool {
	if v, err := strconv.ParseBool(os.Getenv("CHRONOS_OPS")); err == nil {
		return v
	}
	_, err := os.Stat(filepath.Join(dir, "infra", "temporal", "docker-compose.yml"))
	return err == nil
}

// maximoLog é o tamanho a partir do qual o log anterior vira .1 na partida do worker.
const maximoLog = 10 << 20

func abrirLog(caminho string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return nil, err
	}
	if info, err := os.Stat(caminho); err == nil && info.Size() > maximoLog {
		_ = os.Rename(caminho, caminho+".1")
	}
	return os.OpenFile(caminho, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
}

func main() { os.Exit(rodar()) }

func rodar() int {
	dir := home()
	inst := instalacao{Namespace: "chronos-dev", PortaTemporal: 7233}
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		_ = json.Unmarshal(b, &inst)
	}
	if !i18n.Definir(primeiro(os.Getenv("CHRONOS_IDIOMA"), inst.Idioma)) {
		i18n.Definir(i18n.DoSistema())
	}

	fs := flag.NewFlagSet("chronos-worker", flag.ContinueOnError)
	endereco := fs.String("endereco", primeiro(os.Getenv("TEMPORAL_ADDRESS"), fmt.Sprintf("localhost:%d", inst.PortaTemporal)), i18n.T("worker.flag.endereco"))
	namespace := fs.String("namespace", primeiro(os.Getenv("TEMPORAL_NAMESPACE"), inst.Namespace), i18n.T("worker.flag.namespace"))
	filas := fs.String("filas", os.Getenv("CHRONOS_FILAS"), i18n.T("worker.flag.filas"))
	ambiente := fs.String("ambiente", os.Getenv("CHRONOS_AMBIENTE"), i18n.T("worker.flag.ambiente"))
	orquestracao := fs.Bool("orquestracao", true, i18n.T("worker.flag.orquestracao"))
	paralelo := fs.Int("paralelo", 2, i18n.T("worker.flag.paralelo"))
	pacotes := fs.String("pacotes", primeiro(os.Getenv("CHRONOS_PACOTES"), filepath.Join(dir, "ecossistemas")), i18n.T("worker.flag.pacotes"))
	enderecoMet := fs.String("metricas", enderecoMetricas(), i18n.T("worker.flag.metricas"))
	ops := fs.Bool("ops", opsPadrao(dir), i18n.T("worker.flag.ops"))
	if err := fs.Parse(os.Args[1:]); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	var lista []string
	if strings.TrimSpace(*filas) == "" {
		// Sem --filas, atende as CLIs instaladas nesta máquina.
		for _, c := range domain.CLIs {
			if adapters.Existe(c) {
				lista = append(lista, "ia-"+c)
			}
		}
	} else {
		for _, f := range strings.Split(*filas, ",") {
			if f = strings.TrimSpace(f); f != "" {
				lista = append(lista, f)
			}
		}
	}
	if *ambiente != "" {
		// Um worker com ambiente especial atende também a fila `ia-<cli>-<ambiente>` (ADR 0006).
		for _, f := range append([]string(nil), lista...) {
			if com := domain.Fila(f, *ambiente); com != f {
				lista = append(lista, com)
			}
		}
	}
	for _, f := range lista {
		c, err := domain.CLIDaFila(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("worker.fila_invalida", f, err.Error()))
			return 2
		}
		if !adapters.Existe(c) {
			fmt.Fprintln(os.Stderr, i18n.T("worker.sem_cli", f, c))
			return 2
		}
	}
	if len(lista) == 0 && !*orquestracao && !*ops {
		fmt.Fprintln(os.Stderr, i18n.T("worker.nada"))
		return 2
	}

	// Métricas do SDK em /metrics (formato texto do Prometheus). Sem endpoint, o SDK usa o handler nulo.
	var handlerMetricas client.MetricsHandler
	if e := strings.TrimSpace(*enderecoMet); e != "" {
		reg := metricas.Novo()
		if srv := servirMetricas(e, reg); srv != nil {
			handlerMetricas = reg.Handler()
			defer func() {
				ctx, cancelar := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancelar()
				_ = srv.Shutdown(ctx)
			}()
		}
	}

	var saidaLog io.Writer = os.Stderr
	if *ops {
		// A análise de logs lê este arquivo. Sem ele, só os serviços do compose são analisados.
		if f, err := abrirLog(activities.ArquivoLogWorker(dir)); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("worker.log_indisponivel", err.Error()))
		} else {
			defer f.Close()
			saidaLog = io.MultiWriter(os.Stderr, f)
		}
	}

	c, err := client.Dial(client.Options{
		HostPort: *endereco, Namespace: *namespace,
		Logger:         log.NewStructuredLogger(slog.New(slog.NewTextHandler(saidaLog, &slog.HandlerOptions{Level: slog.LevelInfo}))),
		MetricsHandler: handlerMetricas,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, i18n.T("worker.erro_conexao", *endereco, err.Error()))
		return 1
	}
	defer c.Close()
	fmt.Println(i18n.T("worker.conectado", *endereco, *namespace))

	var workers []worker.Worker
	if *orquestracao {
		w := worker.New(c, domain.FilaOrquestracao, worker.Options{})
		workflows.Registrar(w)
		workers = append(workers, w)
		fmt.Println(i18n.T("worker.fila_orquestracao", domain.FilaOrquestracao))
	}
	for _, f := range lista {
		cli, _ := domain.CLIDaFila(f)
		w := worker.New(c, f, worker.Options{DisableWorkflowWorker: true, MaxConcurrentActivityExecutionSize: *paralelo})
		(&activities.Atividades{CLI: cli, Git: adapters.Git{Home: dir}, DirPacotes: *pacotes}).Registrar(w)
		workers = append(workers, w)
		fmt.Println(i18n.T("worker.fila_ia", f, cli))
	}
	if *ops {
		w := worker.New(c, domain.FilaOps, worker.Options{DisableWorkflowWorker: true, MaxConcurrentActivityExecutionSize: 2})
		(&activities.Operacao{Home: dir}).Registrar(w)
		workers = append(workers, w)
		fmt.Println(i18n.T("worker.fila_ops", domain.FilaOps))
	}
	if len(lista) > 0 {
		fmt.Fprintln(os.Stderr, i18n.T("worker.aviso_autonomia", filepath.Join(dir, "worktrees")))
	}

	for _, w := range workers {
		if err := w.Start(); err != nil {
			fmt.Fprintln(os.Stderr, i18n.T("worker.erro_inicio", err.Error()))
			return 1
		}
	}
	fmt.Println(i18n.T("worker.pronto"))
	<-worker.InterruptCh()
	fmt.Println(i18n.T("worker.encerrando"))
	// Stop espera as activities em andamento receberem o cancelamento.
	for _, w := range workers {
		w.Stop()
	}
	return 0
}
