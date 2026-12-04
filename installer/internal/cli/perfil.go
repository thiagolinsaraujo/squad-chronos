package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/i18n"
	"squad-chronos/comum/perfil"
	"squad-chronos/installer/internal/bmad"
	"squad-chronos/installer/internal/config"
)

func cmdPerfil(args []string) int {
	if len(args) == 0 {
		falha(i18n.T("perfil.uso"))
		return 2
	}
	sub, resto := args[0], args[1:]
	switch sub {
	case "detectar", "detect":
		fs := novoFlagSet("perfil detectar", "<repositório> [--gravar]")
		gravar := fs.Bool("gravar", false, i18n.T("flag.gravar"))
		if ok, cod := parse(fs, resto); !ok {
			return cod
		}
		return perfilDetectar(repoArg(fs.Arg(0)), *gravar)
	case "validar", "validate":
		fs := novoFlagSet("perfil validar", "<repositório>")
		if ok, cod := parse(fs, resto); !ok {
			return cod
		}
		if _, ok := perfilValidar(repoArg(fs.Arg(0))); !ok {
			return 1
		}
		return 0
	}
	falha(i18n.T("perfil.uso"))
	return 2
}

func repoArg(a string) string {
	if a == "" {
		a = "."
	}
	if abs, err := filepath.Abs(a); err == nil {
		return abs
	}
	return a
}

// pacotesPara usa os pacotes fixados no produto (.chronos/ecossistemas) ou, na falta, os da instalação.
func pacotesPara(repo string) ([]ecossistema.Pacote, error) {
	if ps, err := ecossistema.Carregar(perfil.DirPacotes(repo)); err == nil && len(ps) > 0 {
		return ps, nil
	}
	home, err := config.Home()
	if err != nil {
		return nil, err
	}
	ps, err := ecossistema.Carregar(filepath.Join(home, "ecossistemas"))
	if err == nil && len(ps) == 0 {
		err = fmt.Errorf("%s", i18n.T("erro.nao_instalado", home))
	}
	return ps, err
}

func perfilDetectar(repo string, gravar bool) int {
	pacotes, err := pacotesPara(repo)
	if err != nil {
		falha(err.Error())
		return 1
	}
	cands, err := ecossistema.Detectar(repo, pacotes)
	if err != nil {
		falha(err.Error())
		return 1
	}
	sugestao := perfil.Sugerir(repo, cands, pacotes)
	if !gravar {
		fmt.Print(sugestao)
		return 0
	}
	if err := gravarPerfil(repo, sugestao, cands, pacotes); err != nil {
		falha(err.Error())
		return 1
	}
	return 0
}

// gravarPerfil cria .chronos/projeto.yaml (sem sobrescrever) e copia os pacotes usados para .chronos/ecossistemas.
func gravarPerfil(repo, conteudo string, cands []ecossistema.Candidato, pacotes []ecossistema.Pacote) error {
	arq := perfil.Arquivo(repo)
	if _, err := os.Stat(arq); err == nil {
		return fmt.Errorf("%s", i18n.T("perfil.ja_existe", arq))
	}
	if err := os.MkdirAll(filepath.Dir(arq), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(arq, []byte(conteudo), 0o644); err != nil {
		return err
	}
	ok(i18n.T("perfil.gravado", arq))
	home, err := config.Home()
	if err != nil {
		return err
	}
	destino := perfil.DirPacotes(repo)
	if err := os.MkdirAll(destino, 0o755); err != nil {
		return err
	}
	copiados := map[string]bool{}
	for _, c := range cands {
		if copiados[c.Pacote] {
			continue
		}
		b, err := os.ReadFile(filepath.Join(home, "ecossistemas", c.Pacote+".md"))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(destino, c.Pacote+".md"), b, 0o644); err != nil {
			return err
		}
		copiados[c.Pacote] = true
	}
	if len(copiados) > 0 {
		ok(i18n.T("perfil.pacotes_copiados", len(copiados), destino))
	}
	return nil
}

// perfilValidar mostra os problemas e devolve (encontrado, válido).
func perfilValidar(repo string) (bool, bool) {
	p, err := perfil.Carregar(repo)
	if err != nil {
		if os.IsNotExist(err) {
			falha(i18n.T("perfil.ausente", perfil.Arquivo(repo)))
			sutil(i18n.T("perfil.dica_detectar", repo))
			return false, false
		}
		falha(i18n.T("perfil.yaml_invalido", err))
		return true, false
	}
	pacotes, err := pacotesPara(repo)
	if err != nil {
		falha(err.Error())
		return true, false
	}
	problemas := perfil.Validar(repo, p, pacotes)
	for _, pr := range problemas {
		if pr.Erro {
			falha(pr.Mensagem)
		} else {
			aviso(pr.Mensagem)
		}
	}
	if perfil.TemErro(problemas) {
		return true, false
	}
	var comps []string
	for _, c := range p.Componentes {
		comps = append(comps, fmt.Sprintf("%s (%s, %s)", c.ID, c.Ecossistema, c.Arquitetura))
	}
	ok(i18n.T("perfil.valido", p.Projeto, strings.Join(comps, "; ")))
	return true, true
}

func cmdBMAD(args []string) int {
	if len(args) == 0 || (args[0] != "idioma" && args[0] != "language") {
		falha(i18n.T("bmad.uso"))
		return 2
	}
	fs := novoFlagSet("bmad idioma", "<repositório>")
	if ok, cod := parse(fs, args[1:]); !ok {
		return cod
	}
	if !aplicarIdiomaBMAD(repoArg(fs.Arg(0))) {
		return 1
	}
	return 0
}

func aplicarIdiomaBMAD(repo string) bool {
	nome := i18n.NomeParaBMAD(i18n.Atual())
	switch err := bmad.AplicarIdioma(repo, nome); err {
	case nil:
		ok(i18n.T("bmad.aplicado", nome, bmad.Arquivo(repo)))
		return true
	case bmad.ErrSemBMAD:
		falha(i18n.T("bmad.sem_bmad", repo))
	case bmad.ErrCoreExistente:
		falha(i18n.T("bmad.core_existente", bmad.Arquivo(repo), nome))
	default:
		falha(err.Error())
	}
	return false
}
