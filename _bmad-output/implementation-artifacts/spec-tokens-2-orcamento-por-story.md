---
title: 'Orçamento de custo por story'
type: 'feature'
created: '2026-12-04'
status: 'done'
baseline_commit: 'dac970a3f423ed7279b28f1d10081c9c0332f9e7'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/docs/temporal/guia-temporal.md'
  - '{project-root}/AGENTS.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** O único teto de uma story hoje é o limite de iterações. Uma story que gasta muito por iteração (contexto grande, muitos turnos) consome sem limite antes de alguém perceber. A fábrica já mede o custo de cada execução de CLI, mas não age sobre ele.

**Approach:**
- A entrada do `StoryWorkflow` ganha um teto opcional em USD. O `SprintWorkflow` o repassa a cada story, e o CLI o recebe por `--orcamento` em `fabrica story` e `fabrica sprint`.
- O workflow soma o custo de cada execução de CLI da story.
- Antes de uma nova execução de IA (implementação, correção ou revisão), se o gasto já atingiu o teto, a story pausa para decisão humana com o motivo `fabrica.motivo.orcamento`.

## Boundaries & Constraints

**Always:**
- **Teto opcional:** zero ou ausente significa sem teto, e o comportamento fica idêntico ao de hoje.
- **Opções da pausa:** só `retomar` e `devolver`, sem `aprovar`. Aprovar por orçamento integraria código que não passou pelos gates nem pela revisão, o mesmo problema da F2.
- **`retomar`:** concede mais um teto inteiro, do mesmo valor, somado ao atual, e leva o comentário ao prompt como hoje.
- **Detalhe da pendência:** o gasto e o teto como dado (`12.34/10.00 USD`), sem frase.
- **Teto só em USD (decisão de 2026-12-04):** execuções sem custo informado (Codex e, por ora, Gemini) não somam, e a limitação fica documentada. Spec mantida inteira, mesmo acima de 1.600 tokens, por decisão da mesma data.
- **Regras do repositório:** workflow determinístico, `domain` sem I/O e sem iterar mapas, textos nos três catálogos e estado com códigos, não texto.

**Never:**
- não mudar nomes de workflow, activity, signal ou fila;
- não mexer no limite de iterações;
- não ler orçamento do perfil `.chronos/projeto.yaml` nesta entrega;
- não tentar estimar custo de Codex e Gemini.

## I/O & Edge-Case Matrix

| Cenário | Entrada / estado | Esperado | Tratamento |
|---|---|---|---|
| Sem teto | `orcamentoUsd` 0 ou ausente | Nenhuma pausa por orçamento | — |
| Dentro do teto | Gasto 3,00, teto 10,00 | Segue normalmente | — |
| Teto atingido antes da correção | Gasto 10,50, teto 10,00, gate vermelho | Pausa `fabrica.motivo.orcamento` antes de chamar a CLI | `retomar`: teto 20,00 e segue. `devolver`: etapa `devolvida`, motivo orçamento |
| Teto atingido antes da revisão | Gates verdes, gasto acima do teto | Pausa antes da revisão | Igual à linha anterior |
| Execução sem custo | Codex ou Gemini, `custoUsd` 0 | Não soma ao gasto | Limitação documentada |
| Teto inválido no CLI | `--orcamento -1` | Erro de uso, workflow não inicia | Mensagem nos três idiomas |
| Execução antiga | Histórico sem o campo | Replay idêntico | — |

</frozen-after-approval>

## Code Map

- `workers/fabrica/domain/contrato.go` -- `EntradaStory` (l. 163) e `EntradaSprint` (l. 198) ganham `OrcamentoUSD float64 json:"orcamentoUsd,omitempty"`. `ConsumoIA.CustoUSD` (l. 426) é a fonte do custo.
- `workers/fabrica/domain/mensagens.go` -- novo `MotivoOrcamento = "fabrica.motivo.orcamento"`, ao lado de `MotivoLimite`.
- `workers/fabrica/domain/` -- funções puras `CustoDoConsumo([]ConsumoIA) float64` e `DetalheOrcamento(gasto, teto float64) string`. Ficam sem I/O, porque o workflow as chama.
- `workers/fabrica/workflows/story.go` -- `rodarStory` (l. 63):
  - copiar o padrão de `escalar` (l. 106) e do teste `iteracao >= orcamento` (l. 121);
  - somar o custo depois das chamadas de `ExecutarSkill` de implementação (l. ~150) e de revisão (l. ~241), ao lado de `x.medirIA`;
  - checar o teto no início de `faseImplementar` e antes da chamada de revisão;
  - `x.aguardar` (`comum.go:173`) já registra a pendência e a métrica `chronos_pendencias` com o motivo.
