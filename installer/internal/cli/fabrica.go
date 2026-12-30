package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"squad-chronos/comum/i18n"
	"squad-chronos/comum/perfil"
	"squad-chronos/installer/internal/config"
	"squad-chronos/installer/internal/doctor"
	"squad-chronos/installer/internal/painel"
)

// cmdFabrica inicia e acompanha os workflows da fábrica pela API HTTP do Temporal (ADR 0006).
func cmdFabrica(args []string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" || args[0] == "ajuda" {
		fmt.Println(i18n.T("fabrica.uso"))
		return 0
	}
	sub, resto := args[0], args[1:]
	_, cfg, instalado := exigirInstalacao()
	if !instalado {
		return 1
	}
	cliente := painel.NovoCliente(cfg.PortaHTTP, cfg.Namespace)
	ctx := context.Background()
	if err := cliente.Saudavel(ctx); err != nil {
		mostrar(doctor.APIHTTP(cfg))
		return 1
	}
	switch sub {
	case "onboarding":
		return fabricaIniciar(ctx, cliente, cfg, sub, resto)
	case "planejar", "plan":
		return fabricaIniciar(ctx, cliente, cfg, "planejar", resto)
	case "sprint":
		return fabricaIniciar(ctx, cliente, cfg, sub, resto)
	case "story":
		return fabricaIniciar(ctx, cliente, cfg, sub, resto)
	case "issue":
		return fabricaIniciar(ctx, cliente, cfg, sub, resto)
	case "operar", "operate":
		return fabricaOperar(ctx, cliente, resto)
	case "estado", "state":
		return fabricaEstado(ctx, cliente, cfg, resto)
	case "decidir", "decide":
		return fabricaDecidir(ctx, cliente, resto)
	case "rotear", "route":
		return fabricaRotear(ctx, cliente, resto)
	case "pendentes", "pending":
		return fabricaPendentes(ctx, cliente)
	}
	falha(i18n.T("erro.comando_desconhecido", "fabrica "+sub))
	fmt.Fprintln(os.Stderr, i18n.T("fabrica.uso"))
	return 2
}

var naoSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(naoSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// separarPosicionais deixa as flags antes dos argumentos posicionais, para aceitar `story <repo> <id> --flag`.
func separarPosicionais(fs *flag.FlagSet, args []string) (flags, posicionais []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			posicionais = append(posicionais, a)
			continue
		}
		flags = append(flags, a)
		nome := strings.TrimLeft(strings.SplitN(a, "=", 2)[0], "-")
		f := fs.Lookup(nome)
		booleana := false
		if f != nil {
			if bf, eh := f.Value.(interface{ IsBoolFlag() bool }); eh {
				booleana = bf.IsBoolFlag()
			}
		}
		if f != nil && !booleana && !strings.Contains(a, "=") && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return flags, posicionais
}

