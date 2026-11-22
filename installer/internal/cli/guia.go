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
	"squad-chronos/installer/internal/doctor"
	"squad-chronos/installer/internal/prompt"
	"squad-chronos/installer/internal/sistema"
)

// passo do guia: verificar diz se está feito; acao (se houver) é segura para rodar daqui; senão o guia mostra instruções.
type passo struct {
	id         string
	verificar  func(home string, c *config.Config) doctor.Resultado
	acao       func(home string, c *config.Config)
	instrucoes func(c *config.Config) []string
}

func passosDoGuia() []passo {
	return []passo{
		{
			id: "docker",
			verificar: func(string, *config.Config) doctor.Resultado {
				if r := doctor.Docker(); r.Status != doctor.OK {
					return r
				}
				return doctor.Compose()
			},
			instrucoes: func(*config.Config) []string {
				return []string{i18n.T("guia.docker.instr1"), i18n.T("guia.docker.instr2")}
			},
		},
		{
			id:        "instalacao",
			verificar: func(h string, c *config.Config) doctor.Resultado { return doctor.Instalacao(h, c) },
			acao:      func(string, *config.Config) { cmdInstall(nil) },
		},
		{
			id:        "temporal",
			verificar: func(h string, c *config.Config) doctor.Resultado { return doctor.Temporal(h, c) },
			acao:      func(h string, c *config.Config) { subirEAguardar(h, c) },
		},
		{
			id:        "ui",
			verificar: func(_ string, c *config.Config) doctor.Resultado { return doctor.UI(c) },
			acao:      func(h string, c *config.Config) { subirEAguardar(h, c) },
		},
		{
			id: "observabilidade",
			verificar: func(_ string, c *config.Config) doctor.Resultado {
				if r := doctor.APIHTTP(c); r.Status != doctor.OK {
					return r
				}
				return doctor.Prometheus(c)
			},
			acao: func(h string, c *config.Config) { subirEAguardar(h, c) },
		},
		{
			id:        "ia",
			verificar: func(string, *config.Config) doctor.Resultado { return doctor.IA() },
			instrucoes: func(*config.Config) []string {
				return []string{
					i18n.T("guia.ia.instr1"),
					"  Claude Code: npm install -g @anthropic-ai/claude-code   (https://docs.claude.com/en/docs/claude-code/setup)",
					"  Codex CLI:   npm install -g @openai/codex",
					"  Gemini CLI:  npm install -g @google/gemini-cli",
					i18n.T("guia.ia.instr2"),
				}
			},
		},
		{id: "ecossistemas", verificar: verificarEcossistemas, acao: acaoEcossistemas},
		{id: "produto", verificar: verificarProduto, acao: acaoProduto},
		{id: "bmad", verificar: verificarBMAD, acao: func(_ string, c *config.Config) { aplicarIdiomaBMAD(c.Produto) }},
		{
			id:        "worker",
			verificar: func(_ string, c *config.Config) doctor.Resultado { return doctor.Worker(c) },
			instrucoes: func(*config.Config) []string {
				return []string{i18n.T("guia.worker.instr1"), i18n.T("guia.worker.instr2")}
			},
		},
	}
}

