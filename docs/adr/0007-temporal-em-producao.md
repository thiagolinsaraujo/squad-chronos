# ADR 0007 — Temporal em produção

- **Status:** Proposto
- **Data:** 2026-11-14

## Contexto

O compose de `infra/temporal/` serve a uma máquina de desenvolvimento ou a uma squad pequena (ADR 0005) e não é ambiente de produção: um nó, sem alta disponibilidade, sem autenticação e sem backup. O ADR 0005 deixou a escolha para a arquitetura. A fábrica roda poucos workflows longos (uma story leva de minutos a horas), então o volume de ações é baixo; o que pesa é disponibilidade, histórico e controle de acesso para squads de vários países.

## Opções consideradas

| Critério | Temporal Cloud | Self-hosted com Helm (Kubernetes) |
|---|---|---|
| Operação | Do fornecedor | Da equipe: upgrades, schema, banco, capacidade |
| Custo | Por ação e armazenamento; baixo no volume da fábrica | Cluster, banco gerenciado e horas de operação |
| Acesso | mTLS ou API key por namespace, SSO | A montar (mTLS, proxy, autorização) |
| Dados | Na nuvem do fornecedor, na região escolhida | Dentro da própria rede |
| Search attributes | Suportados | Suportados |

## Decisão proposta

**Temporal Cloud**, com um namespace por ambiente (`chronos-prod`, `chronos-homolog`), enquanto não houver exigência de manter os históricos dentro da própria rede. Os históricos carregam prompts, saídas de gate e resumos de revisão; se isso não puder sair da rede, a alternativa é o chart oficial do Temporal em Kubernetes com Postgres gerenciado.

Nos dois casos:

- os workers rodam na infraestrutura da squad, nas imagens de `infra/workers/`, um deployment por fila;
- o worker precisa aceitar TLS e API key (hoje o `chronos-worker` só conecta sem autenticação);
- o setup de namespace e search attributes (`infra/temporal/scripts/setup-namespace.sh`) é reaplicado no ambiente novo.

## Pendências para aceitar

1. Confirmar se prompts e saídas de gate podem ficar em serviço externo.
2. Estimar o custo com o volume de uma sprint real.
3. Implementar TLS e API key no `chronos-worker` e no `chronos fabrica`.

## Consequências

- Até a decisão, a fábrica roda só no ambiente local do instalador.
- O contrato de search attributes e os nomes do ADR 0006 não mudam com a escolha.