func fabricaIniciar(ctx context.Context, cliente painel.Cliente, cfg *config.Config, sub string, args []string) int {
	usos := map[string]string{
		"onboarding": "onboarding <repo>", "planejar": "planejar <repo> --briefing <texto|@arquivo>",
		"sprint": "sprint <repo>", "story": "story <repo> <id>", "issue": "issue <repo> <n>",
	}
	fs := novoFlagSet("fabrica "+sub, strings.SplitN(usos[sub], " ", 2)[1]+" ["+i18n.T("ajuda.opcoes")+"]")
	projeto := fs.String("projeto", "", i18n.T("fabrica.flag.projeto"))
	impl := fs.String("implementacao", "", i18n.T("fabrica.flag.implementacao"))
	rev := fs.String("revisao", "", i18n.T("fabrica.flag.revisao"))
	plan := fs.String("planejamento", "", i18n.T("fabrica.flag.planejamento"))
	mesma := fs.Bool("mesma-cli", false, i18n.T("fabrica.flag.mesma_cli"))
	integracao := fs.String("integracao", "", i18n.T("fabrica.flag.integracao"))
	pasta := fs.String("pasta-spec", "", i18n.T("fabrica.flag.pasta_spec"))
	spec := fs.String("spec", "", i18n.T("fabrica.flag.spec"))
	sprintArq := fs.String("arquivo-sprint", "", i18n.T("fabrica.flag.arquivo_sprint"))
	limite := fs.Int("limite", 0, i18n.T("fabrica.flag.limite"))
	orcamento := fs.Float64("orcamento", 0, i18n.T("fabrica.flag.orcamento"))
	maximo := fs.Int("max", 0, i18n.T("fabrica.flag.max"))
	briefing := fs.String("briefing", "", i18n.T("fabrica.flag.briefing"))
	ux := fs.Bool("ux", false, i18n.T("fabrica.flag.ux"))
	flags, pos := separarPosicionais(fs, args)
	if ok, cod := parse(fs, flags); !ok {
		return cod
	}
	// Teto em USD por story: zero é sem teto. Negativo, NaN ou infinito é erro de uso.
	if !(*orcamento >= 0) || math.IsInf(*orcamento, 0) {
		falha(i18n.T("fabrica.orcamento_invalido", fmt.Sprint(*orcamento)))
		return 2
	}
	if *orcamento != 0 && sub != "story" && sub != "sprint" {
		falha(i18n.T("fabrica.orcamento_so_story_sprint"))
		return 2
	}
	if len(pos) < 1 || ((sub == "story" || sub == "issue") && len(pos) < 2) {
		fs.Usage()
		return 2
	}
	numero := 0
	if sub == "issue" {
		n, err := strconv.Atoi(strings.TrimPrefix(pos[1], "#"))
		if err != nil || n <= 0 {
			falha(i18n.T("fabrica.issue_invalida", pos[1]))
			return 2
		}
		numero = n
	}
	repo := pos[0]
	// Uma URL Git segue como está: o worker clona. Um caminho local vira absoluto.
	if !strings.Contains(repo, "://") && !strings.HasPrefix(repo, "git@") {
		abs, err := filepath.Abs(repo)
		if err != nil {
			falha(err.Error())
			return 1
		}
		if _, err := os.Stat(abs); err != nil {
			falha(i18n.T("fabrica.repo_inexistente", abs))
			return 1
		}
		repo = abs
		if *projeto == "" {
			if p, err := perfil.Carregar(abs); err == nil && p.Projeto != "" {
				*projeto = p.Projeto
			} else {
				*projeto = slug(filepath.Base(abs))
			}
		}
	}
	if *projeto == "" {
		falha(i18n.T("fabrica.sem_projeto"))
		return 2
	}

	entrada := map[string]any{
		"squad": cfg.Squad, "pais": cfg.Pais, "projeto": *projeto, "repositorio": repo,
		"roteamento": map[string]any{"planejamento": *plan, "implementacao": *impl, "revisao": *rev, "permitirMesmaCli": *mesma},
		"integracao": *integracao,
	}
	atributos := map[string]string{"Squad": cfg.Squad, "Pais": cfg.Pais, "Projeto": *projeto}
	var id, tipo string
	switch sub {
	case "onboarding":
		id, tipo = "onboarding-"+slug(*projeto), painel.WorkflowOnboarding
		atributos["Etapa"] = "onboarding"
	case "planejar":
		texto := *briefing
		if strings.HasPrefix(texto, "@") {
			b, err := os.ReadFile(strings.TrimPrefix(texto, "@"))
			if err != nil {
				falha(err.Error())
				return 1
			}
			texto = string(b)
		}
		if strings.TrimSpace(texto) == "" {
			falha(i18n.T("fabrica.sem_briefing"))
			return 2
		}
		id, tipo = "planejamento-"+slug(*projeto), painel.WorkflowPlanejamento
		entrada["briefing"], entrada["comUx"] = texto, *ux
		atributos["Etapa"] = "analise"
	case "sprint":
		id, tipo = "sprint-"+slug(*projeto), painel.WorkflowSprint
		entrada["pastaSpec"], entrada["arquivoSprint"] = *pasta, *sprintArq
		entrada["limiteIteracoes"], entrada["maximoStories"] = *limite, *maximo
		entrada["orcamentoUsd"] = *orcamento
		atributos["Etapa"] = "implementacao"
	case "story":
		story := pos[1]
		id, tipo = "story-"+slug(*projeto)+"-"+slug(story), painel.WorkflowStory
		entrada["story"], entrada["pastaSpec"], entrada["arquivoSpec"] = story, *pasta, *spec
		entrada["arquivoSprint"], entrada["limiteIteracoes"] = *sprintArq, *limite
		entrada["orcamentoUsd"] = *orcamento
		atributos["Etapa"], atributos["Story"] = "implementacao", story
	}
	if sub == "issue" {
		id, tipo = "issue-"+slug(*projeto)+"-"+strconv.Itoa(numero), painel.WorkflowAnaliseIssue
		entrada["numero"] = numero
		atributos["Etapa"] = "analise"
	}
	if _, err := cliente.IniciarWorkflow(ctx, id, tipo, entrada, atributos); err != nil {
		if errors.Is(err, painel.ErrJaExiste) {
			aviso(i18n.T("fabrica.ja_existe", id))
			return 1
		}
		falha(err.Error())
		return 1
	}
	ok(i18n.T("fabrica.iniciado", tipo, id))
	info(fmt.Sprintf("http://localhost:%d/namespaces/%s/workflows/%s", cfg.PortaUI, cfg.Namespace, id))
	sutil(i18n.T("fabrica.dica_estado", id))
	sutil(i18n.T("fabrica.dica_worker"))
	return 0
}