func cmdGuia(args []string) int {
	fs := novoFlagSet("guia", "")
	recomecar := fs.Bool("recomecar", false, i18n.T("flag.recomecar"))
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	passos := passosDoGuia()
	puladosSessao := map[string]bool{}

	if home, c, err := carregar(); err == nil && c != nil && *recomecar {
		c.GuiaPulados = nil
		c.Salvar(home)
	}

	titulo(i18n.T("guia.titulo"))
	sutil(i18n.T("guia.intro"))
	for {
		home, cfg, err := carregar()
		if err != nil {
			falha(err.Error())
			return 1
		}
		// O idioma escolhido no install vale a partir do passo seguinte.
		if cfg != nil && idiomaExplicito == "" {
			i18n.Definir(cfg.Idioma)
		}

		indice, res := -1, doctor.Resultado{}
		for i, p := range passos {
			if puladosSessao[p.id] || (cfg != nil && cfg.Pulou(p.id)) {
				continue
			}
			if r := p.verificar(home, cfg); r.Status != doctor.OK {
				indice, res = i, r
				break
			}
		}
		if indice < 0 {
			concluirGuia(cfg)
			return 0
		}
		p := passos[indice]

		fmt.Println()
		titulo(i18n.T("guia.passo", indice+1, len(passos), i18n.T("guia."+p.id+".titulo")))
		sutil(i18n.T("guia." + p.id + ".porque"))
		mostrar(res)
		if p.instrucoes != nil {
			for _, l := range p.instrucoes(cfg) {
				fmt.Println("  " + l)
			}
		}

		var opcoes []string
		var acoes []string
		if p.acao != nil {
			opcoes, acoes = append(opcoes, i18n.T("guia.op.executar")), append(acoes, "executar")
		}
		opcoes, acoes = append(opcoes, i18n.T("guia.op.verificar"), i18n.T("guia.op.pular"), i18n.T("guia.op.sair")), append(acoes, "verificar", "pular", "sair")
		escolha := acoes[prompt.Menu(i18n.T("guia.o_que_fazer"), opcoes, 0)]
		if prompt.Fechado() {
			return 1
		}
		switch escolha {
		case "executar":
			p.acao(home, cfg)
		case "pular":
			puladosSessao[p.id] = true
			if cfg != nil && !cfg.Pulou(p.id) {
				cfg.GuiaPulados = append(cfg.GuiaPulados, p.id)
				cfg.Salvar(home)
			}
			aviso(i18n.T("guia.pulado"))
		case "sair":
			info(i18n.T("guia.ate_logo"))
			return 0
		}
	}
}

func concluirGuia(cfg *config.Config) {
	fmt.Println()
	titulo(i18n.T("guia.concluido"))
	if cfg != nil && len(cfg.GuiaPulados) > 0 {
		var titulos []string
		for _, id := range cfg.GuiaPulados {
			titulos = append(titulos, i18n.T("guia."+id+".titulo"))
		}
		aviso(i18n.T("guia.com_pulados", strings.Join(titulos, ", ")))
	}
	if cfg != nil {
		info(i18n.T("guia.final.ui", doctor.URLUI(cfg)))
		info(i18n.T("guia.final.painel"))
		info(i18n.T("guia.final.fabrica"))
		if cfg.Observabilidade {
			info(i18n.T("guia.final.metricas", doctor.URLMetricas(cfg)))
		}
		if cfg.Produto != "" {
			info(i18n.T("guia.final.produto", cfg.Produto))
		}
	}
	info(i18n.T("guia.final.docs"))
	if cfg != nil && prompt.Confirmar(i18n.T("guia.abrir_ui"), false) {
		if err := sistema.AbrirNavegador(doctor.URLUI(cfg)); err != nil {
			aviso(err.Error())
		}
	}
}

func verificarEcossistemas(home string, c *config.Config) doctor.Resultado {
	r := doctor.Resultado{ID: "ecossistemas", Titulo: i18n.T("guia.ecossistemas.titulo")}
	if c == nil || len(c.Ecossistemas) == 0 {
		r.Status, r.Detalhe = doctor.Aviso, i18n.T("doctor.toolchains.nenhum")
		return r
	}
	var pendentes []string
	for _, t := range doctor.Toolchains(home, c) {
		// Aviso com dica = requisito faltando; aviso sem dica = só verificação manual.
		if t.Status == doctor.Erro || (t.Status == doctor.Aviso && t.Dica != "") {
			pendentes = append(pendentes, t.Titulo+": "+t.Detalhe)
		}
	}
	if len(pendentes) > 0 {
		r.Status, r.Detalhe, r.Dica = doctor.Aviso, strings.Join(pendentes, " | "), i18n.T("doctor.toolchains.dica")
		return r
	}
	r.Status, r.Detalhe = doctor.OK, strings.Join(c.Ecossistemas, ", ")
	return r
}

