---
title: 'Métricas do painel 3/6: métricas da fábrica emitidas pelos workflows'
type: 'feature'
created: '2026-12-02'
status: 'done'
baseline_commit: 'c9c207005f5a166770aade664d3ed2153e800ee1'
route: 'dispatch'
review_loop_iteration: 0
context: ['{project-root}/docs/temporal/guia-temporal.md', '{project-root}/AGENTS.md']
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** A fábrica não mede o próprio fluxo. Lead time, tempo em cada etapa, espera por decisão humana, pendências por motivo, decisões, gates, primeira passada, iterações e achados de revisão só podem ser deduzidos lendo históricos.

**Approach:** Os workflows emitem métricas `chronos_*` pelo `workflow.GetMetricsHandler`, que não emite durante o replay e não gera comando no histórico. Elas chegam ao `/metrics` do worker (2/6). Os nomes e rótulos viram contrato (emenda ao ADR 0006). O registro só aceita, nas métricas `chronos_*`, rótulos de uma lista permitida, para que nenhum dado sensível vaze. O painel mostra essas métricas na 6/6.

## Boundaries & Constraints

**Always:**
- **Métricas e rótulos de contrato** (constantes em `workers/fabrica/domain/metricas.go`):
  - `chronos_etapa_transicoes` (counter) `{workflow, etapa}`
  - `chronos_etapa_duracao` (timer) `{workflow, etapa}`: tempo na etapa que terminou
  - `chronos_pendencias` (counter) `{workflow, motivo}`
  - `chronos_espera_humana` (timer) `{workflow, motivo}`: da pausa até a decisão válida
  - `chronos_decisoes` (counter) `{workflow, acao}`
  - `chronos_encerramentos` (counter) e `chronos_lead_time` (timer), ambos `{workflow, etapa}`: etapa final, tempo desde `WorkflowStartTime`
  - `chronos_story_iteracoes` (counter, soma) `{resultado}`
  - `chronos_story_primeira_passada` (counter) `{resultado: verde|vermelho}`: primeira verificação da story
  - `chronos_gates` (counter) `{componente, gate, status}`: por resultado de gate devolvido a cada verificação
  - `chronos_revisao_achados` (counter) `{categoria}`
- `workflow` = `workflow.GetInfo(ctx).WorkflowType.Name`.
- Toda emissão parte de um helper em `workflows/metricas.go`.
- Tempo só por `workflow.Now`. Sem iterar mapa, sem I/O.
- Teste de workflow com `suite.SetMetricsHandler(metricas.Novo().Handler())` conferindo as séries.
- Replay existente continua verde. Não há `GetVersion` porque métrica não muda comando nem histórico.

**Never:** Rótulo com projeto, story, repositório, autor, comentário ou texto livre. Métrica emitida por activity (retentativas contariam em dobro). Mudar payload, nome de workflow ou search attribute.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Story feliz | verde na 1ª verificação, revisão aprovada, integrada | `primeira_passada{verde}` 1; `encerramentos{StoryWorkflow,concluida}` 1; transições por etapa | N/A |
| Gate vermelho e correção | vermelho, depois verde | `primeira_passada{vermelho}` 1; `gates{api,testar,falhou}` 1; `iteracoes` soma 2 | N/A |
| Pausa humana | limite atingido, `retomar` | `pendencias{limite}` 1; `espera_humana` com 1 observação; `decisoes{retomar}` 1 | Decisão ignorada não conta em `decisoes` |
| Rótulo fora da lista | handler com tag `projeto` em métrica `chronos_*` | rótulo descartado na exposição | N/A |
| Replay | histórico de `tests/testdata` | replay passa sem divergência | N/A |

</frozen-after-approval>

## Code Map

