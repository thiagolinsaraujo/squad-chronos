// Package doctor verifica a máquina e a instalação; o guia usa as mesmas verificações.
package doctor

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/i18n"
	"squad-chronos/installer/internal/ambiente"
	"squad-chronos/installer/internal/config"
	"squad-chronos/installer/internal/sistema"
)

// Status de uma verificação.
type Status string

const (
	OK    Status = "ok"
	Aviso Status = "aviso"
	Erro  Status = "erro"
)

// Resultado de uma verificação.
type Resultado struct {
	ID      string `json:"id"`
	Status  Status `json:"status"`
	Titulo  string `json:"titulo"`
	Detalhe string `json:"detalhe,omitempty"`
	Dica    string `json:"dica,omitempty"`
}

func novo(id string, s Status, detalhe, dica string) Resultado {
	return Resultado{ID: id, Status: s, Titulo: i18n.T("doctor." + id), Detalhe: detalhe, Dica: dica}
}

// URLUI devolve o endereço da Temporal UI no namespace da instalação.
func URLUI(c *config.Config) string {
	return fmt.Sprintf("http://localhost:%d/namespaces/%s/workflows", c.PortaUI, c.Namespace)
}

// URLMetricas devolve a aba Saúde do painel, que mostra as métricas do Temporal.
func URLMetricas(c *config.Config) string {
	return fmt.Sprintf("http://localhost:%d/#saude", c.PortaPainel)
}

