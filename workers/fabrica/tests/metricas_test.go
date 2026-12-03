package tests

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"squad-chronos/workers/fabrica/domain"
	"squad-chronos/workers/fabrica/metricas"
)

// ambienteComMetricas é o ambiente() com o registro de métricas do worker ligado à suite.
func ambienteComMetricas(t *testing.T, semPadrao ...string) (*testsuite.TestWorkflowEnvironment, *metricas.Registro) {
	t.Helper()
	reg := metricas.Novo()
	var suite testsuite.WorkflowTestSuite
	suite.SetMetricsHandler(reg.Handler())
	return ambienteDaSuite(t, &suite, semPadrao...), reg
}

// serie soma o valor das linhas de `nome` que têm todos os rótulos pedidos (pares chave, valor).
// Devolve -1 se nenhuma linha casa.
func serie(t *testing.T, reg *metricas.Registro, nome string, rotulos ...string) float64 {
	t.Helper()
	total, achou := 0.0, false
	for _, l := range strings.Split(reg.Texto(), "\n") {
		if !strings.HasPrefix(l, nome+"{") {
			continue
		}
		fim := strings.LastIndex(l, "} ")
		if fim < 0 {
			continue
		}
		rot := "," + l[len(nome)+1:fim] + ","
		casa := true
		for i := 0; i+1 < len(rotulos); i += 2 {
			if !strings.Contains(rot, ","+rotulos[i]+`="`+rotulos[i+1]+`",`) {
				casa = false
				break
			}
		}
		if !casa {
			continue
		}
		v, err := strconv.ParseFloat(l[fim+2:], 64)
		require.NoError(t, err)
		total, achou = total+v, true
	}
	if !achou {
		return -1
	}
	return total
}

func TestMetricasStoryFeliz(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()
	defer func() { // divisor da média de iterações: a mesma story que somou iterações
		require.Equal(t, 1.0, serie(t, reg, domain.MetricaStoryEncerradas, domain.RotuloResultado, domain.EtapaConcluida))
	}()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())

	wf := []string{domain.RotuloWorkflow, domain.WorkflowStory}
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaStoryPrimeiraPassada, domain.RotuloResultado, domain.ResultadoVerde))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaStoryPrimeiraPassada, domain.RotuloResultado, domain.ResultadoVermelho))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaEncerramentos, append(wf, domain.RotuloEtapa, domain.EtapaConcluida)...))
	for _, e := range []string{domain.EtapaImplementacao, domain.EtapaVerificacao, domain.EtapaRevisao, domain.EtapaIntegracao, domain.EtapaConcluida} {
		require.Equal(t, 1.0, serie(t, reg, domain.MetricaEtapaTransicoes, append(wf, domain.RotuloEtapa, e)...), e)
	}
	// A etapa final não termina: só as quatro anteriores têm duração.
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaEtapaDuracao+"_count", append(wf, domain.RotuloEtapa, domain.EtapaImplementacao)...))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaEtapaDuracao+"_count", domain.RotuloEtapa, domain.EtapaConcluida))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaStoryIteracoes, domain.RotuloResultado, domain.EtapaConcluida))
	// Critério de aceite: o lead time da story concluída aparece como histograma.
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaLeadTime+"_bucket", append(wf, domain.RotuloEtapa, domain.EtapaConcluida, "le", "+Inf")...))
	require.NotContains(t, reg.Texto(), `projeto=`)
	require.NotContains(t, reg.Texto(), `story=`)
}

func TestMetricasGateVermelhoECorrecao(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(vermelho, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())

	require.Equal(t, 1.0, serie(t, reg, domain.MetricaStoryPrimeiraPassada, domain.RotuloResultado, domain.ResultadoVermelho))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaStoryPrimeiraPassada, domain.RotuloResultado, domain.ResultadoVerde))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaGates,
		domain.RotuloComponente, "api", domain.RotuloGate, "testar", domain.RotuloStatus, domain.GateFalhou))
	require.Equal(t, 2.0, serie(t, reg, domain.MetricaStoryIteracoes))
}

func TestMetricasPausaHumana(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Times(3)
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(vermelho, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()
	env.RegisterDelayedCallback(func() {
		// A ação fora das opções é ignorada e não conta como decisão.
		env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: "talvez"})
		env.SignalWorkflow(domain.SinalDecidir, domain.Decisao{Acao: domain.AcaoRetomar})
	}, time.Hour)

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())

	wf := []string{domain.RotuloWorkflow, domain.WorkflowStory}
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaPendencias, append(wf, domain.RotuloMotivo, domain.MotivoLimite)...))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaEsperaHumana+"_count", append(wf, domain.RotuloMotivo, domain.MotivoLimite)...))
	require.Greater(t, serie(t, reg, domain.MetricaEsperaHumana+"_sum", domain.RotuloMotivo, domain.MotivoLimite), 0.0)
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaDecisoes, append(wf, domain.RotuloAcao, domain.AcaoRetomar)...))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaDecisoes), "decisão ignorada não conta")
}