// fabricaOperar liga ou para o OperacaoWorkflow: avisos no Telegram, backup e análise de logs (ADR 0011).
func fabricaOperar(ctx context.Context, cliente painel.Cliente, args []string) int {
	fs := novoFlagSet("fabrica operar", "["+i18n.T("ajuda.opcoes")+"]")
	intervalo := fs.Int("intervalo", 1, i18n.T("fabrica.flag.intervalo"))
	backup := fs.Int("backup", 24, i18n.T("fabrica.flag.backup"))
	logs := fs.Int("logs", 24, i18n.T("fabrica.flag.logs"))
	manter := fs.Int("manter", 7, i18n.T("fabrica.flag.manter"))
	analise := fs.String("analise", "", i18n.T("fabrica.flag.analise"))
	parar := fs.Bool("parar", false, i18n.T("fabrica.flag.parar"))
	if ok, cod := parse(fs, args); !ok {
		return cod
	}
	if fs.NArg() > 0 || *intervalo < 1 || *backup < 0 || *logs < 0 || *manter < 1 {
		fs.Usage()
		return 2
	}
	if *parar {
		if err := cliente.Cancelar(ctx, painel.IDOperacao); err != nil {
			falha(err.Error())
			return 1
		}
		ok(i18n.T("fabrica.operacao_parada"))
		return 0
	}
	// Na linha de comando, zero desliga; no contrato do workflow, zero é o padrão e negativo desliga.
	desligavel := func(n int) int {
		if n == 0 {
			return -1
		}
		return n
	}
	entrada := map[string]any{
		"intervaloMinutos": *intervalo, "backupHoras": desligavel(*backup), "logsHoras": desligavel(*logs),
		"manterBackups": *manter, "filaAnalise": *analise,
	}
	if _, err := cliente.IniciarWorkflow(ctx, painel.IDOperacao, painel.WorkflowOperacao, entrada, map[string]string{}); err != nil {
		if errors.Is(err, painel.ErrJaExiste) {
			aviso(i18n.T("fabrica.ja_existe", painel.IDOperacao))
			return 1
		}
		falha(err.Error())
		return 1
	}
	ok(i18n.T("fabrica.iniciado", painel.WorkflowOperacao, painel.IDOperacao))
	sutil(i18n.T("fabrica.dica_estado", painel.IDOperacao))
	sutil(i18n.T("fabrica.dica_ops"))
	return 0
}

