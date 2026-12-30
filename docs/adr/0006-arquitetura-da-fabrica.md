# ADR 0006 — Arquitetura da fábrica: workflows, activities e contratos

- **Status:** Aceito
- **Data:** 2026-11-14
- **Enxugado em 2026-12-02 (ADR 0010):** o desenho foi para [`docs/fabrica/arquitetura.md`](../fabrica/arquitetura.md)
- **Emenda proposta:** [ADR 0011](0011-issues-grafo-ataque-e-operacao.md) (workflows, activities e fila novos)

## Contexto

Os ADRs 0003 e 0004 definiram o que a fábrica faz e deixaram nomes como proposta "até a arquitetura". Nomes de workflow, activity, signal e task queue são contrato (`docs/temporal/guia-temporal.md`, seção 4): depois de publicados, mudar exige ADR. Este ADR fecha esses nomes e as decisões de desenho que não se revertem sem custo.

## Decisão

1. **Um worker, várias filas.** O `chronos-worker` (Go, ADR 0002) atende a fila de workflows, sem credenciais nem toolchains, e uma fila de activities por CLI e ambiente. Em desenvolvimento, um processo atende tudo; em produção, um processo por fila. O pacote de ecossistema declara `ambiente_worker` e o workflow só acrescenta o sufixo à fila: nenhum workflow olha linguagem.
2. **Nomes de contrato** (estão em `workers/fabrica/domain/contrato.go` e em `installer/internal/painel/comandos.go`):
   - Task queues: `chronos-orquestracao`, `ia-claude`, `ia-codex`, `ia-gemini`, `ia-<cli>-<ambiente>`.
   - Workflows e IDs: `OnboardingProjetoWorkflow` (`onboarding-<projeto>`), `PlanejamentoWorkflow` (`planejamento-<projeto>`), `SprintWorkflow` (`sprint-<projeto>`), `StoryWorkflow` (`story-<projeto>-<story>`).
   - Activities: `CarregarPerfil`, `DetectarEcossistema`, `GravarPerfil`, `PrepararWorktree`, `ExecutarSkill`, `PublicarRamo`, `ExecutarVerificacoes`, `AtualizarComBase`, `IntegrarWorktree`, `RemoverWorktree`, `SelecionarProximaStory`, `AtualizarStatusStory`, `ReabrirStory`, `RegistrarAdiados`.
   - Signals e query, com os payloads (JSON):

     | Nome | Tipo | Payload |
     |---|---|---|
     | `decidir` | Signal | `{acao: aprovar\|retomar\|devolver, comentario, autor, conteudo}` |
     | `alterarRoteamento` | Signal | `{planejamento, implementacao, revisao, permitirMesmaCli}` |
     | `estado` | Query | Etapa, iteração, roteamento, pendência e histórico resumido |
3. **Uma story por vez,** na ordem do planejamento, como filho do `SprintWorkflow`, porque cada story parte do que a anterior entregou.
4. **Pausa humana** é a etapa `aguardando-humano` com uma pendência que lista as ações aceitas. Uma decisão fora da lista é ignorada, e decisões enviadas antes da pausa são descartadas. `retomar` concede novas iterações e leva o comentário ao prompt; `aprovar` segue com o que existe; `devolver` encerra na etapa `devolvida`. O estado guarda códigos de mensagem (`fabrica.motivo.*`, `fabrica.evento.*`), nunca texto.
5. **Revisão em outra CLI,** só com gates verdes, sem alterar o repositório.
6. **Resultado de skill por arquivo** com nome derivado do workflow e da activity, para que uma nova tentativa não rode a IA de novo (`MaximumAttempts: 2`, heartbeat de 20 s, `StartToCloseTimeout` de 3 h).
7. **Isolamento por ramo e worktree** por story. Nada com efeito externo além do push do ramo e do PR roda sozinho.
8. **CLIs em modo não assistido.** O isolamento vem do worktree e, em produção, do container ou da VM do worker.

## Emenda (2026-11-22): plano de gates incompleto

`ExecutarVerificacoes` recusa sem rodar gate nenhum quando o plano está incompleto (story 1.6, ADR 0008) e devolve um resultado de componente `perfil` e gate `configuracao`. Os campos do payload não mudam. Detalhe em `docs/fabrica/arquitetura.md`.

