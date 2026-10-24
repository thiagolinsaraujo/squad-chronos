# ADR 0001 — Temporal como motor de orquestração

- **Status:** Aceito
- **Data:** 2026-10-23

## Contexto

O squad-chronos precisa coordenar processos de longa duração, com etapas que falham, dependem de sistemas externos e exigem retentativas, compensação e visibilidade do estado de cada execução.

## Decisão

Usar **Temporal** como motor de workflows duráveis. A lógica de orquestração fica em workflows determinísticos e os efeitos colaterais em activities idempotentes, seguindo `docs/temporal/guia-temporal.md`.

## Consequências

- Estado, retentativas, timers e histórico ficam a cargo do Temporal, sem tabelas de controle ou schedulers próprios.
- O time precisa respeitar as regras de determinismo e versionamento de workflows.
- Dependência operacional de um cluster Temporal (self-hosted ou Temporal Cloud), a ser definida na arquitetura.
- Workers podem ser escritos em SDKs diferentes; a escolha é registrada no ADR 0002.
