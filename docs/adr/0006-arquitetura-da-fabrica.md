# ADR 0006 — Arquitetura da fábrica: workflows, activities e contratos

- **Status:** Aceito
- **Data:** 2026-11-14

## Contexto

Os ADRs 0003 e 0004 definiram o que a fábrica faz e deixaram nomes como proposta "até a arquitetura". Nomes de workflow, activity, signal e task queue são contrato (`docs/temporal/guia-temporal.md`, seção 4): depois de publicados, mudar exige ADR. Este ADR fecha esses nomes e registra as decisões de desenho tomadas na implementação do worker `workers/fabrica`.

## Decisão

### Um worker, várias filas

O binário `chronos-worker` (`workers/fabrica/`, Go, ADR 0002) atende:

| Task queue | Registra | Precisa de |
|---|---|---|
| `chronos-orquestracao` | Só workflows | Nada: sem credenciais e sem toolchains |
| `ia-claude`, `ia-codex`, `ia-gemini` | Só activities | A CLI da fila, Git e as toolchains dos gates |
| `ia-<cli>-<ambiente>` (ex.: `ia-claude-macos`) | Só activities | O mesmo, em uma máquina com o ambiente |

Em uma máquina de desenvolvimento, um processo atende tudo. Em produção, um processo por fila. A fila com ambiente confirma a proposta do ADR 0004: o pacote de ecossistema declara `ambiente_worker` no frontmatter, o perfil leva isso ao workflow, e o workflow só acrescenta o sufixo à fila. Nenhum workflow olha linguagem.

### Workflows

| Workflow | ID | Papel |
|---|---|---|
| `OnboardingProjetoWorkflow` | `onboarding-<projeto>` | Fase 0: detecta, propõe o perfil, espera confirmação, grava perfil, pacotes e overrides do BMAD |
| `PlanejamentoWorkflow` | `planejamento-<projeto>` | Fases 1 a 3: um skill BMAD por passo, com aprovação humana e ciclo de ajustes |
| `SprintWorkflow` | `sprint-<projeto>` | Seleciona a próxima story e a executa como filho; checkpoints, escalonamento e triagem do adiado |
| `StoryWorkflow` | `story-<projeto>-<story>` | Implementação → gates → revisão → integração |

O `SprintWorkflow` executa uma story por vez, na ordem do planejamento, porque cada story parte do que a anterior entregou. Ele usa continue-as-new quando o servidor sugere.

### Activities

| Activity | Papel | Idempotência |
|---|---|---|
| `CarregarPerfil` | Lê `.chronos/projeto.yaml` no commit atual | Leitura |
| `DetectarEcossistema` | Sugere o perfil pelos marcadores | Leitura |
| `GravarPerfil` | Valida e grava perfil, pacotes e overrides do BMAD | Conteúdo igual não regrava |
| `PrepararWorktree` | Cria ou reencontra o worktree do ramo | Caminho e ramo determinísticos |
| `ExecutarSkill` | Roda um skill BMAD na CLI da fila | Ver abaixo |
| `PublicarRamo` | Commit do que ficou pendente e push, se houver remoto | Sem mudança, sem commit |
| `ExecutarVerificacoes` | Roda os gates dos componentes afetados | Comandos só leem e compilam |
| `AtualizarComBase` | Incorpora o branch base ao ramo; em conflito, desfaz | Base já contida não faz nada |
| `IntegrarWorktree` | Fast-forward local ou pull request | PR existente é reaproveitado |
| `RemoverWorktree` | Apaga o worktree e o ramo já integrado | Ausente não é erro |
| `SelecionarProximaStory` | Próxima story do `stories.yaml` ou do `sprint-status.yaml` | Leitura |
| `AtualizarStatusStory` | Marca a story no `sprint-status.yaml` | Status igual não regrava |
| `ReabrirStory` | Devolve um spec `blocked` a `draft` | Só altera spec bloqueado |
| `RegistrarAdiados` | Acrescenta o trabalho adiado ao `deferred-work.md` | Seção por story |

`DetectarEcossistema` e `ExecutarVerificacoes` confirmam os nomes propostos no ADR 0004.

### Signals e query

| Nome | Tipo | Payload |
|---|---|---|
| `decidir` | Signal | `{acao: aprovar\|retomar\|devolver, comentario, autor, conteudo}` |
| `alterarRoteamento` | Signal | `{planejamento, implementacao, revisao, permitirMesmaCli}` |
| `estado` | Query | Etapa, iteração, roteamento, pendência e histórico resumido |

Toda pausa humana é a etapa `aguardando-humano` com uma pendência que lista as ações aceitas. Uma decisão fora da lista é ignorada, e decisões enviadas antes da pausa são descartadas. O estado carrega **códigos de mensagem** (`fabrica.motivo.*`, `fabrica.evento.*`), não texto: quem apresenta traduz pelo catálogo em `comum/i18n/locales/`, no idioma de quem lê.

