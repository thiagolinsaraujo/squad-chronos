// Package sistema reúne o acesso ao sistema operacional: processos, portas, HTTP e navegador.
package sistema

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Existe informa se um executável está no PATH.
func Existe(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

// Rodar executa um comando e devolve a saída combinada, sem espaços nas pontas.
func Rodar(nome string, args ...string) (string, error) {
	out, err := exec.Command(nome, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// RodarVisivel executa um comando ligado ao terminal do usuário.
func RodarVisivel(nome string, args ...string) error {
	cmd := exec.Command(nome, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// PortaResponde informa se há algo aceitando conexões na porta local.
func PortaResponde(porta int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", porta), 700*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// PortaOcupada informa se a porta não pode ser usada por um novo serviço.
func PortaOcupada(porta int) bool {
	if PortaResponde(porta) {
		return true
	}
	l, err := net.Listen("tcp", fmt.Sprintf(":%d", porta))
	if err != nil {
		return true
	}
	l.Close()
	return false
}

// ProximaPortaLivre procura a primeira porta livre depois de `porta`; devolve 0 se não achar.
func ProximaPortaLivre(porta int, evitar ...int) int {
	for p := porta + 1; p <= porta+100 && p < 65536; p++ {
		conflita := false
		for _, e := range evitar {
			conflita = conflita || e == p
		}
		if !conflita && !PortaOcupada(p) {
			return p
		}
	}
	return 0
}

// HTTPOK informa se a URL responde com status abaixo de 400.
func HTTPOK(url string) bool {
	cli := http.Client{Timeout: 2 * time.Second}
	resp, err := cli.Get(url)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 400
}

// AbrirNavegador abre a URL no navegador padrão.
func AbrirNavegador(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// Terminal informa se a saída padrão é um terminal (para decidir sobre cores).
func Terminal() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
