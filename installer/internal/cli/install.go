package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/i18n"
	"squad-chronos/installer/internal/ambiente"
	"squad-chronos/installer/internal/assets"
	"squad-chronos/installer/internal/config"
	"squad-chronos/installer/internal/doctor"
	"squad-chronos/installer/internal/prompt"
	"squad-chronos/installer/internal/sistema"
)

var (
	paisValido = regexp.MustCompile(`^[A-Z]{2}$`)
	nomeValido = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
)

func cmdInstall(args []string) int {
	fs := novoFlagSet("install", "[--idioma pt-BR|es-419|en] [opções]")
	squad := fs.String("squad", "", i18n.T("flag.squad"))
	pais := fs.String("pais", "", i18n.T("flag.pais"))
	namespace := fs.String("namespace", "", i18n.T("flag.namespace"))
	portaT := fs.Int("porta-temporal", 0, i18n.T("flag.porta_temporal"))
	portaUI := fs.Int("porta-ui", 0, i18n.T("flag.porta_ui"))
	portaHTTP := fs.Int("porta-http", 0, i18n.T("flag.porta_http"))
	portaPainel := fs.Int("porta-painel", 0, i18n.T("flag.porta_painel"))
	portaPrometheus := fs.Int("porta-prometheus", 0, i18n.T("flag.porta_prometheus"))
	observabilidade := fs.Bool("observabilidade", true, i18n.T("flag.observabilidade"))
	ecos := fs.String("ecossistemas", "", i18n.T("flag.ecossistemas"))
	naoInterativo := fs.Bool("nao-interativo", false, i18n.T("flag.nao_interativo"))
	semSubir := fs.Bool("sem-subir", false, i18n.T("flag.sem_subir"))
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	interativo := !*naoInterativo

	home, cfg, err := carregar()
	if err != nil {
		falha(err.Error())
		return 1
	}
	if cfg == nil {
		cfg = config.Padrao()
	}

	// 1. Idioma: vem primeiro para o resto da instalação já sair traduzido.
	if idiomaExplicito == "" && interativo {
		atual := max(slices.Index(i18n.Suportados, i18n.Atual()), 0)
		nomes := make([]string, len(i18n.Suportados))
		for i, id := range i18n.Suportados {
			nomes[i] = i18n.Nome(id)
		}
		escolha := prompt.Menu("Idioma · Idioma · Language", nomes, atual)
		i18n.Definir(i18n.Suportados[escolha])
	}
	cfg.Idioma = i18n.Atual()

	titulo(i18n.T("install.titulo", Versao))
	info(i18n.T("install.destino", home))

	// 2. Pré-requisitos.
	for _, r := range []doctor.Resultado{doctor.Docker(), doctor.Compose()} {
		mostrar(r)
		if r.Status == doctor.Erro {
			return 1
		}
	}

	// 3. Arquivos do ambiente e pacotes de ecossistema.
	if err := assets.Extrair(home); err != nil {
		falha(err.Error())
		return 1
	}
	ok(i18n.T("install.arquivos"))

	// 4. Identificação da squad.
	if !preencher(&cfg.Squad, *squad, interativo, i18n.T("install.squad"), padraoStr(cfg.Squad, "squad"), func(v string) bool { return nomeValido.MatchString(v) }, "install.squad_invalido") {
		return 2
	}
	if !preencher(&cfg.Pais, strings.ToUpper(*pais), interativo, i18n.T("install.pais"), padraoStr(cfg.Pais, i18n.RegiaoDoSistema()), func(v string) bool { return paisValido.MatchString(strings.ToUpper(v)) }, "install.pais_invalido") {
		return 2
	}
	cfg.Pais = strings.ToUpper(cfg.Pais)
	if !preencher(&cfg.Namespace, *namespace, interativo, i18n.T("install.namespace"), cfg.Namespace, func(v string) bool { return nomeValido.MatchString(v) }, "install.namespace_invalido") {
		return 2
	}

	// 5. Portas: as do próprio ambiente em execução não contam como conflito.
	amb := ambiente.Ambiente{Home: home}
	emExecucao := false
	if ss, err := amb.Servicos(); err == nil {
		emExecucao = ambiente.AvaliarEstado(ss).ServicosAtivos > 0
	}
	// Observabilidade (Prometheus, lido pela aba Saúde do painel): a flag explícita vence; senão pergunta.
	if definida(fs, "observabilidade") {
		cfg.Observabilidade = *observabilidade
	} else if interativo {
		cfg.Observabilidade = prompt.Confirmar(i18n.T("install.observabilidade"), cfg.Observabilidade)
	}

	portas := []struct {
		destino *int
		flag    int
		nome    string
		usar    bool
	}{
		{&cfg.PortaTemporal, *portaT, "Temporal", true},
		{&cfg.PortaUI, *portaUI, "Temporal UI", true},
		{&cfg.PortaHTTP, *portaHTTP, "Temporal HTTP API", true},
		{&cfg.PortaPrometheus, *portaPrometheus, "Prometheus", cfg.Observabilidade},
		{&cfg.PortaPainel, *portaPainel, i18n.T("painel.titulo"), true},
	}
	for _, p := range portas {
		if p.flag > 0 {
			*p.destino = p.flag
		}
	}
	if !emExecucao {
		for i, p := range portas {
			if !p.usar {
				continue
			}
			var outras []int
			for j, q := range portas {
				if j != i {
					outras = append(outras, *q.destino)
				}
			}
			if !resolverPorta(p.destino, p.nome, interativo, outras...) {
				return 1
			}
		}
	}

	// 6. Ecossistemas que a squad vai usar.
	pacotes, err := ecossistema.Carregar(filepath.Join(home, "ecossistemas"))
	if err != nil {
		falha(err.Error())
		return 1
	}
	if *ecos != "" {
		escolhidos, desconhecido := idsValidos(pacotes, strings.Split(*ecos, ","))
		if desconhecido != "" {
			falha(i18n.T("install.ecossistema_desconhecido", desconhecido))
			return 2
		}
		cfg.Ecossistemas = escolhidos
	} else if interativo {
		cfg.Ecossistemas = escolherEcossistemas(pacotes, cfg.Ecossistemas)
	}

	// 7. Gravação.
	if err := config.EscreverEnv(home, cfg); err != nil {
		falha(err.Error())
		return 1
	}
	if err := cfg.Salvar(home); err != nil {
		falha(err.Error())
		return 1
	}
	ok(i18n.T("install.config_salva", filepath.Join(home, "config.json")))

	// 8. Subir o Temporal.
	if !*semSubir {
		if !subirEAguardar(home, cfg) {
			return 1
		}
	}

	fmt.Println()
	titulo(i18n.T("install.concluido"))
	info(i18n.T("install.proximo"))
	return 0
}

