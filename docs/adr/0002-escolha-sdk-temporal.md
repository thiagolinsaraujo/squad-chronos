# ADR 0002 — Escolha do SDK Temporal

- **Status:** Proposto (decidir na fase de arquitetura, antes da primeira story de implementação)
- **Data:** 2026-10-23

## Contexto

O projeto foi estruturado de forma agnóstica de linguagem. Os SDKs suportados são Go, Java, TypeScript e Python, e o Temporal permite workers de linguagens diferentes no mesmo namespace.

## Opções

| Critério | Go | Java / Spring | TypeScript | Python |
|---|---|---|---|---|
| Maturidade do SDK | Alta (SDK de referência) | Alta | Alta | Alta |
| Determinismo | Disciplina manual | Disciplina manual | Sandbox isola o workflow | Sandbox isola o workflow |
| Footprint do worker | Baixo | Alto (JVM) | Médio | Médio |
| Integração com ecossistema existente | | Spring Boot starter | | Data/ML |
| Familiaridade do time | _a preencher_ | _a preencher_ | _a preencher_ | _a preencher_ |

## Decisão

_A preencher pelo arquiteto (Winston / `bmad-architecture`). Pode ser um SDK único ou um por worker; nesse caso, registrar por worker em `workers/<nome>/README.md`._

## Consequências

_A preencher._
