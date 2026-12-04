// Package ambiente opera o Temporal local via docker compose, a partir dos arquivos em CHRONOS_HOME.
package ambiente

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"squad-chronos/installer/internal/sistema"
)

// Ambiente aponta para uma instalação em CHRONOS_HOME.
type Ambiente struct{ Home string }

// Servico é uma linha de `docker compose ps`.
type Servico struct {
	Service  string `json:"Service"`
	State    string `json:"State"`
	ExitCode int    `json:"ExitCode"`
	Health   string `json:"Health"`
}

// ErrTempoEsgotado indica que o ambiente não ficou pronto no prazo.
var ErrTempoEsgotado = errors.New("timeout")

func (a Ambiente) compose() string {
	return filepath.Join(a.Home, "infra", "temporal", "docker-compose.yml")
}
func (a Ambiente) env() string { return filepath.Join(a.Home, ".env") }

func (a Ambiente) args(extra ...string) []string {
	return append([]string{"compose", "-f", a.compose(), "--env-file", a.env()}, extra...)
}

// Instalado informa se os arquivos do ambiente existem.
func (a Ambiente) Instalado() bool {
	for _, p := range []string{a.compose(), a.env()} {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// Subir cria ou atualiza os containers, mostrando o progresso do Docker.
func (a Ambiente) Subir() error {
	return sistema.RodarVisivel("docker", a.args("up", "-d", "--remove-orphans")...)
}

// Parar remove os containers; com apagarDados, remove também o volume do Postgres.
func (a Ambiente) Parar(apagarDados bool) error {
	args := a.args("down", "--remove-orphans")
	if apagarDados {
		args = append(args, "-v")
	}
	return sistema.RodarVisivel("docker", args...)
}

// Logs mostra as últimas linhas de log de um serviço (ou de todos).
func (a Ambiente) Logs(servico string) error {
	args := a.args("logs", "--tail", "100")
	if servico != "" {
		args = append(args, servico)
	}
	return sistema.RodarVisivel("docker", args...)
}

// Servicos lista os containers do projeto, incluindo os que já terminaram.
func (a Ambiente) Servicos() ([]Servico, error) {
	out, err := exec.Command("docker", a.args("ps", "-a", "--format", "json")...).Output()
	if err != nil {
		return nil, err
	}
	return ParsePS(out)
}

// ParsePS aceita os dois formatos do `docker compose ps --format json`: lista JSON ou um objeto por linha.
func ParsePS(b []byte) ([]Servico, error) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil, nil
	}
	var lista []Servico
	if b[0] == '[' {
		err := json.Unmarshal(b, &lista)
		return lista, err
	}
	for _, linha := range bytes.Split(b, []byte("\n")) {
		linha = bytes.TrimSpace(linha)
		if len(linha) == 0 {
			continue
		}
		var s Servico
		if err := json.Unmarshal(linha, &s); err != nil {
			return nil, err
		}
		lista = append(lista, s)
	}
	return lista, nil
}

// Estado resume a situação do ambiente a partir dos serviços.
type Estado struct {
	Pronto         bool
	SetupRodando   bool
	SetupFalhou    bool
	TemporalNoAr   bool
	ServicosAtivos int
}

// AvaliarEstado interpreta a lista de serviços.
func AvaliarEstado(servicos []Servico) Estado {
	m := map[string]Servico{}
	var e Estado
	for _, s := range servicos {
		m[s.Service] = s
		if s.State == "running" {
			e.ServicosAtivos++
		}
	}
	setup := m["temporal-setup"]
	e.TemporalNoAr = m["temporal"].State == "running"
	e.SetupRodando = setup.State == "running" || setup.State == "restarting" || setup.State == "created"
	e.SetupFalhou = setup.State == "exited" && setup.ExitCode != 0
	e.Pronto = e.TemporalNoAr && setup.State == "exited" && setup.ExitCode == 0 && m["temporal-ui"].State == "running"
	return e
}

// Aguardar espera o ambiente ficar pronto, chamando tique a cada verificação.
func (a Ambiente) Aguardar(prazo time.Duration, tique func()) error {
	limite := time.Now().Add(prazo)
	for time.Now().Before(limite) {
		if ss, err := a.Servicos(); err == nil {
			e := AvaliarEstado(ss)
			if e.Pronto {
				return nil
			}
			if e.SetupFalhou {
				return errors.New("temporal-setup")
			}
		}
		if tique != nil {
			tique()
		}
		time.Sleep(3 * time.Second)
	}
	return ErrTempoEsgotado
}