- `workers/fabrica/workflows/sprint.go:110` -- repassar `OrcamentoUSD` na entrada da story filha, como `LimiteIteracoes`.
- `installer/internal/cli/fabrica.go` -- flag `--orcamento` (float64) ao lado de `--limite` (l. 106). Ela vai para `entrada["orcamentoUsd"]` em `sprint` (l. 175) e `story` (l. 181). Valor negativo é erro de uso.
- `comum/i18n/locales/{pt-BR,es-419,en}.json` -- chaves `fabrica.motivo.orcamento`, `fabrica.flag.orcamento` e a do erro de valor inválido.
- **Não mudar:** os ramos de `GetVersion` existentes, o limite de iterações, os nomes de contrato e o `Pendencia` (o detalhe já é texto livre de dados).
- **Versionamento:** o comportamento novo só acontece com `OrcamentoUSD > 0`, que nenhuma execução existente tem. O replay dos históricos atuais continua idêntico, então não precisa de `GetVersion`. A justificativa vai nas notas.
- **Docs:**
  - `docs/fabrica/arquitetura.md`, item 6 (escalonamento);
  - `workers/fabrica/README.md`;
  - `installer/README.md`, na lista de comandos `fabrica`;
  - `docs/decisoes.md`, uma linha (decisão reversível, ADR 0010).
  - Seção 6 do `docs/guia-de-adocao.md`, só se o PR #5 já estiver no `main`.

## Tasks & Acceptance

**Execution:**
- [x] `workers/fabrica/domain/contrato.go`, `mensagens.go` e novo arquivo de orçamento -- campo, motivo, `CustoDoConsumo` e `DetalheOrcamento`, com testes -- base pura e testável.
- [x] `workers/fabrica/workflows/story.go` -- somar e checar o teto, pausar com `retomar`/`devolver` -- o comportamento.
- [x] `workers/fabrica/workflows/sprint.go` -- repassar o teto -- sprint com orçamento.
- [x] `workers/fabrica/tests/workflows_test.go` -- cenários da matriz (sem teto, teto antes da correção com retomar, teto antes da revisão com devolver, sprint repassa) e replay -- regressão.
- [x] `installer/internal/cli/fabrica.go` e teste -- `--orcamento`, validação -- entrada pelo CLI.
- [x] `comum/i18n/locales/*.json` -- três chaves nos três catálogos -- regra de i18n.
- [x] Docs listados no Code Map -- descrever o teto e a limitação de Codex e Gemini.

**Acceptance Criteria:**
- Given uma story com teto, when o gasto atinge o teto, then nenhuma chamada nova de CLI acontece até uma pessoa decidir.
- Given a pausa por orçamento, when `chronos fabrica estado <id>` mostra a story (o `pendentes` lista as execuções e aponta para o `estado`), then o motivo aparece traduzido e as opções são só `retomar` e `devolver`.
- Given o painel, when há pausas por orçamento, then elas aparecem em pendências e escalonamentos com o motivo `fabrica.motivo.orcamento`, sem mudança nos nomes de métrica.

## Implementation Notes

