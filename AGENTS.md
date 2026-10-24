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

## Regras Temporal

- Antes de escrever ou revisar código de workflow/activity, leia `docs/temporal/guia-temporal.md`.
- Workflows são determinísticos: sem I/O, relógio, aleatórios ou concorrência nativa. Efeitos colaterais só em activities idempotentes.
- Mudança em workflow existente exige versionamento e teste de replay.
- Nomes de workflows, activities, signals e task queues são contrato entre linguagens; não renomeie sem ADR.
- O SDK ainda não foi escolhido: veja `docs/adr/0002-escolha-sdk-temporal.md`. Não assuma uma linguagem antes dessa decisão.

## Comandos

- `make temporal-dev`: servidor local leve (precisa do CLI `temporal`)
- `make temporal-up` / `make temporal-down`: cluster com Postgres via Docker