// estadoFabrica é a resposta da query `estado` (ADR 0006).
type estadoFabrica struct {
	Etapa      string `json:"etapa"`
	Iteracao   int    `json:"iteracao"`
	Limite     int    `json:"limite"`
	Ramo       string `json:"ramo"`
	Worktree   string `json:"worktree"`
	Roteamento struct {
		Planejamento  string `json:"planejamento"`
		Implementacao string `json:"implementacao"`
		Revisao       string `json:"revisao"`
	} `json:"roteamento"`
	Pendencia *struct {
		Motivo   string   `json:"motivo"`
		Detalhe  string   `json:"detalhe"`
		Opcoes   []string `json:"opcoes"`
		Proposta string   `json:"proposta"`
	} `json:"pendencia"`
	Historico []struct {
		Quando  string `json:"quando"`
		Etapa   string `json:"etapa"`
		Resumo  string `json:"resumo"`
		Detalhe string `json:"detalhe"`
	} `json:"historico"`
}

func fabricaEstado(ctx context.Context, cliente painel.Cliente, cfg *config.Config, args []string) int {
	fs := novoFlagSet("fabrica estado", "<workflow-id> [--proposta <arquivo>]")
	proposta := fs.String("proposta", "", i18n.T("fabrica.flag.proposta"))
	flags, pos := separarPosicionais(fs, args)
	if ok, cod := parse(fs, flags); !ok {
		return cod
	}
	if len(pos) != 1 {
		fs.Usage()
		return 2
	}
	var e estadoFabrica
	if err := cliente.Consultar(ctx, pos[0], painel.ConsultaEstado, &e); err != nil {
		falha(err.Error())
		sutil(i18n.T("fabrica.dica_worker"))
		return 1
	}
	titulo(pos[0])
	info(i18n.T("fabrica.estado.etapa", i18n.T("painel.etapa."+e.Etapa)))
	if e.Iteracao > 0 {
		info(i18n.T("fabrica.estado.iteracao", e.Iteracao, e.Limite))
	}
	if e.Ramo != "" {
		info(i18n.T("fabrica.estado.ramo", e.Ramo, e.Worktree))
	}
	if e.Roteamento.Implementacao != "" { // a operação não tem roteamento
		info(i18n.T("fabrica.estado.roteamento", e.Roteamento.Implementacao, e.Roteamento.Revisao, e.Roteamento.Planejamento))
	}
	fmt.Println()
	for _, h := range e.Historico {
		linha := fmt.Sprintf("%s  %-18s %s", h.Quando, h.Etapa, i18n.T(h.Resumo))
		if h.Detalhe != "" {
			linha += ": " + i18n.T(strings.SplitN(h.Detalhe, "\n", 2)[0])
		}
		sutil(linha)
	}
	if p := e.Pendencia; p != nil {
		fmt.Println()
		aviso(i18n.T("fabrica.estado.pendencia", i18n.T(p.Motivo)))
		if strings.TrimSpace(p.Detalhe) != "" {
			fmt.Println(p.Detalhe)
		}
		if p.Proposta != "" {
			if *proposta != "" {
				if err := os.WriteFile(*proposta, []byte(p.Proposta), 0o644); err != nil {
					falha(err.Error())
					return 1
				}
				ok(i18n.T("fabrica.estado.proposta_gravada", *proposta))
			} else {
				fmt.Println(cor("2", p.Proposta))
			}
		}
		info(i18n.T("fabrica.estado.como_decidir", pos[0], strings.Join(p.Opcoes, "|")))
	}
	return 0
}

