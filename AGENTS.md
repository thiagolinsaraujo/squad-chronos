# squad-chronos

Projeto orquestrado com **Temporal** e desenvolvido com o método **BMAD v6** (instalado em `_bmad/`).

## Fluxo BMAD

Em dúvida sobre o próximo passo, use o skill `bmad-help`. Ordem padrão:

1. Análise: `bmad-product-brief` (ou `bmad-brainstorming`)
2. Planejamento: `bmad-prd` → `bmad-ux` (se houver interface)
3. Solução: `bmad-architecture` → `bmad-create-epics-and-stories` → `bmad-sprint-planning`
4. Implementação: `bmad-build` por story → `bmad-code-review`

A orquestração automatizada desse fluxo é feita pelo Temporal, não pelo bmad-loop (ADR 0003). Não execute `bmad-loop-setup`.

Artefatos vão para `_bmad-output/` (planejamento, implementação e testes). Documentação permanente vai para `docs/`.

ADR só para decisão difícil de reverter: contrato, stack, orquestrador, política de segurança ou de qualidade, estilo de arquitetura (ADR 0010). Cabe em uma página; desenho vai para `docs/fabrica/` ou `docs/squad/`, e decisão reversível vai para uma linha em `docs/decisoes.md`. Nos produtos, ADR só para mudar a stack, migrar a arquitetura ou mudar contrato público.

## Regras Temporal

- Antes de escrever ou revisar código de workflow/activity, leia `docs/temporal/guia-temporal.md`.
- Workflows são determinísticos: sem I/O, relógio, aleatórios ou concorrência nativa. Efeitos colaterais só em activities idempotentes.
- Mudança em workflow existente exige versionamento e teste de replay.
- Nomes de workflows, activities, signals e task queues são contrato entre linguagens; não renomeie sem ADR.
- SDK dos workers: **Go** (`go.temporal.io/sdk`, ADR 0002). Determinismo sem sandbox: use só APIs do SDK para tempo, aleatórios, concorrência e timers; `workflowcheck` no lint; teste de replay a cada mudança de workflow.

## Ecossistemas dos produtos

A fábrica é agnóstica à stack do produto (ADR 0004). Não confunda a linguagem da fábrica (SDK dos workers, ADR 0002) com a do produto.

- Estrutura da squad, fases e gates: `docs/squad/README.md`.
- Pacotes por ecossistema (comandos de gate, convenções, checklist): `docs/ecossistemas/`.
- Catálogo de arquiteturas e regra de escolha: `docs/arquitetura/padroes.md`.
- Cada produto declara componentes, ecossistema e arquitetura em `.chronos/projeto.yaml` (`docs/squad/perfil-do-projeto.md`).
- Nenhum workflow decide com base em linguagem. Suportar uma stack nova é criar um pacote, não mudar workflow.

## Comandos

- `make chronos`: compila o instalador em `bin/chronos` (ADR 0005); `make chronos-test` roda vet e testes
- `bin/chronos install` → `bin/chronos guia`: instala e guia o ambiente local (ver `installer/README.md`)
- `bin/chronos painel --abrir`: painel com as abas Quadro, Fluxo, Saúde, IA e Qualidade (métricas do Temporal e da fábrica, lidas do Prometheus em 127.0.0.1:8235); `--demo` para dados de exemplo
- `make worker`: compila o worker da fábrica em `bin/chronos-worker`; `make worker-test` (unitários, workflows e replay), `make worker-lint` (`workflowcheck`), `make worker-integracao`; `make test` roda tudo
- `bin/chronos-worker` + `bin/chronos fabrica onboarding|planejar|sprint|story|issue|operar|estado|decidir|pendentes`: roda e opera a fábrica (ver `workers/fabrica/README.md`, ADR 0006)
- `make temporal-dev`: servidor local leve (precisa do CLI `temporal`)
- `make temporal-up` / `make temporal-down`: o mesmo compose do instalador, a partir do repositório (exige `.env`, ver `.env.example`)

Mensagens do instalador e do worker ficam em `comum/i18n/locales/` (pt-BR, es-419, en). Nunca escreva texto de usuário direto no código Go: crie a chave nos três catálogos.
Search attributes `Squad`, `Pais`, `Projeto`, `Componente`, `Story` e `Etapa` são contrato (ADR 0005). Todo workflow da fábrica deve atualizar `Etapa` a cada transição, senão a execução não aparece no painel. Exceção: `OperacaoWorkflow`, que não é entrega (ADR 0011).
Funções de `workers/fabrica/domain` são chamadas de dentro de workflows: sem I/O, sem `fmt.Fprintf` em builders e sem iterar mapas. O estado dos workflows guarda códigos de mensagem (`fabrica.motivo.*`, `fabrica.evento.*`), nunca texto.