// URLPrometheus devolve a API do Prometheus local, ou "" se a observabilidade estiver desligada.
func URLPrometheus(c *config.Config) string {
	if c == nil || !c.Observabilidade {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", c.PortaPrometheus)
}

// APIHTTP verifica a API HTTP do Temporal, de onde o painel lê as execuções.
func APIHTTP(c *config.Config) Resultado {
	if c == nil {
		return novo("api", Erro, "", i18n.T("dica.install"))
	}
	if !sistema.HTTPOK(fmt.Sprintf("http://127.0.0.1:%d/api/v1/namespaces/%s", c.PortaHTTP, c.Namespace)) {
		return novo("api", Erro, i18n.T("doctor.api.fora", c.PortaHTTP), i18n.T("dica.up_reinstalar"))
	}
	return novo("api", OK, fmt.Sprintf("http://127.0.0.1:%d", c.PortaHTTP), "")
}

// Prometheus verifica o Prometheus quando a observabilidade está ligada.
func Prometheus(c *config.Config) Resultado {
	if c == nil {
		return novo("prometheus", Erro, "", i18n.T("dica.install"))
	}
	if !c.Observabilidade {
		return novo("prometheus", OK, i18n.T("doctor.prometheus.desligado"), "")
	}
	if !sistema.HTTPOK(URLPrometheus(c) + "/-/ready") {
		return novo("prometheus", Erro, i18n.T("doctor.prometheus.fora", c.PortaPrometheus), i18n.T("dica.up"))
	}
	return novo("prometheus", OK, URLPrometheus(c), "")
}

// Docker verifica o executável e o daemon.
func Docker() Resultado {
	if !sistema.Existe("docker") {
		return novo("docker", Erro, i18n.T("doctor.docker.ausente"), i18n.T("doctor.docker.dica_instalar"))
	}
	v, err := sistema.Rodar("docker", "info", "--format", "{{.ServerVersion}}")
	if err != nil {
		return novo("docker", Erro, i18n.T("doctor.docker.parado"), i18n.T("doctor.docker.dica_iniciar"))
	}
	return novo("docker", OK, i18n.T("doctor.versao", v), "")
}

// Compose verifica o docker compose v2.
func Compose() Resultado {
	v, err := sistema.Rodar("docker", "compose", "version", "--short")
	if err != nil {
		return novo("compose", Erro, i18n.T("doctor.compose.ausente"), i18n.T("doctor.compose.dica"))
	}
	return novo("compose", OK, i18n.T("doctor.versao", v), "")
}

// Git verifica o git, necessário para os worktrees da fábrica.
func Git() Resultado {
	v, err := sistema.Rodar("git", "--version")
	if err != nil {
		return novo("git", Aviso, i18n.T("doctor.git.ausente"), i18n.T("doctor.git.dica"))
	}
	return novo("git", OK, v, "")
}

// Instalacao verifica config.json e os arquivos do ambiente.
func Instalacao(home string, c *config.Config) Resultado {
	if c == nil || !(ambiente.Ambiente{Home: home}).Instalado() {
		return novo("instalacao", Erro, i18n.T("doctor.instalacao.ausente", home), i18n.T("dica.install"))
	}
	return novo("instalacao", OK, i18n.T("doctor.instalacao.ok", home, i18n.Nome(c.Idioma), c.Squad, c.Pais), "")
}

// Temporal verifica o servidor e o setup do namespace e dos search attributes.
func Temporal(home string, c *config.Config) Resultado {
	if c == nil {
		return novo("temporal", Erro, i18n.T("doctor.instalacao.ausente", home), i18n.T("dica.install"))
	}
	if !sistema.PortaResponde(c.PortaTemporal) {
		return novo("temporal", Erro, i18n.T("doctor.temporal.fora", c.PortaTemporal), i18n.T("dica.up"))
	}
	ss, err := ambiente.Ambiente{Home: home}.Servicos()
	if err != nil {
		return novo("temporal", Aviso, i18n.T("doctor.temporal.desconhecido", c.PortaTemporal), "")
	}
	e := ambiente.AvaliarEstado(ss)
	switch {
	case !e.TemporalNoAr:
		return novo("temporal", Aviso, i18n.T("doctor.temporal.outro", c.PortaTemporal), i18n.T("doctor.temporal.dica_porta"))
	case e.SetupFalhou:
		return novo("temporal", Erro, i18n.T("doctor.temporal.setup_falhou"), i18n.T("dica.logs_setup"))
	case e.SetupRodando:
		return novo("temporal", Aviso, i18n.T("doctor.temporal.setup_rodando"), i18n.T("dica.aguarde"))
	}
	return novo("temporal", OK, i18n.T("doctor.temporal.ok", c.PortaTemporal, c.Namespace), "")
}

// UI verifica a Temporal UI.
func UI(c *config.Config) Resultado {
	if c == nil {
		return novo("ui", Erro, "", i18n.T("dica.install"))
	}
	if !sistema.HTTPOK(fmt.Sprintf("http://localhost:%d/", c.PortaUI)) {
		return novo("ui", Erro, i18n.T("doctor.ui.fora", c.PortaUI), i18n.T("dica.up"))
	}
	return novo("ui", OK, URLUI(c), "")
}

// CLIsIA são as CLIs de IA da fábrica (ADR 0003).
var CLIsIA = []string{"claude", "codex", "gemini"}

// IA verifica se ao menos uma CLI de IA está instalada. A autenticação não é verificada.
func IA() Resultado {
	var achadas []string
	for _, c := range CLIsIA {
		if sistema.Existe(c) {
			achadas = append(achadas, c)
		}
	}
	if len(achadas) == 0 {
		return novo("ia", Erro, i18n.T("doctor.ia.nenhuma"), i18n.T("doctor.ia.dica"))
	}
	return novo("ia", OK, i18n.T("doctor.ia.ok", strings.Join(achadas, ", ")), i18n.T("doctor.ia.autenticacao"))
}

// Worker verifica se há um worker da fábrica atendendo a fila de orquestração (ADR 0006).
// Sem worker os workflows ficam parados, por isso a falta é aviso e não erro: o ambiente está de pé.
func Worker(c *config.Config) Resultado {
	if c == nil {
		return novo("worker", Erro, "", i18n.T("dica.install"))
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/api/v1/namespaces/%s/task-queues/chronos-orquestracao?taskQueueType=TASK_QUEUE_TYPE_WORKFLOW", c.PortaHTTP, c.Namespace)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(url)
	if err != nil {
		return novo("worker", Aviso, i18n.T("doctor.worker.fora"), i18n.T("doctor.worker.dica"))
	}
	defer resp.Body.Close()
	var r struct {
		Pollers []struct {
			LastAccessTime time.Time `json:"lastAccessTime"`
			Identity       string    `json:"identity"`
		} `json:"pollers"`
	}
	if json.NewDecoder(resp.Body).Decode(&r) != nil {
		return novo("worker", Aviso, i18n.T("doctor.worker.fora"), i18n.T("doctor.worker.dica"))
	}
	// O servidor lembra dos pollers por alguns minutos; só conta quem fez polling há pouco.
	for _, p := range r.Pollers {
		if time.Since(p.LastAccessTime) < 2*time.Minute {
			return novo("worker", OK, i18n.T("doctor.worker.ok", p.Identity), "")
		}
	}
	return novo("worker", Aviso, i18n.T("doctor.worker.fora"), i18n.T("doctor.worker.dica"))
}

// Toolchains verifica os requisitos de cada ecossistema escolhido pela squad.
func Toolchains(home string, c *config.Config) []Resultado {
	if c == nil || len(c.Ecossistemas) == 0 {
		return []Resultado{novo("toolchains", Aviso, i18n.T("doctor.toolchains.nenhum"), i18n.T("dica.guia"))}
	}
	pacotes, err := ecossistema.Carregar(filepath.Join(home, "ecossistemas"))
	if err != nil {
		return []Resultado{novo("toolchains", Erro, err.Error(), i18n.T("dica.install"))}
	}
	var rs []Resultado
	for _, id := range c.Ecossistemas {
		p, ok := ecossistema.PorID(pacotes, id)
		if !ok {
			rs = append(rs, novo("toolchains", Erro, i18n.T("doctor.toolchains.desconhecido", id), i18n.T("dica.install")))
			continue
		}
		var faltam, manuais []string
		for _, v := range ecossistema.VerificarRequisitos(p) {
			switch {
			case v.Atendido:
			case v.Manual:
				manuais = append(manuais, v.Texto)
			case v.Opcional:
				manuais = append(manuais, v.Texto)
			default:
				faltam = append(faltam, v.Texto)
			}
		}
		r := novo("toolchains", OK, i18n.T("doctor.toolchains.ok"), "")
		switch {
		case len(faltam) > 0:
			r = novo("toolchains", Aviso, i18n.T("doctor.toolchains.faltam", strings.Join(faltam, ", ")), i18n.T("doctor.toolchains.dica"))
		case len(manuais) > 0:
			r = novo("toolchains", Aviso, i18n.T("doctor.toolchains.manuais", strings.Join(manuais, ", ")), "")
		}
		r.Titulo = i18n.T("doctor.toolchains.titulo", p.ID)
		rs = append(rs, r)
	}
	return rs
}

// Todos roda todas as verificações, na ordem em que fazem sentido.
func Todos(home string, c *config.Config) []Resultado {
	rs := []Resultado{Docker(), Compose(), Git(), Instalacao(home, c), Temporal(home, c), UI(c), APIHTTP(c), Prometheus(c), IA(), Worker(c)}
	return append(rs, Toolchains(home, c)...)
}