func padraoStr(atual, alternativo string) string {
	if atual != "" {
		return atual
	}
	return alternativo
}

// preencher aplica a flag, pergunta (modo interativo) ou usa o padrão, validando o valor.
func preencher(destino *string, flagValor string, interativo bool, pergunta, padrao string, valido func(string) bool, chaveErro string) bool {
	switch {
	case flagValor != "":
		*destino = flagValor
	case interativo:
		for {
			v := prompt.Texto(pergunta, padrao)
			if valido(v) {
				*destino = v
				return true
			}
			aviso(i18n.T(chaveErro, v))
			if prompt.Fechado() {
				return false
			}
		}
	default:
		*destino = padrao
	}
	if !valido(*destino) {
		falha(i18n.T(chaveErro, *destino))
		return false
	}
	return true
}

func definida(fs *flag.FlagSet, nome string) bool {
	achou := false
	fs.Visit(func(f *flag.Flag) { achou = achou || f.Name == nome })
	return achou
}

func resolverPorta(porta *int, nome string, interativo bool, evitar ...int) bool {
	if !sistema.PortaOcupada(*porta) && !slices.Contains(evitar, *porta) {
		return true
	}
	livre := sistema.ProximaPortaLivre(*porta, evitar...)
	if livre == 0 {
		falha(i18n.T("install.porta_sem_alternativa", nome, *porta))
		return false
	}
	if interativo && !prompt.Confirmar(i18n.T("install.porta_ocupada_pergunta", nome, *porta, livre), true) {
		falha(i18n.T("install.porta_ocupada_flag", nome, *porta))
		return false
	}
	aviso(i18n.T("install.porta_trocada", nome, *porta, livre))
	*porta = livre
	return true
}

func idsValidos(pacotes []ecossistema.Pacote, ids []string) ([]string, string) {
	var r []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := ecossistema.PorID(pacotes, id); !ok {
			return nil, id
		}
		if !slices.Contains(r, id) {
			r = append(r, id)
		}
	}
	return r, ""
}

func escolherEcossistemas(pacotes []ecossistema.Pacote, atuais []string) []string {
	opcoes, ids := make([]string, len(pacotes)), make([]string, len(pacotes))
	var marcados []int
	for i, p := range pacotes {
		opcoes[i], ids[i] = fmt.Sprintf("%-24s %s", p.ID, p.Nome), p.ID
		if slices.Contains(atuais, p.ID) {
			marcados = append(marcados, i)
		}
	}
	var r []string
	for _, i := range prompt.Multipla(i18n.T("install.ecossistemas"), opcoes, ids, marcados) {
		if !slices.Contains(r, pacotes[i].ID) {
			r = append(r, pacotes[i].ID)
		}
	}
	return r
}

// subirEAguardar sobe o ambiente e espera o setup do namespace e dos search attributes.
func subirEAguardar(home string, cfg *config.Config) bool {
	amb := ambiente.Ambiente{Home: home}
	info(i18n.T("up.subindo"))
	if err := amb.Subir(); err != nil {
		falha(i18n.T("up.falhou", err))
		return false
	}
	fmt.Print(i18n.T("up.aguardando"))
	err := amb.Aguardar(5*time.Minute, func() { fmt.Print(".") })
	fmt.Println()
	if err != nil {
		falha(i18n.T("up.nao_ficou_pronto"))
		sutil(i18n.T("dica.logs_setup"))
		return false
	}
	ok(i18n.T("up.pronto", cfg.PortaTemporal, cfg.Namespace))
	ok(i18n.T("up.ui", doctor.URLUI(cfg)))
	if cfg.Observabilidade {
		ok(i18n.T("up.metricas", doctor.URLMetricas(cfg)))
	}
	info(i18n.T("up.painel"))
	return true
}