func TestMetricasAchadosDaRevisao(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(feito, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Times(2)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(domain.ResultadoSkill{
		Status: domain.StatusMudancas, Achados: []domain.Achado{
			{Categoria: "patch", Titulo: "falta checar nil"},
			{Categoria: "defer", Titulo: "dívida antiga"},
			{Categoria: "texto livre da IA", Titulo: "x"},
		},
	}, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(aprovada, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())

	require.Equal(t, 1.0, serie(t, reg, domain.MetricaRevisaoAchados, domain.RotuloCategoria, "patch"))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaRevisaoAchados, domain.RotuloCategoria, "defer"))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaRevisaoAchados, domain.RotuloCategoria, domain.CategoriaOutra))
	require.NotContains(t, reg.Texto(), "texto livre")
}

func TestMetricasRotuloForaDaListaDescartado(t *testing.T) {
	reg := metricas.Novo()
	reg.Handler().WithTags(map[string]string{domain.RotuloWorkflow: domain.WorkflowStory, "projeto": "loja"}).
		Counter(domain.MetricaEncerramentos).Inc(1)
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaEncerramentos, domain.RotuloWorkflow, domain.WorkflowStory))
	require.NotContains(t, reg.Texto(), "projeto")
}

// Falha: encerramento e lead time com etapa falhou; iterações não somam (res.Iteracoes não é preenchido com erro).
func TestMetricasStoryFalha(t *testing.T) {
	env, reg := ambienteComMetricas(t, domain.AtividadeCarregarPerfil)
	env.OnActivity(domain.AtividadeCarregarPerfil, mock.Anything, mock.Anything).
		Return(domain.ResumoPerfil{}, temporal.NewNonRetryableApplicationError("rode o onboarding", domain.ErroPerfilAusente, nil))
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.Error(t, env.GetWorkflowError())
	txt := reg.Texto()
	require.Contains(t, txt, `chronos_encerramentos{etapa="falhou",workflow="StoryWorkflow"} 1`)
	require.Contains(t, txt, `chronos_lead_time_count{etapa="falhou",workflow="StoryWorkflow"} 1`)
	require.NotContains(t, txt, "chronos_story_iteracoes")
}

// Critério de aceite da 4/6: o consumo devolvido por ExecutarSkill vira chronos_ia_* por CLI, modelo e etapa.
func TestMetricasConsumoIA(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	impl := feito
	impl.CLI = "claude"
	impl.DuracaoSegundos = 90
	impl.Consumo = []domain.ConsumoIA{
		{Modelo: "claude-opus-5-5", TokensEntrada: 1200, TokensSaida: 340, TokensCacheLeitura: 5000, TokensCacheEscrita: 800, CustoUSD: 0.1234567},
		{Modelo: "claude-haiku-4-5", TokensEntrada: 10, CustoUSD: 0.0001},
		{Modelo: "modelo com espaço/../x", TokensSaida: 7},
	}
	rev := aprovada
	rev.CLI = "codex"
	rev.Consumo = []domain.ConsumoIA{{Modelo: domain.ModeloDesconhecido, TokensEntrada: 50, TokensCacheLeitura: 20}}
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(impl, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(rev, nil).Once()

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())

	opus := []string{domain.RotuloCLI, "claude", domain.RotuloEtapa, domain.EtapaImplementacao, domain.RotuloModelo, "claude-opus-5-5"}
	require.Equal(t, 1200.0, serie(t, reg, domain.MetricaIATokens, append(opus, domain.RotuloTipo, domain.TipoTokenEntrada)...))
	require.Equal(t, 340.0, serie(t, reg, domain.MetricaIATokens, append(opus, domain.RotuloTipo, domain.TipoTokenSaida)...))
	require.Equal(t, 5000.0, serie(t, reg, domain.MetricaIATokens, append(opus, domain.RotuloTipo, domain.TipoTokenCacheLeitura)...))
	require.Equal(t, 800.0, serie(t, reg, domain.MetricaIATokens, append(opus, domain.RotuloTipo, domain.TipoTokenCacheEscrita)...))
	require.Equal(t, 123457.0, serie(t, reg, domain.MetricaIACusto, opus...))
	require.Equal(t, 100.0, serie(t, reg, domain.MetricaIACusto, domain.RotuloModelo, "claude-haiku-4-5"))
	require.Equal(t, 7.0, serie(t, reg, domain.MetricaIATokens, domain.RotuloModelo, domain.ModeloDesconhecido, domain.RotuloCLI, "claude"))
	require.NotContains(t, reg.Texto(), "espaço")

	codex := []string{domain.RotuloCLI, "codex", domain.RotuloEtapa, domain.EtapaRevisao}
	require.Equal(t, 50.0, serie(t, reg, domain.MetricaIATokens, append(codex, domain.RotuloTipo, domain.TipoTokenEntrada)...))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaIACusto, codex...), "sem custo, sem série")

	require.Equal(t, 1.0, serie(t, reg, domain.MetricaIAExecucoes,
		domain.RotuloCLI, "claude", domain.RotuloEtapa, domain.EtapaImplementacao, domain.RotuloStatus, domain.StatusConcluido))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaIAExecucoes,
		domain.RotuloCLI, "codex", domain.RotuloEtapa, domain.EtapaRevisao, domain.RotuloStatus, domain.StatusConcluido))
	require.Equal(t, 90.0, serie(t, reg, domain.MetricaIADuracao+"_sum", domain.RotuloCLI, "claude", domain.RotuloEtapa, domain.EtapaImplementacao))
	require.NotContains(t, reg.Texto(), `projeto=`)
}