## Emenda (2026-12-02): métricas do worker

O worker expõe `/metrics` (formato texto do Prometheus) em `127.0.0.1:8236` por padrão, coletado pelo job `chronos-worker`. Nenhum rótulo leva dado sensível (prompt, caminho de repositório, credencial). Detalhe em `docs/fabrica/arquitetura.md`.

## Emenda (2026-12-02): métricas da fábrica

Os workflows emitem métricas `chronos_*` por `workflow.GetMetricsHandler`, que não emite no replay e não gera comando: não há `GetVersion`. Nenhuma activity emite métrica da fábrica. Nomes e rótulos são contrato (constantes em `workers/fabrica/domain/metricas.go`):

| Métrica | Tipo | Rótulos |
|---|---|---|
| `chronos_etapa_transicoes` | counter | `workflow`, `etapa` (etapa em que entrou) |
| `chronos_etapa_duracao` | timer | `workflow`, `etapa` (etapa que terminou) |
| `chronos_pendencias` | counter | `workflow`, `motivo` |
| `chronos_espera_humana` | timer | `workflow`, `motivo` (da pausa até o fim dela, com ou sem decisão) |
| `chronos_decisoes` | counter | `workflow`, `acao` (só decisões válidas) |
| `chronos_encerramentos` | counter | `workflow`, `etapa` (etapa final) |
| `chronos_lead_time` | timer | `workflow`, `etapa` (desde o início do workflow) |
| `chronos_story_iteracoes` | counter (soma) | `resultado` (etapa final da story, só stories que terminam sem erro) |
| `chronos_story_encerradas` | counter | `resultado` (as mesmas stories; divisor da média de iterações) |
| `chronos_story_primeira_passada` | counter | `resultado`: `verde` ou `vermelho` |
| `chronos_gates` | counter | `componente`, `gate`, `status` (valores normalizados: `[a-z0-9._-]`, fora disso `outro`) |
| `chronos_revisao_achados` | counter | `categoria` (`decision-needed`, `patch`, `defer` ou `outra`) |
| `chronos_ia_tokens` | counter | `cli`, `modelo`, `etapa`, `tipo` (`entrada`, `saida`, `cache_leitura`, `cache_escrita`) |
| `chronos_ia_custo_microdolares` | counter | `cli`, `modelo`, `etapa` (USD × 1e6, arredondado) |
| `chronos_ia_execucoes` | counter | `cli`, `etapa`, `status`: `concluido`, `bloqueado`, `mudancas`, `outro` ou `erro` (activity falhou sem cancelamento) |
| `chronos_ia_duracao` | timer | `cli`, `etapa` (`duracaoSegundos` do resultado) |

`workflow` é o tipo do workflow. O registro do worker só aceita, nas métricas `chronos_*`, os rótulos `namespace`, `task_queue`, `workflow_type`, `workflow`, `etapa`, `motivo`, `acao`, `resultado`, `componente`, `gate`, `status`, `categoria`, `cli`, `modelo` e `tipo`; qualquer outro é descartado. Nenhum rótulo leva projeto, story, repositório, autor, comentário ou texto livre. Detalhe em `docs/fabrica/arquitetura.md`.

As métricas `chronos_ia_*` vêm dos campos aditivos `consumo`, `turnos` e `reaproveitado` de `ResultadoSkill`. A entrega das métricas é "pelo menos uma vez" (uma workflow task reexecutada emite de novo). Detalhe em `docs/fabrica/arquitetura.md`.

## Consequências

- Os nomes acima são contrato. O teste de replay (`workers/fabrica/tests/testdata/`) e o `workflowcheck` rodam no CI.
- O worker exige a versão de Go que o SDK do Temporal pede (hoje 1.26). O instalador e o módulo comum seguem em 1.22+.
- O instalador não depende do SDK: `chronos fabrica` fala com a API HTTP e repete as constantes do contrato. Mudar um nome exige mudar os dois lados.
- `spec_checkpoint` do `stories.yaml` não é atendido: o `bmad-build-auto` planeja e implementa na mesma execução. `done_checkpoint` é atendido pelo `SprintWorkflow`.
- **Risco ainda aberto (ADR 0003):** subagentes no Codex e no Gemini não foram validados com uma story real. O padrão continua sendo implementação em `ia-claude`.
- Tracing nos workers fica para depois.