func fabricaDecidir(ctx context.Context, cliente painel.Cliente, args []string) int {
	fs := novoFlagSet("fabrica decidir", "<workflow-id> <aprovar|retomar|devolver> [-m <texto>] [--arquivo <caminho>]")
	comentario := fs.String("m", "", i18n.T("fabrica.flag.comentario"))
	arquivo := fs.String("arquivo", "", i18n.T("fabrica.flag.arquivo"))
	flags, pos := separarPosicionais(fs, args)
	if ok, cod := parse(fs, flags); !ok {
		return cod
	}
	if len(pos) != 2 {
		fs.Usage()
		return 2
	}
	acao := map[string]string{
		"aprovar": "aprovar", "approve": "aprovar", "aprobar": "aprovar",
		"retomar": "retomar", "resume": "retomar", "reanudar": "retomar",
		"devolver": "devolver", "return": "devolver",
	}[strings.ToLower(pos[1])]
	if acao == "" {
		falha(i18n.T("fabrica.acao_invalida", pos[1]))
		return 2
	}
	decisao := map[string]string{"acao": acao, "comentario": *comentario, "autor": os.Getenv("USER")}
	if *arquivo != "" {
		b, err := os.ReadFile(*arquivo)
		if err != nil {
			falha(err.Error())
			return 1
		}
		decisao["conteudo"] = string(b)
	}
	// A pendência é conferida antes: um signal fora de hora seria descartado pelo workflow sem aviso.
	var e estadoFabrica
	if err := cliente.Consultar(ctx, pos[0], painel.ConsultaEstado, &e); err == nil {
		if e.Pendencia == nil {
			falha(i18n.T("fabrica.sem_pendencia", pos[0]))
			return 1
		}
		aceita := false
		for _, o := range e.Pendencia.Opcoes {
			aceita = aceita || o == acao
		}
		if !aceita {
			falha(i18n.T("fabrica.opcao_indisponivel", acao, strings.Join(e.Pendencia.Opcoes, ", ")))
			return 1
		}
	}
	if err := cliente.Sinalizar(ctx, pos[0], painel.SinalDecidir, decisao); err != nil {
		falha(err.Error())
		return 1
	}
	ok(i18n.T("fabrica.decisao_enviada", acao, pos[0]))
	return 0
}

func fabricaRotear(ctx context.Context, cliente painel.Cliente, args []string) int {
	fs := novoFlagSet("fabrica rotear", "<workflow-id> [--implementacao <fila>] [--revisao <fila>] [--planejamento <fila>]")
	impl := fs.String("implementacao", "", i18n.T("fabrica.flag.implementacao"))
	rev := fs.String("revisao", "", i18n.T("fabrica.flag.revisao"))
	plan := fs.String("planejamento", "", i18n.T("fabrica.flag.planejamento"))
	mesma := fs.Bool("mesma-cli", false, i18n.T("fabrica.flag.mesma_cli"))
	flags, pos := separarPosicionais(fs, args)
	if ok, cod := parse(fs, flags); !ok {
		return cod
	}
	if len(pos) != 1 || (*impl == "" && *rev == "" && *plan == "" && !*mesma) {
		fs.Usage()
		return 2
	}
	if err := cliente.Sinalizar(ctx, pos[0], painel.SinalRoteamento,
		map[string]any{"implementacao": *impl, "revisao": *rev, "planejamento": *plan, "permitirMesmaCli": *mesma}); err != nil {
		falha(err.Error())
		return 1
	}
	ok(i18n.T("fabrica.roteamento_enviado", pos[0]))
	return 0
}

func fabricaPendentes(ctx context.Context, cliente painel.Cliente) int {
	es, err := cliente.Listar(ctx, `Etapa = "aguardando-humano" AND ExecutionStatus = "Running"`, 200)
	if err != nil {
		falha(err.Error())
		return 1
	}
	n := 0
	for _, e := range es {
		if e.Demo {
			continue
		}
		n++
		fmt.Printf("%-44s %-28s %s %s\n", e.WorkflowID, e.Tipo, e.Projeto, e.Story)
	}
	if n == 0 {
		ok(i18n.T("fabrica.nada_pendente"))
		return 0
	}
	info(i18n.T("fabrica.dica_estado", "<workflow-id>"))
	return 0
}