### Ciclo da story

1. **Implementação:** `bmad-build-auto` na fila de implementação. O primeiro despacho usa pasta+id (`stories.yaml`), o arquivo de spec ou a chave do sprint.
2. **Verificação:** os gates rodam na mesma fila. A fábrica descobre os componentes afetados pelos arquivos alterados quando a story não os informa.
3. **Gate vermelho** volta para a implementação com a saída do comando no prompt e conta no limite de iterações (`politicas.limite_iteracoes`).
4. **Revisão:** `bmad-code-review` em outra CLI, só com gates verdes. O revisor não altera o repositório. Achados `patch` voltam para a implementação; `decision-needed` pausa para uma pessoa; `defer` vira trabalho adiado.
5. **Integração:** o ramo incorpora o branch base. Se a base trouxe commits, os gates rodam de novo antes da entrega. Conflito pausa para uma pessoa.
6. **Escalonamento:** no limite de iterações, quando a IA bloqueia e quando a CLI falha, o workflow pausa. `retomar` concede novas iterações e leva o comentário ao prompt; `aprovar` segue com o que existe; `devolver` encerra com a etapa `devolvida`.

A etapa `falhou` fica para o que não tem conserto por decisão humana dentro do workflow: entrada inválida, perfil ausente ou inválido.

### Resultado de um skill

A activity lê o resultado, nesta ordem:

1. **Arquivo de resultado:** um JSON em `.chronos/tmp/` do worktree, com o caminho passado no prompt e na variável `CHRONOS_RESULTADO`. A pasta é ignorada pelo Git por `info/exclude`, sem tocar no `.gitignore` do produto. O `bmad-build-auto` grava o arquivo pelo `on_complete`, que o onboarding configura em `_bmad/custom/bmad-build-auto.toml`.
2. **Spec da story:** o `status` do frontmatter (`done` ou `blocked`) e a `Blocking condition`.
3. **Sem evidência:** erro, se a CLI saiu com código diferente de zero; senão `bloqueado`, exceto em uma correção, que segue para os gates.

O nome do arquivo deriva do workflow e da activity. Uma nova tentativa que encontra o arquivo devolve o resultado sem rodar a IA de novo. Com `MaximumAttempts: 2`, heartbeat a cada 20 s e `StartToCloseTimeout` de 3 h, isso atende às restrições do ADR 0003 para activities não idempotentes.

### Isolamento e integração

- Um ramo `chronos/story-<id>` e um worktree em `CHRONOS_HOME/worktrees/<projeto>/` por story.
- `repositorio` na entrada é um caminho local ou uma URL Git. A URL é clonada em `CHRONOS_HOME/repos/`.
- Workers em máquinas diferentes se sincronizam pelo remoto: `PublicarRamo` faz push e `PrepararWorktree` faz fast-forward. Em uma máquina só, compartilham o worktree.
- Integração `merge`: fast-forward do branch base local, nunca push. Integração `pr`: push do ramo e pull request com `gh`. Vazio escolhe `pr` quando há remoto e `gh`.
- Nada com efeito externo além do push do ramo e do PR roda automaticamente (regra 4 dos gates).

### Execução não assistida das CLIs

| CLI | Opções padrão |
|---|---|
| `claude` | `-p --output-format json --dangerously-skip-permissions` |
| `codex` | `exec --json --sandbox workspace-write -` |
| `gemini` | `--output-format json --skip-trust --approval-mode yolo -p` |

Sem aprovação automática o `bmad-build-auto` não consegue rodar os próprios scripts nem os testes. O isolamento vem do worktree e, em produção, do container ou da VM do worker (`infra/workers/`). `CHRONOS_ARGS_<CLI>` substitui as opções.

## Consequências

- Os nomes acima são contrato. O teste de replay (`workers/fabrica/tests/testdata/`) e o `workflowcheck` rodam no CI.
- O worker exige a versão de Go que o SDK do Temporal pede (hoje 1.26). O instalador e o módulo comum seguem em 1.22+.
- O instalador não depende do SDK: `chronos fabrica` fala com a API HTTP e repete as constantes do contrato em `installer/internal/painel/comandos.go`. Mudar um nome exige mudar os dois lados.
- `spec_checkpoint` do `stories.yaml` não é atendido: o `bmad-build-auto` planeja e implementa na mesma execução. `done_checkpoint` é atendido pelo `SprintWorkflow`.
- **Risco ainda aberto (ADR 0003):** subagentes no Codex e no Gemini não foram validados com uma story real. O padrão continua sendo implementação em `ia-claude`. Se uma CLI não tiver subagentes, o `bmad-build-auto` termina `blocked` com `no subagents`, e a story pausa para uma pessoa, sem dano.
- Métricas do SDK (Prometheus) e tracing nos workers ficam para depois; hoje a aba Saúde do painel mostra as métricas do servidor (emenda de 2026-11-20 do ADR 0005).