func acaoEcossistemas(home string, c *config.Config) {
	if c == nil {
		return
	}
	pacotes, err := ecossistema.Carregar(filepath.Join(home, "ecossistemas"))
	if err != nil {
		falha(err.Error())
		return
	}
	c.Ecossistemas = escolherEcossistemas(pacotes, c.Ecossistemas)
	if err := c.Salvar(home); err != nil {
		falha(err.Error())
		return
	}
	for _, r := range doctor.Toolchains(home, c) {
		mostrar(r)
	}
}

func verificarProduto(_ string, c *config.Config) doctor.Resultado {
	r := doctor.Resultado{ID: "produto", Titulo: i18n.T("guia.produto.titulo")}
	if c == nil || c.Produto == "" {
		r.Status, r.Detalhe = doctor.Aviso, i18n.T("guia.produto.nenhum")
		return r
	}
	p, err := perfil.Carregar(c.Produto)
	if err != nil {
		r.Status, r.Detalhe = doctor.Aviso, i18n.T("perfil.ausente", perfil.Arquivo(c.Produto))
		return r
	}
	pacotes, err := pacotesPara(c.Produto)
	if err != nil {
		r.Status, r.Detalhe = doctor.Erro, err.Error()
		return r
	}
	if ps := perfil.Validar(c.Produto, p, pacotes); perfil.TemErro(ps) {
		r.Status, r.Detalhe, r.Dica = doctor.Aviso, i18n.T("guia.produto.invalido", perfil.Arquivo(c.Produto)), i18n.T("guia.produto.dica_validar", c.Produto)
		return r
	}
	r.Status, r.Detalhe = doctor.OK, i18n.T("guia.produto.ok", p.Projeto, c.Produto)
	return r
}

func acaoProduto(home string, c *config.Config) {
	if c == nil {
		return
	}
	padrao := c.Produto
	if padrao == "" {
		padrao, _ = os.Getwd()
	}
	repo := repoArg(prompt.Texto(i18n.T("guia.produto.caminho"), padrao))
	if fi, err := os.Stat(repo); err != nil || !fi.IsDir() {
		falha(i18n.T("guia.produto.nao_e_pasta", repo))
		return
	}
	c.Produto = repo
	if err := c.Salvar(home); err != nil {
		falha(err.Error())
		return
	}
	if _, err := os.Stat(perfil.Arquivo(repo)); os.IsNotExist(err) {
		pacotes, err := pacotesPara(repo)
		if err != nil {
			falha(err.Error())
			return
		}
		cands, err := ecossistema.Detectar(repo, pacotes)
		if err != nil {
			falha(err.Error())
			return
		}
		sugestao := perfil.Sugerir(repo, cands, pacotes)
		info(i18n.T("guia.produto.sugestao"))
		fmt.Println(sutilBloco(sugestao))
		if !prompt.Confirmar(i18n.T("guia.produto.gravar", perfil.Arquivo(repo)), true) {
			return
		}
		if err := gravarPerfil(repo, sugestao, cands, pacotes); err != nil {
			falha(err.Error())
			return
		}
		info(i18n.T("guia.produto.revise", perfil.Arquivo(repo)))
	}
	perfilValidar(repo)
}

func sutilBloco(s string) string {
	linhas := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range linhas {
		linhas[i] = cor("2", "    "+l)
	}
	return strings.Join(linhas, "\n")
}

func verificarBMAD(_ string, c *config.Config) doctor.Resultado {
	r := doctor.Resultado{ID: "bmad", Titulo: i18n.T("guia.bmad.titulo"), Status: doctor.OK}
	if c == nil || c.Produto == "" {
		r.Detalhe = i18n.T("guia.bmad.sem_produto")
		return r
	}
	if !bmad.Instalado(c.Produto) {
		r.Detalhe = i18n.T("guia.bmad.nao_instalado")
		return r
	}
	alvo := i18n.NomeParaBMAD(c.Idioma)
	if atual := bmad.IdiomaAtual(c.Produto); atual != alvo {
		r.Status, r.Detalhe = doctor.Aviso, i18n.T("guia.bmad.diferente", alvo)
		return r
	}
	r.Detalhe = alvo
	return r
}