- `workers/fabrica/workflows/comum.go:80` -- `execucao{ctx, estado}`. Acrescentar `etapaDesde time.Time` fora do `estado`, para não mudar a query.
- `comum.go` `etapa()` (~l.136) -- ponto de transição. Ao trocar de etapa, registrar a duração da anterior (se havia) e o contador.
- `comum.go` `aguardar()` (~l.177) -- pausa. Contar `pendencias{p.Motivo}` ao entrar. Em decisão válida, registrar `espera_humana` e `decisoes{acao}`.
- `comum.go` `encerrar()` (~l.209) -- encerramento. Depois de `x.etapa(...)`, contar `encerramentos` e `lead_time`. Com erro, o ctx já é desconectado.
- `workflows/story.go` -- `StoryWorkflow` (l.35) tem `res.Iteracoes` no fim. `faseVerificar` (~l.202) tem `v.Gates` e `v.Aprovado`, e a primeira passada usa um booleano local. `faseRevisar` (~l.230) tem `r.Achados[].Categoria`.
- `workers/fabrica/metricas/prometheus.go` -- `formatarRotulos`. Aplicar a lista permitida quando o nome começa com `chronos_`.
- `workers/fabrica/tests/workflows_test.go:34` -- `ambiente()`, que cria a suite. Os testes novos usam uma suite com `SetMetricsHandler`.
- `docs/adr/0006-arquitetura-da-fabrica.md` (emenda de 2026-12-02) e `docs/fabrica/arquitetura.md` -- listar os nomes e rótulos.

## Tasks & Acceptance

**Execution:**
- [x] `workers/fabrica/domain/metricas.go` -- constantes de nomes, rótulos e valores (`verde`, `vermelho`)
- [x] `workers/fabrica/workflows/metricas.go` -- helpers sobre `execucao`
- [x] `workers/fabrica/workflows/comum.go` e `story.go` -- chamadas nos pontos do Code Map
- [x] `workers/fabrica/metricas/prometheus.go` e o teste -- lista permitida para `chronos_*`: `namespace`, `task_queue`, `workflow_type`, `workflow`, `etapa`, `motivo`, `acao`, `resultado`, `componente`, `gate`, `status`, `categoria`
- [x] `workers/fabrica/tests/metricas_test.go` -- as linhas da matriz
- [x] docs -- emenda ao ADR 0006 e `docs/fabrica/arquitetura.md`

**Acceptance Criteria:**
- Given um worker com métricas ligadas, when uma story termina, then `/metrics` mostra `chronos_lead_time_bucket{...,etapa="concluida",workflow="StoryWorkflow"}`.

## Implementation Notes

- Checkpoint 1 dado por antecipação: o usuário pediu "faça tudo" e escolheu as seis entregas em sequência.

## Review Triage Log

Camadas: Blind Hunter, Edge Case Hunter e Verification Gap. Eu apliquei as correções.

- **medium — patch:** `chronos_story_iteracoes` somava zero em stories com falha ou canceladas, porque `res.Iteracoes` não é preenchido no caminho de erro. Agora só conta stories que terminam sem erro, e a documentação explica como calcular a média.
- **medium — patch:** `chronos_espera_humana` ignorava pausas encerradas sem decisão (cancelamento), que costumam ser as mais longas. Agora registra também nesse caso.
- **medium — patch:** o teto de 7 dias limitava o p95 de espera humana e de lead time. Os buckets agora vão até 30 dias (14 d e 30 d acrescentados).
- **medium — gap — patch:** faltava teste do caminho de falha. `TestMetricasStoryFalha` confere `encerramentos` e `lead_time` com `etapa="falhou"` e a ausência de iterações.
- **low — patch:** os achados não contavam se o `publicar` falhasse depois de uma revisão concluída. `medirAchados` agora roda antes.
- **low — patch:** documentação. A sobreposição entre `etapa_duracao{aguardando-humano}` e `espera_humana` está explicada, e o descarte de rótulo acontece na criação da série, o que soma séries.
- **medium — defer (código) e patch (documentação):** o continue-as-new do SprintWorkflow reinicia o lead time e conta uma transição a mais. Está documentado como limite, e a correção ficou adiada.
- **low — rejeitado:** `componente` como rótulo. A spec manda usar esse rótulo; é um id de componente, não o nome do projeto. `status` e `motivo` vêm de constantes do código, não da IA.
- **low — rejeitado:** `resultado` com dois significados. A correção exigiria editar o contrato congelado da spec.
- **false:** "os históricos de replay não foram regravados". Métrica não gera comando, e o replay de onboarding, sprint e story passou.
- **false:** "o painel não consome ainda". Isso é escopo da 6/6.
- **low — rejeitado:** helper de teste fraco, teste duplicado e lista permitida repetida em relação às constantes do domínio. É estética de teste, sem dano de produção.

## Verification

**Commands:**
- `make worker-test` -- expected: verde (inclui replay)
- `make worker-lint` -- expected: verde (workflowcheck)
