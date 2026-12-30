package workflows

import (
	"strconv"
	"strings"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

// Fases internas do StoryWorkflow.
const (
	faseImplementar = iota
	faseVerificar
	faseRevisar
	faseAtacar
	faseIntegrar
	faseFim
)

// Modos de despacho da implementação.
const (
	modoInicial = iota
	modoCorrecao
	modoNovaRevisao
)

// StoryWorkflow leva uma story do backlog ao branch base:
// implementação (bmad-build-auto) → gates do componente → revisão por outra CLI → ataque, se a
// story mexeu em superfície exposta → integração.
//
// Gate vermelho, achado de revisão ou vulnerabilidade confirmada volta para a implementação com o problema como contexto e
// conta no limite de iterações. No limite, e sempre que a IA bloqueia ou falha, o workflow pausa
// em `aguardando-humano` até o signal `decidir`.
func StoryWorkflow(ctx workflow.Context, in domain.EntradaStory) (domain.ResultadoStory, error) {
	res := domain.ResultadoStory{Story: in.Story, Etapa: domain.EtapaFalhou}
	x, err := iniciar(ctx, in.Contexto, in.Story, in.Roteamento)
	if x == nil {
		return res, err
	}
	if err == nil && strings.TrimSpace(in.Story) == "" {
		err = entradaInvalida("story é obrigatória")
	}
	if err == nil {
		err = rodarStory(x, in, &res)
	}
	if err != nil {
		res.Motivo = err.Error()
		x.encerrar("", "", "", err)
		res.Etapa = x.estado.Etapa
		// Sem medirIteracoes: com erro, res.Iteracoes não é preenchido e somaria zero na etapa final.
		return res, err
	}
	codigo := domain.EventoConcluida
	if res.Etapa == domain.EtapaDevolvida {
		codigo = domain.EventoDevolvida
	}
	x.encerrar(res.Etapa, codigo, res.Motivo, nil)
	x.medirIteracoes(res.Etapa, res.Iteracoes)
	return res, nil
}

func rodarStory(x *execucao, in domain.EntradaStory, res *domain.ResultadoStory) error {
	x.etapa(domain.EtapaImplementacao, domain.EventoIniciada, in.Story)

	var perfil domain.ResumoPerfil
	if err := x.chamar(opCurta, x.estado.Roteamento.Implementacao, domain.AtividadeCarregarPerfil,
		domain.EntradaRepositorio{Repositorio: in.Repositorio, Projeto: in.Projeto}, &perfil); err != nil {
		return err
	}
	// O ambiente vem do pacote de ecossistema, pelo perfil: o workflow não olha linguagem (ADR 0004).
	ambiente, err := domain.AmbienteDaStory(perfil.Componentes, in.Componentes)
	if err != nil {
		return entradaInvalida(err.Error())
	}
	limite := in.LimiteIteracoes
	if limite <= 0 {
		limite = perfil.LimiteIteracoes
	}
	x.estado.Limite = limite

	// As filas são relidas a cada passo: o signal alterarRoteamento vale do próximo passo em diante.
	filaImpl := func() string { return domain.Fila(x.estado.Roteamento.Implementacao, ambiente) }
	filaRev := func() string { return domain.Fila(x.estado.Roteamento.Revisao, ambiente) }

	t := &trabalho{x: x, contexto: in.Contexto, ramo: domain.RamoDaStory(in.Story), base: perfil.BranchBase, integracao: in.Integracao}
	res.Ramo = t.ramo

	var (
		fase        = faseImplementar
		modo        = modoInicial
		iteracao    = 0
		limiteAtual = limite
		problema    string // saída dos gates ou achados da revisão, para a correção
		orientacao  string // instrução da pessoa que retomou a story
		arquivoSpec = in.ArquivoSpec
		novaRevisao bool
		revisada    bool
		verificada  bool // a primeira verificação já aconteceu (métrica de primeira passada)
		adiados     []domain.ItemAdiado
		gasto       float64           // custo em USD das execuções de CLI da story (só as que informam custo)
		teto        = in.OrcamentoUSD // zero ou negativo: sem teto
		correcoes   = 0               // correções pedidas pelo ataque, até LimiteCorrecoesSeguranca
		vulneravel  bool              // há vulnerabilidade confirmada que nenhum ataque posterior deu por resolvida
	)
	devolver := func(motivo string) error {
		res.Etapa, res.Motivo, res.Iteracoes, res.Adiados = domain.EtapaDevolvida, motivo, iteracao, adiados
		return nil
	}
	// escalar pausa para decisão humana e garante ao menos mais uma iteração quando a pessoa retoma.
	escalar := func(motivo, detalhe string, opcoes ...string) (domain.Decisao, error) {
		d, err := x.aguardar(domain.Pendencia{Motivo: motivo, Detalhe: detalhe, Opcoes: opcoes})
		if err == nil && d.Acao == domain.AcaoRetomar {
			orientacao = d.Comentario
			if limiteAtual <= iteracao {
				limiteAtual = iteracao + limite
			}
		}
		return d, err
	}

	// conferirOrcamento roda antes de cada nova execução de IA. Com o teto atingido, pausa até uma pessoa
	// decidir: `retomar` soma mais um teto inteiro e segue; `devolver` encerra a story (devolveu = true).
	// Sem `aprovar`: integraria código que não passou pelos gates nem pela revisão. Não mexe no limite
	// de iterações. Sem teto (OrcamentoUSD zero), nunca pausa: execuções antigas seguem idênticas no replay.
	conferirOrcamento := func() (devolveu bool, err error) {
		for domain.OrcamentoEsgotado(gasto, teto) {
			d, err := x.aguardar(domain.Pendencia{
				Motivo: domain.MotivoOrcamento, Detalhe: domain.DetalheOrcamento(gasto, teto),
				Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver},
			})
			if err != nil {
				return false, err
			}
			if d.Acao == domain.AcaoDevolver {
				return true, nil
			}
			if d.Comentario != "" {
				orientacao = d.Comentario
			}
			teto += in.OrcamentoUSD
		}
		return false, nil
	}

	for fase != faseFim {
		switch fase {
		case faseImplementar:
			if iteracao >= limiteAtual {
				opcoes := []string{domain.AcaoRetomar, domain.AcaoAprovar, domain.AcaoDevolver}
				if vulneravel { // vulnerabilidade confirmada não se aprova: corrige-se ou devolve-se (ADR 0009)
					opcoes = []string{domain.AcaoRetomar, domain.AcaoDevolver}
				}
				d, err := escalar(domain.MotivoLimite, problema, opcoes...)
				if err != nil {
					return err
				}
				switch d.Acao {
				case domain.AcaoDevolver:
					return devolver(domain.MotivoLimite)
				case domain.AcaoAprovar:
					x.evento(domain.EventoAprovadoPorHumano, d.Autor)
					fase = faseAposRevisao(x.ctx)
					continue
				}
			}
			if devolveu, err := conferirOrcamento(); err != nil {
				return err
			} else if devolveu {
				return devolver(domain.MotivoOrcamento)
			}
			iteracao++
			x.estado.Iteracao, x.estado.Limite = iteracao, limiteAtual
			fila := filaImpl()
			if err := t.preparar(fila); err != nil {
				return err
			}
			entrada := domain.EntradaSkill{Worktree: t.wt.Caminho, Skill: domain.SkillBuildAuto}
			switch modo {
			case modoCorrecao:
				x.etapa(domain.EtapaImplementacao, domain.EventoCorrigindo, fila)
				entrada.Prompt = domain.PromptCorrecao(cli(fila), in, arquivoSpec, problema, orientacao, t.grafoDaStory(fila))
			case modoNovaRevisao:
				x.etapa(domain.EtapaImplementacao, domain.EventoNovaRevisao, fila)
				entrada.Prompt = domain.PromptNovaRevisao(cli(fila), arquivoSpec)
				entrada.SpecEsperado = arquivoSpec
			default:
				x.etapa(domain.EtapaImplementacao, domain.EventoImplementando, fila)
				entrada.Prompt = domain.PromptImplementacao(cli(fila), in, orientacao, t.grafoDaStory(fila))
				entrada.SpecEsperado = domain.SpecEsperado(in)
			}
			var r domain.ResultadoSkill
			errImpl := x.chamar(opIA, fila, domain.AtividadeExecutarSkill, entrada, &r)
			x.medirIA(fila, r, errImpl)
			gasto += domain.CustoDoConsumo(r.Consumo)
			if err := errImpl; err != nil {
				if temporal.IsCanceledError(err) {
					return err
				}
				// A IA não chegou a trabalhar (CLI ausente, sem autenticação, limite de uso): não conta como iteração.
				iteracao--
				d, errD := escalar(domain.MotivoIA, err.Error(), domain.AcaoRetomar, domain.AcaoDevolver)
				if errD != nil {
					return errD
				}
				if d.Acao == domain.AcaoDevolver {
					return devolver(domain.MotivoIA)
				}
				continue
			}
			if _, err := t.publicar(fila, "chronos: story "+in.Story+" (iteração "+strconv.Itoa(iteracao)+")"); err != nil {
				return err
			}
			if r.ArquivoSpec != "" && modo != modoCorrecao {
				arquivoSpec = r.ArquivoSpec
			}
			adiados = juntarAdiados(adiados, in.Story, r.Adiados)
			revisada, orientacao = false, ""
			if r.Status == domain.StatusBloqueado {
				d, err := escalar(domain.MotivoBloqueada, r.Motivo, domain.AcaoRetomar, domain.AcaoDevolver)
				if err != nil {
					return err
				}
				if d.Acao == domain.AcaoDevolver {
					return devolver(r.Motivo)
				}
				// Reabre o spec bloqueado para a próxima execução replanejar a story com a orientação recebida.
				spec := arquivoSpec
				if spec == "" {
					spec = domain.SpecEsperado(in)
				}
				if err := x.chamar(opCurta, fila, domain.AtividadeReabrirStory,
					domain.EntradaStatusStory{Worktree: t.wt.Caminho, ArquivoSpec: spec}, nil); err != nil {
					return err
				}
				if _, err := t.publicar(fila, "chronos: reabre story "+in.Story); err != nil {
					return err
				}
				modo = modoInicial
				continue
			}
			novaRevisao = r.RecomendaNovaRevisao
			fase = faseVerificar

		case faseVerificar:
			fila := filaImpl()
			x.etapa(domain.EtapaVerificacao, domain.EventoVerificando, fila)
			var v domain.SaidaVerificacoes
			if err := x.chamar(opGates, fila, domain.AtividadeExecutarVerificacoes,
				domain.EntradaVerificacoes{Worktree: t.wt.Caminho, Componentes: in.Componentes, CommitBase: t.wt.CommitBase}, &v); err != nil {
				return err
			}
			x.componentes(v.Componentes)
			x.medirVerificacao(v, !verificada)
			verificada = true
			switch {
			case !v.Aprovado:
				x.evento(domain.EventoGatesVermelhos, gatesVermelhos(v))
				problema, modo, fase = contextoGates(x.ctx, v), modoCorrecao, faseImplementar
			case revisada:
				// Reverificação depois de incorporar a base: a revisão já aconteceu.
				x.evento(domain.EventoGatesVerdes, "")
				fase = faseIntegrar
			case novaRevisao && arquivoSpec != "" && iteracao < limiteAtual:
				x.evento(domain.EventoGatesVerdes, "")
				novaRevisao, modo, fase = false, modoNovaRevisao, faseImplementar
			default:
				x.evento(domain.EventoGatesVerdes, "")
				fase = faseRevisar
			}

		case faseRevisar:
			if devolveu, err := conferirOrcamento(); err != nil {
				return err
			} else if devolveu {
				return devolver(domain.MotivoOrcamento)
			}
			fila := filaRev()
			x.etapa(domain.EtapaRevisao, domain.EventoRevisando, fila)
			if err := t.preparar(fila); err != nil {
				return err
			}
			grafo := t.grafoDaStory(fila)
			var r domain.ResultadoSkill
			errRev := x.chamar(opIA, fila, domain.AtividadeExecutarSkill, domain.EntradaSkill{
				Worktree: t.wt.Caminho, Skill: domain.SkillCodeReview,
				Prompt: domain.PromptRevisao(cli(fila), in, arquivoSpec, t.wt.CommitBase, grafo),
			}, &r)
			x.medirIA(fila, r, errRev)
			gasto += domain.CustoDoConsumo(r.Consumo)
			if errRev != nil && temporal.IsCanceledError(errRev) {
				return errRev
			}
			if errRev == nil {
				x.medirAchados(r.Achados) // antes do publicar: uma falha nele não apaga a revisão feita
				// O revisor não deveria alterar nada; se alterou, o commit mantém o worktree limpo para a próxima etapa.
				if _, err := t.publicar(fila, "chronos: revisão da story "+in.Story); err != nil {
					return err
				}
				adiados = juntarAdiados(adiados, in.Story, domain.AdiadosDosAchados(in.Story, r.Achados))
			}
			switch {
			case errRev != nil || r.Status == domain.StatusBloqueado:
				detalhe := r.Motivo
				if errRev != nil {
					detalhe = errRev.Error()
				}
				d, err := escalar(domain.MotivoRevisaoBloqueada, detalhe, domain.AcaoRetomar, domain.AcaoAprovar, domain.AcaoDevolver)
				if err != nil {
					return err
				}
				switch d.Acao {
				case domain.AcaoDevolver:
					return devolver(domain.MotivoRevisaoBloqueada)
				case domain.AcaoAprovar:
					x.evento(domain.EventoAprovadoPorHumano, d.Autor)
					revisada, fase = true, faseAposRevisao(x.ctx)
				}
			case domain.TemAchado(r.Achados, "decision-needed"):
				x.evento(domain.EventoRevisaoMudancas, r.Resumo)
				problema = domain.ContextoAchados(r.Achados, "decision-needed") + "\n\n" + domain.ContextoAchados(r.Achados, "patch")
				d, err := escalar(domain.MotivoDecisaoRevisao, problema, domain.AcaoRetomar, domain.AcaoAprovar, domain.AcaoDevolver)
				if err != nil {
					return err
				}
				switch d.Acao {
				case domain.AcaoDevolver:
					return devolver(domain.MotivoDecisaoRevisao)
				case domain.AcaoAprovar:
					x.evento(domain.EventoAprovadoPorHumano, d.Autor)
					revisada, fase = true, faseAposRevisao(x.ctx)
				default:
					modo, fase = modoCorrecao, faseImplementar
				}
			case domain.TemAchado(r.Achados, "patch"):
				x.evento(domain.EventoRevisaoMudancas, r.Resumo)
				problema, modo, fase = domain.ContextoAchados(r.Achados, "patch"), modoCorrecao, faseImplementar
			default:
				x.evento(domain.EventoRevisaoAprovada, r.Resumo)
				revisada, fase = true, faseAposRevisao(x.ctx)
			}

		case faseAtacar:
			if devolveu, err := conferirOrcamento(); err != nil {
				return err
			} else if devolveu {
				return devolver(domain.MotivoOrcamento)
			}
			// Quem ataca é a CLI da revisão, nunca a que implementou (ADR 0009).
			fila := filaRev()
			if x.estado.Etapa == domain.EtapaAguardandoHumano {
				// Depois de uma decisão, a execução sai logo da lista de pendentes.
				x.etapa(domain.EtapaVerificacao, domain.EventoRetomada)
			}
			at, errAt := x.atacar(t, fila, in.Story)
			gasto += at.custo
			if errAt != nil {
				if temporal.IsCanceledError(errAt) || x.ctx.Err() != nil {
					return errAt
				}
				// Ataque que não terminou não aprova nem reprova: sem `aprovar`, e sem gastar iteração.
				d, err := x.aguardar(domain.Pendencia{Motivo: domain.MotivoAtaqueFalhou, Detalhe: errAt.Error(),
					Opcoes: []string{domain.AcaoRetomar, domain.AcaoDevolver}})
				if err != nil {
					return err
				}
				if d.Acao == domain.AcaoDevolver {
					return devolver(domain.MotivoAtaqueFalhou)
				}
				if d.Comentario != "" {
					// O ambiente pode não subir por causa da própria story: com orientação, volta para a correção.
					problema, orientacao = errAt.Error(), d.Comentario
					modo, fase = modoCorrecao, faseImplementar
				}
				continue
			}
			if at.dispensado {
				// Uma correção que tira o arquivo da superfície também encerra o problema.
				x.evento(domain.EventoAtaqueDispensado, "")
				vulneravel, fase = false, faseIntegrar
				continue
			}
			x.medirVerificacao(gateAtaque(at.componentes, len(at.bloqueios) == 0), false)
			adiados = juntarAdiados(adiados, in.Story, at.adiados)
			if len(at.bloqueios) == 0 {
				x.evento(domain.EventoAtaqueLimpo, "")
				vulneravel, fase = false, faseIntegrar
				continue
			}
			x.evento(domain.EventoAtaqueAchados, titulosDe(at.bloqueios))
			vulneravel, problema = true, domain.ContextoVulnerabilidades(at.bloqueios, at.feitas)
			if correcoes >= domain.LimiteCorrecoesSeguranca {
				d, err := escalar(domain.MotivoAtaque, problema, domain.AcaoRetomar, domain.AcaoDevolver)
				if err != nil {
					return err
				}
				if d.Acao == domain.AcaoDevolver {
					return devolver(domain.MotivoAtaque)
				}
				correcoes = domain.LimiteCorrecoesSeguranca - 1 // `retomar` concede uma correção (ADR 0008)
			}
			correcoes++
			modo, fase = modoCorrecao, faseImplementar

		case faseIntegrar:
			fila := filaImpl()
			x.etapa(domain.EtapaIntegracao, domain.EventoIntegrando, fila)
			if err := t.preparar(fila); err != nil {
				return err
			}
			if err := x.chamar(opCurta, fila, domain.AtividadeAtualizarStatusStory, domain.EntradaStatusStory{
				Worktree: t.wt.Caminho, ArquivoSprint: in.ArquivoSprint, Chave: in.Story, Status: "done",
			}, nil); err != nil {
				return err
			}
			if err := x.chamar(opCurta, fila, domain.AtividadeRegistrarAdiados,
				domain.EntradaAdiados{Worktree: t.wt.Caminho, Story: in.Story, Itens: adiados}, nil); err != nil {
				return err
			}
			if _, err := t.publicar(fila, "chronos: conclui story "+in.Story); err != nil {
				return err
			}
			titulo := "Story " + in.Story
			if in.Titulo != "" {
				titulo += ": " + in.Titulo
			}
			integ, verificar, devolvido, err := t.entregar(fila, titulo, "Story "+in.Story+" entregue pela fábrica squad-chronos.", true)
			if err != nil {
				return err
			}
			if devolvido {
				return devolver(domain.MotivoIntegracao)
			}
			if verificar {
				// A base trouxe mudanças: os gates precisam passar de novo antes da entrega.
				revisada, fase = true, faseVerificar
				continue
			}
			res.Commit, res.URLPR = integ.Commit, integ.URLPR
			x.evento(domain.EventoIntegrada, integ.Modo+" "+integ.URLPR)
			fase = faseFim
		}
	}
	res.Etapa, res.Iteracoes, res.Adiados = domain.EtapaConcluida, iteracao, adiados
	return nil
}

