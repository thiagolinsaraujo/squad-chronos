---
title: 'Métricas do painel 2/6: métricas do SDK no worker e na aba Saúde'
type: 'feature'
created: '2026-12-02'
status: 'done'
baseline_commit: '799072b0645e6ea75a3dc9a250935d5bdb74c220'
route: 'dispatch'
review_loop_iteration: 0
context: ['{project-root}/docs/temporal/guia-temporal.md']
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** O painel só enxerga o servidor Temporal. O que acontece dentro do worker (quanto dura cada activity, quais falham, se sobra vaga, quantos pollers estão ativos) não é medido. O ADR 0006 deixou as métricas do SDK "para depois".

**Approach:** O `chronos-worker` passa a expor `/metrics` no formato texto do Prometheus, com um handler próprio da interface `client.MetricsHandler` (sem dependência nova). O Prometheus do compose coleta esse endpoint, e a aba Saúde ganha uma seção de workers. O mesmo handler recebe as métricas da fábrica nas próximas entregas.

## Boundaries & Constraints

**Always:** Endpoint ligado por padrão em `127.0.0.1:8236`, com a flag `--metricas` e a variável `CHRONOS_METRICAS` (vazio desliga). Timers viram histogramas em segundos, com buckets de 5 ms a 7 dias, porque activities de IA duram horas e workflows esperam dias por uma pessoa. A saída é determinística: métricas, séries e rótulos ordenados. Os textos novos vão para os três catálogos. A emenda ao ADR 0006 registra o endpoint, a porta e que os nomes das métricas da fábrica viram contrato.

**Never:** Dependência nova no `go.mod`. Rótulo com dado sensível (prompt, caminho de repositório, credencial). Bloquear o worker se a porta estiver ocupada: o worker avisa e segue sem métricas. Mudar workflow (isso fica para a 3/6).

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Coleta | Worker rodando com activities executadas | `GET /metrics` devolve `temporal_*` com `_bucket`, `_sum`, `_count` e contadores | N/A |
| Porta ocupada | `127.0.0.1:8236` em uso | Worker sobe, avisa no stderr (texto do catálogo) e segue | Sem métricas, sem queda |
| Desligado | `--metricas=""` | Nenhum listener; o SDK usa o handler nulo | N/A |
| Rótulo com aspas ou quebra de linha | Valor de tag com `"` ou `\n` | Escapado no formato texto | N/A |

</frozen-after-approval>

## Code Map

- `workers/fabrica/worker/main.go` -- bootstrap. `client.Dial` recebe `MetricsHandler`; acrescentar a flag e o listener HTTP.
- `~/go/pkg/mod/go.temporal.io/sdk@v1.51.0/internal/common/metrics/handler.go` -- interface `Handler` (WithTags, Counter, Gauge, Timer). Exposta como `client.MetricsHandler`.
- `infra/temporal/observabilidade/prometheus.yml` -- só o job `temporal` hoje. Acrescentar o job `chronos-worker` em `host.docker.internal:8236`.
- `infra/temporal/docker-compose.yml` -- serviço `prometheus`. Precisa de `extra_hosts: host.docker.internal:host-gateway` para funcionar no Linux.
- `installer/internal/painel/prometheus.go` e `estatico/painel.js` -- definições e listas da Saúde (story 1/6). Os textos ficam em `servidor.go` (`chavesPagina`) e nos catálogos.
- `docs/adr/0006-arquitetura-da-fabrica.md`, `docs/fabrica/arquitetura.md`, `workers/fabrica/README.md`, `infra/workers/README.md` -- documentação.

## Tasks & Acceptance

**Execution:**
- [x] `workers/fabrica/metricas/prometheus.go` -- registro thread-safe que implementa `client.MetricsHandler`, mais um `http.Handler` no formato texto 0.0.4 -- sem dependência nova
- [x] `workers/fabrica/metricas/prometheus_test.go` -- formato, ordenação, escape, WithTags sobrepondo tags, buckets e concorrência
- [x] `workers/fabrica/worker/main.go` -- flag, listener, handler no `client.Dial`, aviso de porta ocupada
- [x] `comum/i18n/locales/*.json` -- flag e aviso do worker; textos da seção Workers do painel
- [x] `infra/temporal/observabilidade/prometheus.yml` e `docker-compose.yml` -- job e `extra_hosts`
- [x] `installer/internal/painel/{prometheus.go,servidor.go,estatico/painel.js}` -- números e gráficos dos workers
- [x] docs -- emenda ao ADR 0006, arquitetura, READMEs

