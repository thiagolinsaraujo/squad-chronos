package cli

import (
	"encoding/json"
	"fmt"
	"os"

	"squad-chronos/comum/i18n"
	"squad-chronos/installer/internal/ambiente"
	"squad-chronos/installer/internal/doctor"
	"squad-chronos/installer/internal/prompt"
)

func cmdUp(args []string) int {
	fs := novoFlagSet("up", "")
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	home, cfg, instalado := exigirInstalacao()
	if !instalado {
		return 1
	}
	if !subirEAguardar(home, cfg) {
		return 1
	}
	return 0
}

func cmdDown(args []string) int {
	fs := novoFlagSet("down", "[--apagar-dados]")
	apagar := fs.Bool("apagar-dados", false, i18n.T("flag.apagar_dados"))
	sim := fs.Bool("sim", false, i18n.T("flag.sim"))
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	home, _, instalado := exigirInstalacao()
	if !instalado {
		return 1
	}
	if *apagar && !*sim && !prompt.Confirmar(i18n.T("down.confirmar_apagar"), false) {
		info(i18n.T("down.cancelado"))
		return 0
	}
	if err := (ambiente.Ambiente{Home: home}).Parar(*apagar); err != nil {
		falha(err.Error())
		return 1
	}
	ok(i18n.T("down.ok"))
	return 0
}

func cmdStatus(args []string) int {
	fs := novoFlagSet("status", "")
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	home, cfg, instalado := exigirInstalacao()
	if !instalado {
		return 1
	}
	ss, err := ambiente.Ambiente{Home: home}.Servicos()
	if err != nil {
		falha(i18n.T("status.docker", err))
		return 1
	}
	if len(ss) == 0 {
		info(i18n.T("status.vazio"))
		return 0
	}
	fmt.Printf("%-18s %-12s %s\n", i18n.T("status.servico"), i18n.T("status.estado"), i18n.T("status.saude"))
	for _, s := range ss {
		saude := s.Health
		if s.State == "exited" {
			saude = i18n.T("status.saiu", s.ExitCode)
		}
		fmt.Printf("%-18s %-12s %s\n", s.Service, s.State, saude)
	}
	if ambiente.AvaliarEstado(ss).Pronto {
		fmt.Println()
		ok(i18n.T("up.ui", doctor.URLUI(cfg)))
	}
	return 0
}

func cmdLogs(args []string) int {
	fs := novoFlagSet("logs", "[serviço]")
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	home, _, instalado := exigirInstalacao()
	if !instalado {
		return 1
	}
	if err := (ambiente.Ambiente{Home: home}).Logs(fs.Arg(0)); err != nil {
		return 1
	}
	return 0
}

func cmdDoctor(args []string) int {
	fs := novoFlagSet("doctor", "[--json]")
	comoJSON := fs.Bool("json", false, i18n.T("flag.json"))
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	home, cfg, err := carregar()
	if err != nil {
		falha(err.Error())
		return 1
	}
	rs := doctor.Todos(home, cfg)
	codigo := 0
	for _, r := range rs {
		if r.Status == doctor.Erro {
			codigo = 1
		}
	}
	if *comoJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(rs)
		return codigo
	}
	titulo(i18n.T("doctor.titulo"))
	for _, r := range rs {
		mostrar(r)
	}
	if codigo != 0 {
		fmt.Println()
		info(i18n.T("doctor.sugestao_guia"))
	}
	return codigo
}
