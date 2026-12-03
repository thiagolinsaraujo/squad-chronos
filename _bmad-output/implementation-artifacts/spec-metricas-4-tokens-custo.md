---
title: 'Métricas do painel 4/6: tokens e custo por execução de CLI de IA'
type: 'feature'
created: '2026-12-02'
status: 'done'
baseline_commit: 'c9a9c7bf2039fa9155a8e6bae31d1901a430e6a2'
route: 'dispatch'
review_loop_iteration: 0
context: ['{project-root}/docs/temporal/guia-temporal.md', '{project-root}/AGENTS.md']
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** A fábrica não sabe quanto cada story custa em tokens e dinheiro, nem qual CLI ou modelo consome mais. É o ponto de partida para otimizar contexto e tokens.

**Approach:** A activity `ExecutarSkill` lê o consumo da saída JSON da CLI e o devolve no resultado (campo novo, aditivo). O workflow transforma esse consumo em métricas `chronos_ia_*` por CLI, modelo e etapa. Métrica nunca sai da activity (regra da 3/6).

## Boundaries & Constraints

**Always:**
- **Formatos reais**, conferidos em 2026-12-02:
  - **Claude Code 2.1** (`-p --output-format json`): um objeto, sem ordem fixa de campos, com `"modelUsage":{"<modelo>":{"inputTokens","outputTokens","cacheReadInputTokens","cacheCreationInputTokens","costUSD",...},...}`, `"total_cost_usd"` e `"num_turns"`. Use o `modelUsage` (um item por modelo, inclusive os de subagentes). Sem ele, use o `usage` (`input_tokens`, `output_tokens`, `cache_read_input_tokens`, `cache_creation_input_tokens`) com o modelo `desconhecido` e o custo de `total_cost_usd`.
  - **Codex 0.163** (`exec --json`): JSONL com `{"type":"turn.completed","usage":{"input_tokens","cached_input_tokens","cache_write_input_tokens","output_tokens","reasoning_output_tokens"}}`. Some todos os `turn.completed`. Modelo `desconhecido`, custo 0.
  - **Gemini** (`--output-format json`, não verificado nesta máquina): `"stats":{"models":{"<modelo>":{"tokens":{"prompt","candidates","cached",...}}}}`. Custo 0.
- A saída disponível é só a cauda (16 KB) do stdout+stderr. O parser procura a chave e decodifica a partir dela com `json.Decoder`, para funcionar com o começo truncado. Parse que falha devolve consumo vazio, nunca erro.
- O nome do modelo vira rótulo: só `[a-z0-9._-]`, até 64 caracteres; fora disso, `desconhecido`.
- **Campos novos** em `domain.ResultadoSkill`: `Consumo []ConsumoIA` (`json:"consumo,omitempty"`) e `Turnos int` (`json:"turnos,omitempty"`). `ConsumoIA{Modelo, TokensEntrada, TokensSaida, TokensCacheLeitura, TokensCacheEscrita int64, CustoUSD float64}`.
- **Métricas de contrato** (constantes em `domain/metricas.go`), emitidas por um helper em `workflows/metricas.go` logo depois de cada `x.chamar(..., AtividadeExecutarSkill, ...)` (planejamento.go e as duas chamadas em story.go):
  - `chronos_ia_tokens` (counter) `{cli, modelo, etapa, tipo}`, com `tipo` em `entrada`, `saida`, `cache_leitura` e `cache_escrita`
  - `chronos_ia_custo_microdolares` (counter) `{cli, modelo, etapa}`: USD × 1e6, arredondado
  - `chronos_ia_execucoes` (counter) `{cli, etapa, status}`: `status` do resultado, ou `erro` quando a activity falha sem cancelamento
  - `chronos_ia_duracao` (timer) `{cli, etapa}`: de `DuracaoSegundos`
- `etapa` é `x.estado.Etapa` no momento da chamada, e `cli` vem da fila. Os rótulos `cli`, `modelo` e `tipo` entram na lista permitida do registro.

**Never:** Mudar nome de activity ou campo existente. Emitir métrica na activity. Pôr prompt ou saída em rótulo. Fazer a story falhar por causa de consumo ilegível.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Claude com 2 modelos | JSON com `modelUsage` de 2 modelos | 2 itens de consumo com tokens e custo de cada um | N/A |
| Claude truncado no início | cauda começando no meio do `result`, com `modelUsage` inteiro | consumo lido | N/A |
| Claude sem modelUsage | só `usage` e `total_cost_usd` | 1 item `desconhecido` com o custo total | N/A |
| Codex | 2 linhas `turn.completed` | 1 item `desconhecido` com a soma; `cached_input_tokens` vira cache de leitura | N/A |
| Ilegível | texto qualquer ou JSON cortado | consumo vazio | sem erro |
| Modelo estranho | `"modelo com espaço/../x"` | rótulo `desconhecido` | N/A |
| Workflow | resultado com consumo | séries `chronos_ia_*` com `cli`, `modelo`, `etapa` e `tipo` | activity com erro conta `execucoes{status="erro"}` |

