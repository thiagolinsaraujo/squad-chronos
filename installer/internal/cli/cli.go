// Package cli implementa os comandos do chronos.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"squad-chronos/comum/i18n"
	"squad-chronos/installer/internal/config"
	"squad-chronos/installer/internal/doctor"
	"squad-chronos/installer/internal/sistema"
)

// Versao é definida no build (-ldflags "-X squad-chronos/installer/internal/cli.Versao=...").
var Versao = "dev"

// idiomaExplicito guarda o --idioma da linha de comando ou CHRONOS_IDIOMA, se houver.
var idiomaExplicito string

type comando struct {
	nomes []string
	ajuda string // chave i18n
	rodar func(args []string) int
}

func comandos() []comando {
	return []comando{
		{[]string{"install", "instalar"}, "ajuda.install", cmdInstall},
		{[]string{"guia", "guide"}, "ajuda.guia", cmdGuia},
		{[]string{"doctor"}, "ajuda.doctor", cmdDoctor},
		{[]string{"painel", "dashboard"}, "ajuda.painel", cmdPainel},
		{[]string{"up", "subir"}, "ajuda.up", cmdUp},
		{[]string{"down", "parar"}, "ajuda.down", cmdDown},
		{[]string{"status"}, "ajuda.status", cmdStatus},
		{[]string{"logs"}, "ajuda.logs", cmdLogs},
		{[]string{"fabrica", "factory"}, "ajuda.fabrica", cmdFabrica},
		{[]string{"perfil", "profile"}, "ajuda.perfil", cmdPerfil},
		{[]string{"bmad"}, "ajuda.bmad", cmdBMAD},
		{[]string{"versao", "version"}, "ajuda.versao", cmdVersao},
	}
}

// Executar interpreta os argumentos e devolve o código de saída.
func Executar(args []string) int {
	args = definirIdioma(args)
	if len(args) == 0 || args[0] == "help" || args[0] == "ajuda" || args[0] == "-h" || args[0] == "--help" {
		ajuda(os.Stdout)
		return 0
	}
	if args[0] == "--version" {
		return cmdVersao(nil)
	}
	for _, c := range comandos() {
		for _, n := range c.nomes {
			if n == args[0] {
				return c.rodar(args[1:])
			}
		}
	}
	falha(i18n.T("erro.comando_desconhecido", args[0]))
	ajuda(os.Stderr)
	return 2
}

// definirIdioma aplica --idioma, CHRONOS_IDIOMA, a configuração salva e o locale, nessa ordem, e remove a flag dos argumentos.
func definirIdioma(args []string) []string {
	var resto []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case strings.HasPrefix(a, "--idioma="):
			idiomaExplicito = strings.TrimPrefix(a, "--idioma=")
		case a == "--idioma" && i+1 < len(args):
			idiomaExplicito = args[i+1]
			i++
		default:
			resto = append(resto, a)
		}
	}
	if idiomaExplicito == "" {
		idiomaExplicito = os.Getenv("CHRONOS_IDIOMA")
	}
	if idiomaExplicito != "" {
		if !i18n.Definir(idiomaExplicito) {
			i18n.Definir(i18n.DoSistema())
			aviso(i18n.T("erro.idioma_invalido", idiomaExplicito, strings.Join(i18n.Suportados, ", ")))
			idiomaExplicito = ""
		}
		return resto
	}
	if home, err := config.Home(); err == nil {
		if c, err := config.Carregar(home); err == nil && i18n.Definir(c.Idioma) {
			return resto
		}
	}
	i18n.Definir(i18n.DoSistema())
	return resto
}

func ajuda(w io.Writer) {
	fmt.Fprintf(w, "%s\n\n%s\n", i18n.T("ajuda.titulo"), i18n.T("ajuda.uso"))
	for _, c := range comandos() {
		fmt.Fprintf(w, "  %-10s %s\n", c.nomes[0], i18n.T(c.ajuda))
	}
	fmt.Fprintf(w, "\n%s\n", i18n.T("ajuda.globais"))
}

func cmdVersao(_ []string) int {
	fmt.Println("chronos", Versao)
	return 0
}

// novoFlagSet cria um FlagSet com mensagem de uso traduzida.
func novoFlagSet(nome, uso string) *flag.FlagSet {
	fs := flag.NewFlagSet(nome, flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "%s\n\n%s\n", i18n.T("ajuda.uso_comando", "chronos "+nome+" "+uso), i18n.T("ajuda.opcoes"))
		fs.PrintDefaults()
	}
	return fs
}

func parse(fs *flag.FlagSet, args []string) (ok bool, codigo int) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return false, 0
		}
		return false, 2
	}
	return true, 0
}

// carregar devolve CHRONOS_HOME e a configuração; cfg é nil se não houver instalação.
func carregar() (string, *config.Config, error) {
	home, err := config.Home()
	if err != nil {
		return "", nil, err
	}
	c, err := config.Carregar(home)
	if err != nil {
		if os.IsNotExist(err) {
			return home, nil, nil
		}
		return home, nil, err
	}
	return home, c, nil
}

// exigirInstalacao carrega a configuração ou explica como instalar.
func exigirInstalacao() (string, *config.Config, bool) {
	home, c, err := carregar()
	if err != nil {
		falha(err.Error())
		return "", nil, false
	}
	if c == nil {
		falha(i18n.T("erro.nao_instalado", home))
		return "", nil, false
	}
	return home, c, true
}

// --- saída ---

var cores = sistema.Terminal() && os.Getenv("NO_COLOR") == ""

func cor(codigo, s string) string {
	if !cores {
		return s
	}
	return "\033[" + codigo + "m" + s + "\033[0m"
}

func titulo(s string) { fmt.Println(cor("1", s)) }
func ok(s string)     { fmt.Println(cor("32", "✔"), s) }
func aviso(s string)  { fmt.Fprintln(os.Stderr, cor("33", "⚠"), s) }
func falha(s string)  { fmt.Fprintln(os.Stderr, cor("31", "✖"), s) }
func info(s string)   { fmt.Println(cor("36", "›"), s) }
func sutil(s string)  { fmt.Println(cor("2", "  "+s)) }

func mostrar(r doctor.Resultado) {
	linha := r.Titulo
	if r.Detalhe != "" {
		linha += ": " + r.Detalhe
	}
	switch r.Status {
	case doctor.OK:
		fmt.Println(cor("32", "✔"), linha)
	case doctor.Aviso:
		fmt.Println(cor("33", "⚠"), linha)
	default:
		fmt.Println(cor("31", "✖"), linha)
	}
	if r.Dica != "" {
		sutil(r.Dica)
	}
}
