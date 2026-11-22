// Package prompt faz perguntas no terminal usando só a entrada padrão (funciona em qualquer SO e em pipes).
package prompt

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"squad-chronos/comum/i18n"
)

var (
	leitor  = bufio.NewReader(os.Stdin)
	fechado bool
)

// Fechado informa se a entrada padrão terminou (EOF); quem pergunta em laço deve parar.
func Fechado() bool { return fechado }

func linha() (string, bool) {
	s, err := leitor.ReadString('\n')
	if err == io.EOF && s == "" {
		fechado = true
		fmt.Println()
		return "", false
	}
	return strings.TrimSpace(s), true
}

// Menu mostra opções numeradas e devolve o índice escolhido (padrao se Enter ou EOF).
func Menu(titulo string, opcoes []string, padrao int) int {
	fmt.Println(titulo)
	for i, o := range opcoes {
		fmt.Printf("  %d) %s\n", i+1, o)
	}
	for {
		fmt.Printf(i18n.T("prompt.escolha"), padrao+1)
		s, ok := linha()
		if !ok || s == "" {
			return padrao
		}
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(opcoes) {
			return n - 1
		}
		fmt.Println(i18n.T("prompt.invalido"))
	}
}

var (
	sim = map[string]bool{"s": true, "sim": true, "si": true, "sí": true, "y": true, "yes": true}
	nao = map[string]bool{"n": true, "nao": true, "não": true, "no": true}
)

// Confirmar faz uma pergunta de sim/não em qualquer um dos idiomas suportados.
func Confirmar(pergunta string, padrao bool) bool {
	dica := i18n.T("prompt.sn")
	if padrao {
		dica = i18n.T("prompt.SN")
	}
	for {
		fmt.Printf("%s %s ", pergunta, dica)
		s, ok := linha()
		if !ok || s == "" {
			return padrao
		}
		s = strings.ToLower(s)
		if sim[s] {
			return true
		}
		if nao[s] {
			return false
		}
		fmt.Println(i18n.T("prompt.invalido"))
	}
}

// Texto pede um valor livre, com valor padrão.
func Texto(pergunta, padrao string) string {
	if padrao != "" {
		fmt.Printf("%s [%s]: ", pergunta, padrao)
	} else {
		fmt.Printf("%s: ", pergunta)
	}
	s, ok := linha()
	if !ok || s == "" {
		return padrao
	}
	return s
}

// Multipla pede uma lista de números (ou chaves) separados por vírgula; Enter mantém os marcados.
func Multipla(titulo string, opcoes, chaves []string, marcados []int) []int {
	fmt.Println(titulo)
	marca := map[int]bool{}
	for _, m := range marcados {
		marca[m] = true
	}
	for i, o := range opcoes {
		x := " "
		if marca[i] {
			x = "x"
		}
		fmt.Printf("  [%s] %2d) %s\n", x, i+1, o)
	}
	for {
		fmt.Print(i18n.T("prompt.multipla"))
		s, ok := linha()
		if !ok || s == "" {
			return marcados
		}
		var escolhidos []int
		valido := true
		for _, parte := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
			n, err := strconv.Atoi(parte)
			if err != nil {
				n = slices.Index(chaves, strings.ToLower(parte)) + 1
			}
			if n < 1 || n > len(opcoes) {
				valido = false
				break
			}
			escolhidos = append(escolhidos, n-1)
		}
		if valido {
			return escolhidos
		}
		fmt.Println(i18n.T("prompt.invalido"))
	}
}
