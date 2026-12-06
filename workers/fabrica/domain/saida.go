package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// ansi casa sequências de escape de terminal: CSI (cores, cursor), OSC (título, links), troca de
// conjunto de caracteres (ESC ( B) e escapes de um caractere (ESC 7, ESC =).
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()*+][0-9A-Za-z]|\x1b[0-9=>@-Z\\^_]`)

// LimparSaida tira da saída de um comando o que só serve ao terminal, para que a cauda guardada
// e devolvida à IA carregue mais conteúdo útil no mesmo espaço:
//   - códigos ANSI;
//   - linhas reescritas com \r (barras de progresso): fica o último trecho não vazio;
//   - linhas iguais consecutivas, que viram uma só com a contagem (dentro da janela guardada,
//     então a contagem pode ser menor que o total que o comando escreveu).
func LimparSaida(s string) string {
	s = ansi.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	linhas := strings.Split(s, "\n")
	out := make([]string, 0, len(linhas))
	anterior, repeticoes := "", 0
	fechar := func() {
		if repeticoes > 1 {
			out[len(out)-1] += " (repeated " + strconv.Itoa(repeticoes) + " times)"
		}
	}
	for i, l := range linhas {
		if strings.Contains(l, "\r") {
			l = ultimoTrecho(l)
		}
		if i > 0 && l == anterior && l != "" {
			repeticoes++
			continue
		}
		fechar()
		out = append(out, l)
		anterior, repeticoes = l, 1
	}
	fechar()
	return strings.Join(out, "\n")
}

// ultimoTrecho devolve o último trecho não vazio de uma linha reescrita com \r.
func ultimoTrecho(l string) string {
	trechos := strings.Split(l, "\r")
	for i := len(trechos) - 1; i >= 0; i-- {
		if strings.TrimSpace(trechos[i]) != "" {
			return trechos[i]
		}
	}
	return ""
}