// juntarAdiados acrescenta itens novos, sem repetir o que já foi registrado (uma nova passada relê o mesmo spec).
func juntarAdiados(atuais []domain.ItemAdiado, story string, novos []domain.ItemAdiado) []domain.ItemAdiado {
	for _, n := range novos {
		n.Story = story
		repetido := false
		for _, a := range atuais {
			if a.Resumo == n.Resumo && a.Local == n.Local {
				repetido = true
				break
			}
		}
		if !repetido {
			atuais = append(atuais, n)
		}
	}
	return atuais
}

// versaoContextoGates marca a troca do resumo de gates do prompt de correção (orçamento por gate).
const versaoContextoGates = "contexto-gates-por-gate"

// contextoGates escolhe o resumo de gates pela versão da execução: as iniciadas antes da troca
// mantêm o resumo antigo, para o replay produzir o mesmo prompt.
func contextoGates(ctx workflow.Context, v domain.SaidaVerificacoes) string {
	if workflow.GetVersion(ctx, versaoContextoGates, workflow.DefaultVersion, 1) == workflow.DefaultVersion {
		return domain.ContextoGatesLegado(v)
	}
	return domain.ContextoGates(v)
}

// gatesVermelhos lista `componente/gate` dos gates obrigatórios que falharam.
func gatesVermelhos(v domain.SaidaVerificacoes) string {
	var nomes []string
	for _, g := range v.Gates {
		if g.Status == domain.GateFalhou && g.Obrigatorio {
			nomes = append(nomes, g.Componente+"/"+g.Gate)
		}
	}
	return strings.Join(nomes, ", ")
}