// Falha da CLI: a execução conta com status erro, sem tokens, e a story segue para a decisão humana.
func TestMetricasFalhaDaCLI(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).
		Return(domain.ResultadoSkill{}, temporal.NewNonRetryableApplicationError("sem login", domain.ErroCLIAusente, nil)).Once()
	decidir(env, time.Hour, domain.Decisao{Acao: domain.AcaoDevolver})

	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())

	require.Equal(t, 1.0, serie(t, reg, domain.MetricaIAExecucoes,
		domain.RotuloCLI, "claude", domain.RotuloEtapa, domain.EtapaImplementacao, domain.RotuloStatus, domain.StatusExecucaoErro))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaIATokens))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaIADuracao+"_count"))
	require.NotContains(t, reg.Texto(), "sem login")
}

// Resultado reaproveitado (a CLI não rodou nesta tentativa) não conta execução nem duração.
// Resultado reaproveitado conta: a tentativa que rodou a CLI caiu antes de devolver e nunca chegou ao
// workflow. Com o consumo guardado, entra com tokens e duração; sem ele, só a execução.
func TestMetricasResultadoReaproveitadoConta(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	impl, rev := feito, aprovada
	impl.Reaproveitado, rev.Reaproveitado = true, true
	impl.CLI, rev.CLI = "claude", "codex"
	impl.DuracaoSegundos = 600
	impl.Consumo = []domain.ConsumoIA{{Modelo: "claude-opus-5-5", TokensEntrada: 99}}
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillBuildAuto)).Return(impl, nil).Once()
	env.OnActivity(domain.AtividadeExecutarVerificacoes, mock.Anything, mock.Anything).Return(verde, nil).Once()
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill(domain.SkillCodeReview)).Return(rev, nil).Once()
	env.ExecuteWorkflow(domain.WorkflowStory, entradaStory())
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaIAExecucoes, domain.RotuloCLI, "claude"))
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaIAExecucoes, domain.RotuloCLI, "codex"))
	require.Equal(t, 99.0, serie(t, reg, domain.MetricaIATokens, domain.RotuloCLI, "claude"))
	require.Equal(t, 600.0, serie(t, reg, domain.MetricaIADuracao+"_sum", domain.RotuloCLI, "claude"))
	require.Equal(t, -1.0, serie(t, reg, domain.MetricaIADuracao+"_sum", domain.RotuloCLI, "codex"), "sem duração conhecida, sem amostra")
}

// O planejamento também emite chronos_ia_*, com a etapa do passo.
func TestMetricasConsumoIAPlanejamento(t *testing.T) {
	env, reg := ambienteComMetricas(t)
	passos := []domain.PassoPlanejamento{{Etapa: domain.EtapaAnalise, Skill: "bmad-product-brief", SemAprovacao: true}}
	r := domain.ResultadoSkill{Status: domain.StatusConcluido, Resumo: "brief", CLI: "claude", DuracaoSegundos: 30,
		Consumo: []domain.ConsumoIA{{Modelo: "claude-opus-5-5", TokensEntrada: 10, CustoUSD: 0.5}}}
	env.OnActivity(domain.AtividadeExecutarSkill, mock.Anything, skill("bmad-product-brief")).Return(r, nil).Once()
	env.ExecuteWorkflow(domain.WorkflowPlanejamento, domain.EntradaPlanejamento{Contexto: contexto, Briefing: "loja", Passos: passos, Integracao: domain.IntegracaoMerge})
	require.NoError(t, env.GetWorkflowError())
	base := []string{domain.RotuloCLI, "claude", domain.RotuloEtapa, domain.EtapaAnalise}
	require.Equal(t, 1.0, serie(t, reg, domain.MetricaIAExecucoes, append(base, domain.RotuloStatus, domain.StatusConcluido)...))
	require.Equal(t, 10.0, serie(t, reg, domain.MetricaIATokens, append(base, domain.RotuloTipo, domain.TipoTokenEntrada)...))
	require.Equal(t, 500000.0, serie(t, reg, domain.MetricaIACusto, base...))
}
