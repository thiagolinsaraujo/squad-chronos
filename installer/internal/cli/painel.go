package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"squad-chronos/comum/i18n"
	"squad-chronos/installer/internal/doctor"
	"squad-chronos/installer/internal/painel"
	"squad-chronos/installer/internal/sistema"
)

func cmdPainel(args []string) int {
	fs := novoFlagSet("painel", "[--porta N] [--abrir] [--demo | --limpar-demo]")
	porta := fs.Int("porta", 0, i18n.T("flag.porta_painel"))
	abrir := fs.Bool("abrir", false, i18n.T("flag.abrir"))
	demo := fs.Bool("demo", false, i18n.T("flag.demo"))
	limpar := fs.Bool("limpar-demo", false, i18n.T("flag.limpar_demo"))
	janela := fs.Duration("janela", 7*24*time.Hour, i18n.T("flag.janela"))
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	_, cfg, instalado := exigirInstalacao()
	if !instalado {
		return 1
	}
	cliente := painel.NovoCliente(cfg.PortaHTTP, cfg.Namespace)
	ctx := context.Background()
	if err := cliente.Saudavel(ctx); err != nil {
		mostrar(doctor.APIHTTP(cfg))
		return 1
	}

	if *limpar {
		n, err := painel.LimparDemo(ctx, cliente)
		if err != nil {
			falha(err.Error())
			return 1
		}
		ok(i18n.T("painel.demo_limpa", n))
		return 0
	}
	if *demo {
		n, err := painel.SemearDemo(ctx, cliente)
		if err != nil {
			falha(err.Error())
			return 1
		}
		ok(i18n.T("painel.demo_criada", n))
	}

	if *porta == 0 {
		*porta = cfg.PortaPainel
	}
	ouvinte, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *porta))
	if err != nil {
		falha(i18n.T("painel.porta_ocupada", *porta))
		return 1
	}
	srv := &http.Server{
		Handler: (&painel.Servidor{
			Cliente: cliente, URLUI: fmt.Sprintf("http://localhost:%d", cfg.PortaUI),
			Prometheus: painel.NovoPrometheus(doctor.URLPrometheus(cfg)),
			Squad:      cfg.Squad, Demo: *demo, Janela: *janela, Limite: 2000,
		}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	endereco := fmt.Sprintf("http://localhost:%d", *porta)
	ok(i18n.T("painel.no_ar", endereco))
	sutil(i18n.T("painel.parar"))
	if *abrir {
		if err := sistema.AbrirNavegador(endereco); err != nil {
			aviso(err.Error())
		}
	}

	sinais := make(chan os.Signal, 1)
	signal.Notify(sinais, os.Interrupt, syscall.SIGTERM)
	erros := make(chan error, 1)
	go func() { erros <- srv.Serve(ouvinte) }()
	select {
	case <-sinais:
		fmt.Println()
		c, cancelar := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelar()
		srv.Shutdown(c)
		info(i18n.T("painel.encerrado"))
		return 0
	case err := <-erros:
		if errors.Is(err, http.ErrServerClosed) {
			return 0
		}
		falha(err.Error())
		return 1
	}
}