**Acceptance Criteria:**
- Given um worker rodando, when uma activity termina, then `/metrics` mostra `temporal_activity_execution_latency_bucket` com o rótulo `activity_type`.
- Given o Prometheus do compose, when o worker roda no host, then o job `chronos-worker` aparece como alvo.
- Given a aba Saúde, when há dados do worker, then aparecem a duração p95 por activity, as falhas por activity, as vagas livres por tipo de worker e os pollers.

## Implementation Notes

- Checkpoint 1 dado por antecipação: o usuário pediu "faça tudo" e escolheu as seis entregas em sequência, sem parar.

## Review Triage Log

Camadas: Blind Hunter, Edge Case Hunter e Verification Gap. As correções foram aplicadas por mim, sem reabrir o subagente de implementação.

- **medium — patch:** a orientação para Linux mandava usar `0.0.0.0`, o que abria o `/metrics` sem autenticação na rede. Agora recomenda o IP da bridge (`172.17.0.1`) e avisa contra `0.0.0.0`. O README de containers explica que `0.0.0.0` dentro do container não publica a porta no host.
- **medium — patch:** com zero alvos coletados, a seção Workers ficava vazia sem alerta, e no Linux esse é o caso padrão. O número `w_workers` agora acende quando vale zero.
- **low — patch:** dois workers na mesma máquina disputam a porta 8236 e o segundo fica sem métricas. O README agora explica que cada um precisa de uma porta e de um alvo.
- **low — patch:** os títulos "por worker" somavam todas as instâncias. Viraram "por fila", e o texto dos pollers diz "zero em uma fila".
- **low — patch:** chaves de rótulo que colidem depois de saneadas davam resultado não determinístico. Agora vale a menor chave original, com teste.
- **low — patch:** `Timer.Record` aceitava duração negativa e corrompia o primeiro bucket e a soma. Agora ignora, com teste.
- **gap — patch:** faltava teste do padrão com `CHRONOS_METRICAS` ausente. O teste agora exige `127.0.0.1:8236`.
- **gap — defer:** nenhum teste prova que o handler passado ao `client.Dial` é o registro servido. Exige um helper testável.
- **maybe-false — defer:** instalações existentes talvez precisem recriar o Prometheus para pegar o job e o `extra_hosts`.
- **low — defer:** a regra de não pôr dado sensível em rótulo não é aplicada pelo código. Entra na 3/6.
- **false:** "a PromQL pode não bater com os rótulos do SDK". `NamespaceTagName = "namespace"` está no SDK v1.51.0, e a sonda ao vivo mostrou `activity_type`, `worker_type` e `task_queue`.
- **low — rejeitado:** nome de contador terminado em `_bucket`, `_sum` ou `_count` colidindo com um histograma. Os nomes do SDK não colidem, e a proteção acrescentaria um ramo.
- **low — rejeitado:** endereço malformado aparece como aviso genérico. O aviso já inclui o texto do erro.
- **low — rejeitado:** corrida de porta no teste do endpoint. É rara, e a correção exige refatorar o helper.
- **low — rejeitado:** custo por chamada e lock global no registro. O custo é pequeno (map, poucas tags), a coleta é rápida a cada 15 s, e o cache seria complexidade nova.
- **low — rejeitado:** gauges que nunca somem e falta de teto de cardinalidade. Quando o worker para, o processo some, e a cardinalidade fica para a 3/6.
- **low — rejeitado:** falta de teste para o `HEAD` e para a flag sobrepondo a variável. É comportamento padrão de `flag` e `net/http`.
- **low — rejeitado:** nomes do SDK podem mudar numa atualização. Isso fica coberto quando o SDK for atualizado e a sonda rodar de novo.
- **low — rejeitado:** falta de linhas `# HELP`. São opcionais no formato.

## Verification

**Commands:**
- `make worker-test` -- expected: verde
- `make worker-lint` -- expected: verde
- `make chronos-test` -- expected: verde
- Sonda contra `temporal server start-dev` -- expected: `/metrics` com `temporal_activity_execution_latency_bucket`