</frozen-after-approval>

## Code Map

- `workers/fabrica/activities/skill.go:76-80` -- onde `r.CLI`, `r.DuracaoSegundos` e `r.FimDaSaida` são preenchidos. Acrescentar `r.Consumo, r.Turnos = adapters.LerConsumo(a.CLI, saida.Saida)`. No caminho de retentativa (`lerArquivoResultado` no começo), o consumo fica vazio.
- `workers/fabrica/adapters/processo.go:32,42` -- `SaidaProcesso.Saida` guarda a cauda de 16 KB.
- `workers/fabrica/domain/contrato.go:394` -- `ResultadoSkill`.
- `workers/fabrica/workflows/metricas.go` e `domain/metricas.go` (3/6) -- helpers, constantes e o padrão a seguir.
- `workers/fabrica/workflows/story.go:156,239` e `workflows/planejamento.go:70` -- chamadas a `ExecutarSkill`.
- `workers/fabrica/metricas/prometheus.go` -- `rotulosFabrica`, a lista permitida.
- `docs/adr/0006-arquitetura-da-fabrica.md` (emenda das métricas da fábrica) e `docs/fabrica/arquitetura.md` -- acrescentar o campo e as métricas.

## Tasks & Acceptance

**Execution:**
- [x] `workers/fabrica/adapters/consumo.go` e o teste -- `LerConsumo(cli, saida string) ([]domain.ConsumoIA, int)`, com as linhas de parse da matriz
- [x] `workers/fabrica/domain/contrato.go` e `domain/metricas.go` -- tipos e constantes
- [x] `workers/fabrica/activities/skill.go` -- preencher o consumo
- [x] `workers/fabrica/workflows/metricas.go`, `story.go` e `planejamento.go` -- helper e chamadas
- [x] `workers/fabrica/metricas/prometheus.go` -- rótulos `cli`, `modelo` e `tipo` na lista
- [x] `workers/fabrica/tests/metricas_test.go` -- story com activity simulada devolvendo consumo, e falha da CLI
- [x] docs -- emenda e arquitetura

**Acceptance Criteria:**
- Given uma story em que a implementação devolve consumo de `claude-opus-5-5`, when ela termina, then `/metrics` tem `chronos_ia_tokens{cli="claude",etapa="implementacao",modelo="claude-opus-5-5",tipo="entrada",...}` e `chronos_ia_custo_microdolares` com o valor esperado.

## Implementation Notes

- Checkpoint 1 dado por antecipação: o usuário pediu "faça tudo" e escolheu as seis entregas em sequência.
- Formatos de Claude e Codex conferidos com uma chamada real mínima de cada CLI. O Gemini não roda nesta máquina (falta `libllhttp`).

## Review Triage Log

Camadas: Blind Hunter, Edge Case Hunter e Verification Gap. Eu apliquei as correções.

- **medium — patch:** no Codex, `input_tokens` inclui `cached_input_tokens` (dado real: 20579 com 13056 de cache), e no Gemini `prompt` inclui `cached`. Somar entrada e cache contava o cache duas vezes. Agora `entrada` é só o que não veio do cache, em todas as CLIs.
- **medium — patch:** o resultado reaproveitado de uma tentativa anterior contava uma execução falsa com 0 s de duração. Novo campo aditivo `Reaproveitado`, preenchido só nesse caminho; com ele, `medirIA` não conta nada. Coberto por teste de activity e de workflow.
- **medium — patch:** modelos com sufixo (ex.: `[1m]`) viravam `desconhecido`. Agora o parser usa `canonicalModel` quando existe, e o teste de activity cobre o caso.
- **low — patch:** no Gemini, `thoughts` (cobrado como saída) era ignorado. Agora soma à saída. O formato segue não verificado.
- **gap — patch:** faltava teste de que `ExecutarSkill` preenche o consumo. Novo subteste "consumo da saída" com CLI falsa.
- **gap — patch:** faltava teste do consumo no planejamento. Novo teste `TestMetricasConsumoIAPlanejamento`.
- **low — patch:** a documentação não listava os valores de `status`, nem dizia que conta uma execução por chamada.
- **medium — defer:** o consumo das tentativas com falha se perde. Exige levar o consumo nos detalhes do erro. Limite documentado.
- **gap — defer:** nenhum teste de cancelamento durante a activity.
- **false:** "o `cache_write_input_tokens` do Codex é inventado". A saída real do codex 0.163 traz esse campo.
- **false:** "falta teste de replay". Métrica não gera comando, os históricos de replay passam, e o campo novo é opcional no JSON.
- **false:** "nada consome as séries". Isso é escopo da 6/6.
- **low — rejeitado:** `turnos` é guardado sem métrica, `num_turns` se perde quando a resposta é longa, turnos do Codex antigos saem da cauda, chave aninhada no decoder, estouro de int64 no custo, e o alias `errImpl`. São casos raros ou estéticos, cuja correção acrescentaria ramos.

## Verification

**Commands:**
- `make worker-test` -- expected: verde (inclui replay)
- `make worker-lint` -- expected: verde