- **Sem `GetVersion`:** o comportamento novo só acontece com `OrcamentoUSD > 0`. Nenhuma execução existente tem o campo, então `OrcamentoEsgotado` é sempre falso no replay delas e nenhum comando novo entra no histórico. A soma do custo não gera comando. `TestReplay` passa com os três históricos atuais.
- **Onde checa:** em `faseImplementar`, depois do teste do limite de iterações e antes de `iteracao++`. Assim um `aprovar` no limite não passa pela checagem, porque não chama CLI. Também no início de `faseRevisar`. Os retornos de IA com erro e de story bloqueada voltam para `faseImplementar` e passam pela checagem de novo.
- **Pausa própria, não `escalar`:** `escalar` estende o limite de iterações quando `orcamento <= iteracao`, o que pode acontecer antes da revisão na última iteração. A pausa por orçamento usa `x.aguardar` direto e só leva o comentário para `orientacao`, sem mexer no limite.
- **Retomar com gasto acima de dois tetos:** a checagem roda em laço. Se uma execução passou muito do teto (gasto 25, teto 10), `retomar` leva o teto a 20 e a story pausa de novo com `25.00/20.00 USD`. A regra "antes de nova execução, gasto atingiu o teto, pausa" vale sem exceção.
- **`OrcamentoEsgotado`:** terceira função pura, além das duas do Code Map. Concentra a regra "teto zero ou negativo é sem teto".
- **CLI:** além de negativo, `NaN` e `Inf` (aceitos por `flag.Float64`) também são erro de uso.
- **`chronos fabrica pendentes`:** hoje só lista ID, tipo, projeto e story. O motivo traduzido e as opções aparecem em `chronos fabrica estado <id>`, para onde `pendentes` aponta. Não mudei `pendentes`, porque o Code Map não o inclui.
- **`docs/guia-de-adocao.md`:** não existe no `main` (o PR #5 não foi integrado), então ficou sem mudança.
- **Replay com orçamento:** não há histórico exportado de uma execução com `orcamentoUsd`, porque isso precisa de um servidor real. Os caminhos novos estão cobertos pelos testes de workflow.

## Spec Change Log

- **2026-12-04, verificação da implementação.** O segundo critério de aceite citava `chronos fabrica pendentes`. Esse comando lista as execuções pela visibilidade do Temporal, sem consultar cada uma, e nunca mostrou o motivo de nenhuma pausa. O critério passou a citar `chronos fabrica estado <id>`, que é onde motivo e opções aparecem, e não houve mudança no `pendentes`. Mostrar o motivo no `pendentes` exigiria uma consulta por execução, para todos os motivos, e fica fora desta spec.

## Review Triage Log

Revisores: Blind Hunter (BH), Edge Case Hunter (ECH) e Verification Gap (VG).

| Achado | Veredito | Evidência ou destino |
|---|---|---|
| BH1, ECH1/2/3/7/8: o custo de tentativas que falham ou são retentadas não soma | medium | É anterior a esta spec, a mesma causa já registrada para as métricas: `ExecutarSkill` não devolve consumo com erro. Defer. A limitação foi documentada. |
| BH2, ECH4: a pausa por orçamento apaga o comentário da pausa por limite | medium | Confirmado: `conferirOrcamento` sobrescreve `orientacao` com o comentário vazio. Patch e teste. |
| BH3: o gasto não aparece no `estado` | low | Real, mas é recurso novo (query, CLI e i18n). Defer. |
| BH4: `orcamento` local significa o limite de iterações | low | Confirmado, ao lado do conceito novo. Patch: renomeado para `limiteAtual`. |
| BH5, VG2/VG3: caminhos sem teste (custo da revisão, laço acima de dois tetos, devolver antes da correção) | medium | Confirmado pelo VG, que removeu a soma da revisão e trocou o `for` por `if`, e a suíte continuou verde. Patch: testes novos. |
| BH6a: o teto vale por execução, e retomar uma story devolvida recomeça do zero | low | Real, porque o gasto não persiste entre execuções. Patch: documentado. |
| BH6b: o detalhe da pausa do sprint mostra o código cru | false | Anterior e igual para todos os motivos (`MotivoStoryDevolvida` com o motivo da filha). Não foi introduzido aqui. |
| BH7: um worker antigo ignora `orcamentoUsd` | low | Real durante a atualização. Patch: documentado que o worker vai antes do CLI. |
| BH8, ECH6: `--orcamento` aceito em `onboarding`/`planejar` sem efeito | low | Confirmado: o FlagSet é compartilhado. Patch: erro de uso fora de `story`/`sprint`. |
| BH9: o teste do CLI não confere a mensagem, e o `aprovar` ignorado não está provado | low | A mensagem vem do mesmo `i18n.T` testado no resto do CLI. O `aprovar` é descartado por `aguardar`, coberto nos testes anteriores. Rejeitado. |
| BH10: chaves de i18n fora de ordem | false | Os catálogos não são ordenados, nem no prefixo `fabrica.`. Conferido nos três. |
| BH11: frontmatter da spec e guia de adoção | low | O estado da spec é ajustado no fim do fluxo. O guia virou defer. |
| ECH5: o comentário da pausa antes da revisão não chega à revisão | low | Hoje o prompt de revisão não recebe orientação em nenhuma pausa. O comentário vale para a próxima correção. Patch: documentado. |
| VG1: `TestSprintRepassaOrcamento` passa mesmo sem o repasse | medium | Confirmado pelo VG removendo o repasse. Patch: flag conferida fora do callback. |

## Verification

**Commands:**
- `make worker-test` -- esperado: unitários, workflows e replay verdes
- `make worker-lint` -- esperado: `workflowcheck` sem achados
- `make chronos-test` -- esperado: vet e testes do instalador verdes
