// Package i18n carrega os catálogos de mensagens embutidos e resolve o idioma ativo.
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

//go:embed locales/*.json
var arquivos embed.FS

// Suportados lista os idiomas na ordem em que aparecem nos menus.
var Suportados = []string{"pt-BR", "es-419", "en"}

const fallback = "en"

var (
	catalogos = map[string]map[string]string{}
	atual     = fallback
)

func init() {
	for _, id := range Suportados {
		b, err := arquivos.ReadFile("locales/" + id + ".json")
		if err != nil {
			panic(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			panic(fmt.Sprintf("catálogo %s inválido: %v", id, err))
		}
		catalogos[id] = m
	}
}

// Definir ativa um idioma; aceita formatos como "es", "pt_BR.UTF-8" ou "en-US".
func Definir(valor string) bool {
	if id := Normalizar(valor); id != "" {
		atual = id
		return true
	}
	return false
}

// Atual devolve o identificador do idioma ativo.
func Atual() string { return atual }

// T traduz a chave no idioma ativo, com fallback para inglês e, por último, a própria chave.
func T(chave string, args ...any) string {
	s, ok := catalogos[atual][chave]
	if !ok {
		s, ok = catalogos[fallback][chave]
	}
	if !ok {
		s = chave
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Normalizar converte um locale qualquer para um dos idiomas suportados, ou "".
func Normalizar(valor string) string {
	v := strings.TrimSpace(valor)
	v = strings.SplitN(v, ".", 2)[0]
	v = strings.SplitN(v, "@", 2)[0]
	v = strings.ToLower(strings.ReplaceAll(v, "_", "-"))
	if v == "" {
		return ""
	}
	for _, id := range Suportados {
		if strings.ToLower(id) == v {
			return id
		}
	}
	switch {
	case v == "pt" || strings.HasPrefix(v, "pt-"):
		return "pt-BR"
	case v == "es" || strings.HasPrefix(v, "es-"):
		return "es-419"
	case v == "en" || strings.HasPrefix(v, "en-"):
		return "en"
	}
	return ""
}

// DoSistema lê o idioma das variáveis de locale (LC_ALL, LC_MESSAGES, LANG).
func DoSistema() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if id := Normalizar(os.Getenv(k)); id != "" {
			return id
		}
	}
	return ""
}

// RegiaoDoSistema devolve o código de país do locale (ex.: "BR" em pt_BR.UTF-8), ou "".
func RegiaoDoSistema() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		v := strings.SplitN(os.Getenv(k), ".", 2)[0]
		partes := strings.FieldsFunc(v, func(r rune) bool { return r == '_' || r == '-' })
		if len(partes) >= 2 && len(partes[1]) == 2 {
			return strings.ToUpper(partes[1])
		}
	}
	return ""
}

// Nome devolve o nome do idioma escrito nele mesmo, para os menus.
func Nome(id string) string {
	switch id {
	case "pt-BR":
		return "Português (Brasil)"
	case "es-419":
		return "Español (Latinoamérica)"
	case "en":
		return "English"
	}
	return id
}

// NomeParaBMAD devolve o valor usado em communication_language/document_output_language do BMAD.
func NomeParaBMAD(id string) string {
	switch id {
	case "pt-BR":
		return "Portuguese (Brazil)"
	case "es-419":
		return "Spanish (Latin America)"
	}
	return "English"
}

// Chaves lista as chaves de um catálogo em ordem, para os testes.
func Chaves(id string) []string {
	var ks []string
	for k := range catalogos[id] {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Texto devolve a mensagem crua de um catálogo, sem fallback.
func Texto(id, chave string) (string, bool) {
	s, ok := catalogos[id][chave]
	return s, ok
}
