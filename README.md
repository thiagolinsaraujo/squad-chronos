# squad-chronos

Fábrica de software operada por uma **squad agêntica**: os papéis de analista, PM, UX, arquiteto, dev, revisor e QA são agentes de IA. O fluxo é orquestrado pelo **Temporal**, a qualidade passa por gates objetivos, e as decisões de produto, arquitetura e risco ficam com pessoas.

> Agentes executam. A fábrica orquestra. Pessoas decidem.

## Como funciona

| Peça | O que faz |
|---|---|
| **Papéis (BMAD v6)** | Uma persona por papel, cada uma com escopo, contexto e entregável próprios. Um agente não faz o trabalho de outro. |
| **Fluxo (Temporal)** | Os workflows decidem a etapa, quantas iterações cabem e quando escalar. O modelo executa dentro da etapa. |
| **Gates** | A fábrica roda lint, testes, cobertura e build do produto. Quem diz que está pronto são os gates, e a revisão é feita por outra IA, em outra CLI. |
| **Pessoas** | Aprovam brief, PRD, arquitetura e escalonamentos. Também autorizam deploy, apply e publicação. |

A fábrica é agnóstica à stack do produto. Papéis e fluxo são fixos, e cada produto entra com o próprio contexto: um `.chronos/projeto.yaml` e um pacote de ecossistema com os comandos de gate. Suportar uma stack nova é criar um pacote, não mudar workflow.

## Começar

Requisitos: Docker e Go 1.26+, além de pelo menos uma CLI de IA (Claude Code, Codex ou Gemini) para o worker.

```sh
make chronos                  # compila o instalador em bin/chronos
bin/chronos install           # sobe Temporal, Postgres e Prometheus locais
bin/chronos guia              # mostra e executa o próximo passo pendente
bin/chronos painel --abrir    # painel em http://localhost:8234 (--demo para dados de exemplo)

make worker && bin/chronos-worker            # worker da fábrica
bin/chronos fabrica onboarding <repo>        # coloca um produto na fábrica
bin/chronos fabrica pendentes                # execuções esperando decisão humana
```

O painel tem cinco abas: **Quadro** (cada story na sua etapa), **Fluxo** (lead time e espera), **Saúde** (servidor e workers), **IA** (tokens e custo por CLI e modelo) e **Qualidade** (gates, primeira passada e achados).

## Desenvolvimento

```sh
make test               # tudo: comum, instalador e worker
make chronos-test       # vet e testes do instalador
make worker-test        # unitários, workflows e replay
make worker-lint        # workflowcheck (determinismo dos workflows)
make worker-integracao  # integração com o servidor de teste do Temporal
```

O CI (`.github/workflows/ci.yml`) roda formatação, testes, `workflowcheck`, integração e build em cada PR e em cada push no `main`.

Regras para quem contribui, gente ou agente, estão no [`AGENTS.md`](AGENTS.md). As principais:

- workflows são determinísticos;
- nomes de workflows, activities, signals e task queues são contrato;
- texto de usuário vai nos três catálogos de `comum/i18n/locales/` (pt-BR, es-419, en);
- ADR só para decisão difícil de reverter.

## Estrutura

| Pasta | Conteúdo |
|---|---|
| `installer/` | CLI `chronos`: instalação, guia, `doctor`, painel e comandos da fábrica ([README](installer/README.md)) |
| `workers/fabrica/` | Worker Go: workflows, activities, CLIs de IA, Git e gates ([README](workers/fabrica/README.md)) |
| `comum/` | Código compartilhado, incluindo i18n |
| `infra/` | Compose do Temporal, Prometheus e imagem dos workers |
| `docs/` | Documentação permanente (abaixo) |
| `_bmad/`, `_bmad-output/` | Método BMAD instalado e artefatos de planejamento e implementação |

## Documentação

- [Estrutura da squad](docs/squad/README.md): papéis, fases, gates, roteamento e observabilidade
- [Arquitetura da fábrica](docs/fabrica/arquitetura.md): desenho dos workflows e do worker
- [Guia Temporal](docs/temporal/guia-temporal.md): leitura obrigatória antes de mexer em workflow
- [Ecossistemas](docs/ecossistemas/) e [catálogo de arquiteturas](docs/arquitetura/padroes.md)
- [ADRs](docs/adr/) e [registro de decisões](docs/decisoes.md)
- [Apresentação](docs/apresentacao/): a squad agêntica em 13 slides
- [Guia de adoção](docs/guia-de-adocao.md): o que outra squad Chronos pode trazer daqui, e como

## Situação

- **Epic 1, fábrica confiável:** em andamento. Fecha as falhas de confiança F1 a F7 para que um gate verde valha como prova.
- **Epic 2, segurança do código, evals e tempo de ciclo:** aguarda aprovação do PM.

O plano completo está em [`_bmad-output/planning-artifacts/epics.md`](_bmad-output/planning-artifacts/epics.md).
