package adapters

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/domain"
)

// limiteCorpoResposta é o que o agente vê de cada resposta, e o que vale para confirmar um achado.
const limiteCorpoResposta = 4000

// clienteLocal só abre conexão com loopback, confere o endereço já resolvido e não segue redirecionamento
// nem proxy: o ataque não sai desta máquina, seja qual for a URL proposta (ADR 0009, item 4).
func clienteLocal(tempo time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, endereco string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(endereco)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return errors.New("destino fora de loopback: " + endereco)
		}
		return nil
	}}
	return &http.Client{
		Timeout:       tempo,
		Transport:     &http.Transport{DialContext: d.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func origem(u *url.URL) string { return strings.ToLower(u.Scheme + "://" + u.Host) }

// Disparar executa as requisições, em ordem, só contra os alvos declarados. Recusa e falha voltam em Erro.
func Disparar(ctx context.Context, alvos []string, reqs []domain.RequisicaoAtaque) []domain.RespostaAtaque {
	permitidos := map[string]bool{}
	for _, a := range alvos {
		if u, err := url.Parse(a); err == nil && perfil.AlvoLocal(a) {
			permitidos[origem(u)] = true
		}
	}
	cliente := clienteLocal(10 * time.Second)
	out := make([]domain.RespostaAtaque, 0, len(reqs))
	for _, r := range reqs {
		out = append(out, disparar(ctx, cliente, permitidos, r))
	}
	return out
}

func disparar(ctx context.Context, cliente *http.Client, permitidos map[string]bool, r domain.RequisicaoAtaque) domain.RespostaAtaque {
	out := domain.RespostaAtaque{ID: r.ID}
	u, err := url.Parse(r.URL)
	if err != nil || !permitidos[origem(u)] {
		out.Erro = "refused: the URL is not on a declared target"
		return out
	}
	metodo := strings.ToUpper(strings.TrimSpace(r.Metodo))
	if metodo == "" {
		metodo = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, metodo, r.URL, strings.NewReader(r.Corpo))
	if err != nil {
		out.Erro = err.Error()
		return out
	}
	for _, c := range r.Cabecalhos {
		k, v, ok := strings.Cut(c, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || k == "" {
			continue
		}
		if strings.EqualFold(k, "Host") {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	inicio := time.Now()
	resp, err := cliente.Do(req)
	out.DuracaoMs = time.Since(inicio).Milliseconds()
	if err != nil {
		out.Erro = err.Error()
		return out
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, limiteCorpoResposta))
	out.Status, out.Corpo = resp.StatusCode, strings.ToValidUTF8(string(b), "?")
	for _, k := range []string{"Content-Type", "Location", "Set-Cookie", "Www-Authenticate", "Access-Control-Allow-Origin", "Server", "X-Powered-By"} {
		if v := resp.Header.Values(k); len(v) > 0 {
			out.Cabecalhos = append(out.Cabecalhos, k+": "+domain.Cauda(strings.Join(v, "; "), 500))
		}
	}
	return out
}

// EsperarAlvos espera cada alvo responder a uma requisição HTTP, com qualquer status.
func EsperarAlvos(ctx context.Context, alvos []string, prazo time.Duration, pulso func()) error {
	ctx, cancelar := context.WithTimeout(ctx, prazo)
	defer cancelar()
	cliente := clienteLocal(3 * time.Second)
	for _, a := range alvos {
		for {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, a, nil)
			if err != nil {
				return err
			}
			resp, err := cliente.Do(req)
			if err == nil {
				resp.Body.Close()
				break
			}
			pulso()
			select {
			case <-ctx.Done():
				return errors.New("o alvo " + a + " não respondeu: " + err.Error())
			case <-time.After(time.Second):
			}
		}
	}
	return nil
}
