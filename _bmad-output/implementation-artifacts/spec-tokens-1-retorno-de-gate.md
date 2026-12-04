---
title: 'Retorno de gate enxuto para a correção'
type: 'feature'
created: '2026-12-04'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:**
- Quando gates falham, a correção recebe a saída de cada gate, cortada em 4.000 bytes pela activity. O conjunto passa depois por um corte de 12 KB (`domain.ContextoGates`).
- Com quatro ou mais gates vermelhos, esse corte final descarta o cabeçalho e os primeiros gates inteiros. A IA corrige uma parte, e os gates sumidos falham de novo na iteração seguinte.
- Além disso, a cauda de 4.000 bytes pode vir ocupada por códigos ANSI, linhas de progresso e linhas repetidas.

**Approach:**
- **Na activity,** a saída de cada gate é limpa antes do corte: sem ANSI, cada linha com `\r` fica só com o texto depois do último `\r`, e linhas iguais consecutivas viram uma só, com a contagem.
- **No workflow,** o `ContextoGates` mantém sempre o cabeçalho e divide o orçamento de 12 KB entre os gates vermelhos. Cada gate guarda a cauda da própria saída.
- A mudança no workflow é versionada com `workflow.GetVersion`. Execuções antigas seguem o comportamento anterior, e o teste de replay cobre isso.

</frozen-after-approval>

## Implementation Notes

**Decisões**
- **A limpeza fica na activity, não no workflow.** A cauda bruta guardada sobe de 4.000 para 16.000 bytes. Ela é limpa com `domain.LimparSaida` e só então cortada em 4.000 bytes. O resultado da activity vai para o histórico, então o replay não muda, e esta parte dispensa `GetVersion`.
- **O orçamento por gate fica no `domain.ContextoGates`,** chamado de dentro do `StoryWorkflow`. Ele foi versionado com `GetVersion("contexto-gates-por-gate", DefaultVersion, 1)`, e o resumo antigo continua como `ContextoGatesLegado`. O `GetVersion` só é chamado no ramo de gate vermelho. Os históricos de `tests/testdata` não passam por esse ramo, então o replay continua verde.
- **Os comandos no título de cada gate são cortados em 300 bytes.** Quando nem os títulos cabem no orçamento (comandos ou componentes enormes, dezenas de gates), os gates que sobram são contados numa linha.

**Surpresa:** cada gate já chegava limitado a 4.000 bytes. **Correção da intenção, apontada na revisão:** o corte de 12 KB começa a derrubar o cabeçalho com **três** gates de saída cheia, e não com quatro, porque três saídas de 4.000 bytes mais cabeçalho e títulos dão cerca de 12,3 KB.

**Arquivos alterados**
- `domain/saida.go` (novo) e `domain/prompt.go`;
- `workflows/story.go`;
- `activities/verificacoes.go`;
- testes em `domain/saida_test.go`, `tests/workflows_test.go` e `activities/verificacoes_test.go`;
- `docs/fabrica/arquitetura.md`.

**O que ficou de fora:** um histórico exportado que passe pelo ramo novo, para o replay. Ele exige uma execução real com gate vermelho e fica registrado em `deferred-work.md`.

**Correções vindas da revisão**
- O orçamento que um gate curto não usa é redistribuído (`dividirOrcamento`).
- Os gates que não cabem são nomeados (`componente/gate`), não só contados.
- A primeira linha de uma cauda cortada no meio é descartada (`semLinhaCortada`).
- A regex ANSI passou a cobrir troca de conjunto de caracteres e escapes de um caractere.
- O comentário do `gatesVermelhos` voltou para o lugar certo.
- Os testes agora cobrem o corte depois da limpeza, a ordem e o orçamento do contexto, e o `OnGetVersion` explícito nas duas versões.

## Review Triage Log

| # | Achado (Blind Hunter) | Veredito | Evidência ou destino |
|---|---|---|---|
| 1 | Comentário de `gatesVermelhos` órfão acima da constante nova | low | Confirmado no `story.go`. Patch. |
| 2 | O replay não cobre a versão nova | medium | Confirmado: `story.json` só tem gates verdes. Defer, já registrado em `deferred-work.md`. Os dois ramos estão cobertos por testes com `OnGetVersion`. |
| 3 | O orçamento de gates curtos é desperdiçado | medium | Confirmado: a cota era fixa por gate. Patch com redistribuição da sobra. |
| 4 | Os gates omitidos não têm nome | medium | Confirmado. Patch: lista `componente/gate`. |
| 5 | O teste da activity não exercita o corte | low | Confirmado: as repetições colapsavam abaixo de 4.000 bytes. Patch com linhas distintas. |
| 6 | A regex ANSI não cobre outros escapes | low | Parcial. Patch para charset e escapes de um caractere. O C1 `\x9b` foi rejeitado porque é byte de continuação em UTF-8 e removê-lo quebraria acentos. O `\b` de spinner foi rejeitado por ser raro com `CI=true`. |
| 7 | Pedaço de linha ou de ANSI no começo da cauda bruta | low | Confirmado: o teste mostrou `…tido`. Patch com `semLinhaCortada`. |
| 8 | A contagem de repetições é parcial | low | Real, mas a correção não compensa. Ficou documentado no comentário de `LimparSaida`. |
| 9 | Spec incompleta, e "quatro ou mais" está errado | low | As notas foram escritas durante a revisão. O número estava errado e foi corrigido nas notas, porque o bloco de intenção é congelado. |
| 10 | Os testes de workflow não checam ordem e orçamento | low | Confirmado. Patch: cabeçalho antes dos gates, teto do orçamento e `OnGetVersion` explícito. |
