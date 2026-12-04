package workflows

import (
	"math"
	"time"

	"go.temporal.io/sdk/temporal"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"squad-chronos/workers/fabrica/domain"
)

// Métricas da fábrica (emenda de 2026-12-02 ao ADR 0006). Toda emissão passa por aqui.
//
// workflow.GetMetricsHandler não emite durante o replay e não gera comando no histórico: mudar o que
// se mede não exige GetVersion. Métrica nunca sai de activity, porque retentativas contariam em dobro.
// A entrega é "pelo menos uma vez": uma workflow task que falha depois de emitir (worker caiu, timeout
// da task) é reexecutada fora do replay e emite de novo. Em incidente de worker, um contador pode subir
// a mais; o painel deve ser lido com isso em mente.

// metricas devolve o handler do workflow com o rótulo `workflow` (tipo do workflow).
func (x *execucao) metricas() client.MetricsHandler {
	return workflow.GetMetricsHandler(x.ctx).WithTags(map[string]string{
		domain.RotuloWorkflow: workflow.GetInfo(x.ctx).WorkflowType.Name,
	})
}

// medirTransicao registra a entrada em `nova` e o tempo passado na etapa anterior, se havia uma.
func (x *execucao) medirTransicao(anterior, nova string) {
	agora := workflow.Now(x.ctx)
	m := x.metricas()
	if anterior != "" && !x.etapaDesde.IsZero() {
		m.WithTags(map[string]string{domain.RotuloEtapa: anterior}).
			Timer(domain.MetricaEtapaDuracao).Record(agora.Sub(x.etapaDesde))
	}
	m.WithTags(map[string]string{domain.RotuloEtapa: nova}).Counter(domain.MetricaEtapaTransicoes).Inc(1)
	x.etapaDesde = agora
}

// medirPendencia conta a pausa para decisão humana e devolve o instante em que ela começou.
func (x *execucao) medirPendencia(motivo string) time.Time {
	x.metricas().WithTags(map[string]string{domain.RotuloMotivo: motivo}).Counter(domain.MetricaPendencias).Inc(1)
	return workflow.Now(x.ctx)
}

// medirEspera registra o tempo de espera desde a pausa, com ou sem decisão.
func (x *execucao) medirEspera(motivo string, desde time.Time) {
	x.metricas().WithTags(map[string]string{domain.RotuloMotivo: motivo}).
		Timer(domain.MetricaEsperaHumana).Record(workflow.Now(x.ctx).Sub(desde))
}

// medirDecisao registra uma decisão válida e o tempo de espera desde a pausa.
func (x *execucao) medirDecisao(motivo, acao string, desde time.Time) {
	x.medirEspera(motivo, desde)
	x.metricas().WithTags(map[string]string{domain.RotuloAcao: acao}).Counter(domain.MetricaDecisoes).Inc(1)
}

// medirEncerramento conta a etapa final e o lead time desde o início do workflow.
func (x *execucao) medirEncerramento(etapa string) {
	m := x.metricas().WithTags(map[string]string{domain.RotuloEtapa: etapa})
	m.Counter(domain.MetricaEncerramentos).Inc(1)
	m.Timer(domain.MetricaLeadTime).Record(workflow.Now(x.ctx).Sub(workflow.GetInfo(x.ctx).WorkflowStartTime))
}

// medirIteracoes soma as iterações de uma story encerrada, pelo resultado (etapa final).
func (x *execucao) medirIteracoes(resultado string, iteracoes int) {
	m := workflow.GetMetricsHandler(x.ctx).WithTags(map[string]string{domain.RotuloResultado: resultado})
	m.Counter(domain.MetricaStoryIteracoes).Inc(int64(iteracoes))
	// Divisor da média: as mesmas stories que somaram iterações (cancelada não entra em nenhum dos dois).
	m.Counter(domain.MetricaStoryEncerradas).Inc(1)
}

// medirVerificacao conta cada resultado de gate e, na primeira verificação da story, a primeira passada.
func (x *execucao) medirVerificacao(v domain.SaidaVerificacoes, primeira bool) {
	m := workflow.GetMetricsHandler(x.ctx)
	for _, g := range v.Gates {
		m.WithTags(map[string]string{
			domain.RotuloComponente: domain.ValorDeRotulo(g.Componente), domain.RotuloGate: domain.ValorDeRotulo(g.Gate),
			domain.RotuloStatus: domain.ValorDeRotulo(g.Status),
		}).Counter(domain.MetricaGates).Inc(1)
	}
	if !primeira {
		return
	}
	resultado := domain.ResultadoVermelho
	if v.Aprovado {
		resultado = domain.ResultadoVerde
	}
	m.WithTags(map[string]string{domain.RotuloResultado: resultado}).Counter(domain.MetricaStoryPrimeiraPassada).Inc(1)
}

// medirAchados conta os achados da revisão por categoria.
func (x *execucao) medirAchados(achados []domain.Achado) {
	m := workflow.GetMetricsHandler(x.ctx)
	for _, a := range achados {
		m.WithTags(map[string]string{domain.RotuloCategoria: domain.CategoriaDeAchado(a.Categoria)}).
			Counter(domain.MetricaRevisaoAchados).Inc(1)
	}
}

// medirIA registra uma chamada a ExecutarSkill: execução por status, duração, tokens e custo por modelo.
// `cli` vem da fila e `etapa` é a etapa do workflow no momento da chamada. Cancelamento não conta.
func (x *execucao) medirIA(fila string, r domain.ResultadoSkill, err error) {
	if err != nil && temporal.IsCanceledError(err) {
		return
	}
	m := workflow.GetMetricsHandler(x.ctx).WithTags(map[string]string{
		domain.RotuloCLI: cli(fila), domain.RotuloEtapa: x.estado.Etapa,
	})
	if err != nil {
		m.WithTags(map[string]string{domain.RotuloStatus: domain.StatusExecucaoErro}).Counter(domain.MetricaIAExecucoes).Inc(1)
		return
	}
	// O resultado reaproveitado também conta: a tentativa que rodou a CLI nunca chegou ao workflow,
	// e o workflow só vê um resultado por chamada, então não há contagem dupla.
	m.WithTags(map[string]string{domain.RotuloStatus: domain.StatusDeExecucao(r.Status)}).Counter(domain.MetricaIAExecucoes).Inc(1)
	if r.DuracaoSegundos > 0 { // reaproveitado sem consumo guardado não sabe a duração
		m.Timer(domain.MetricaIADuracao).Record(time.Duration(r.DuracaoSegundos) * time.Second)
	}
	for _, c := range r.Consumo {
		mm := m.WithTags(map[string]string{domain.RotuloModelo: domain.ModeloDeRotulo(c.Modelo)})
		for _, t := range []struct {
			tipo string
			n    int64
		}{
			{domain.TipoTokenEntrada, c.TokensEntrada},
			{domain.TipoTokenSaida, c.TokensSaida},
			{domain.TipoTokenCacheLeitura, c.TokensCacheLeitura},
			{domain.TipoTokenCacheEscrita, c.TokensCacheEscrita},
		} {
			if t.n > 0 {
				mm.WithTags(map[string]string{domain.RotuloTipo: t.tipo}).Counter(domain.MetricaIATokens).Inc(t.n)
			}
		}
		if micro := int64(math.Round(c.CustoUSD * 1e6)); micro > 0 {
			mm.Counter(domain.MetricaIACusto).Inc(micro)
		}
	}
}
