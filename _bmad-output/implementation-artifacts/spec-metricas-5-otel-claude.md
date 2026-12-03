---
title: 'Métricas do painel 5/6: OpenTelemetry do Claude Code'
type: 'feature'
created: '2026-12-02'
status: 'draft'
route: 'dispatch'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Parte do que o Claude Code mede (tempo ativo, sessões, linhas alteradas, commits e PRs, decisões de ferramenta) não aparece no JSON da execução (4/6).

**Approach:** Ligar a telemetria OpenTelemetry do Claude Code nas CLIs do worker, com envio por OTLP ao Prometheus do compose, sem vazar credenciais nem dado pessoal (F6).

</frozen-after-approval>

## Open Questions

- **A telemetria manda dado pessoal em cada ponto.** Conferido em 2026-12-02 com o Claude Code 2.1.335 e um Prometheus v3.15.1 de teste, já apagado. Com `OTEL_METRICS_INCLUDE_ACCOUNT_UUID=false`, as séries ainda chegam com os rótulos `user_email`, `organization_id`, `user_id` (hash), `anthropic_plan` e `terminal_type`. O receptor OTLP do Prometheus não aplica relabel a atributos de ponto. Opções:
  - **(A) Não ligar.** A 4/6 já mede tokens, custo, duração e execuções por CLI, modelo e etapa, sem dado pessoal. Perdem-se tempo ativo, sessões, linhas, commits e PRs.
  - **(B) Proxy OTLP no worker.** O worker recebe o OTLP do Claude Code, remove os rótulos pessoais e repassa as métricas ao próprio `/metrics`. Sem dependência nova, isso exige decodificar protobuf à mão, uma peça grande e com risco. Com dependência, entram o SDK e o collector do OpenTelemetry no `go.mod`.
  - **(C) OpenTelemetry Collector no compose.** Um serviço novo com o processador `attributes/delete` antes do Prometheus. É mais infraestrutura para instalar e operar, mas não toca o worker.

## Implementation Notes

- Nomes reais no Prometheus (tradução padrão do v3): `claude_code_token_usage_tokens_total` (`type`: input, output, cacheRead, cacheCreation; `model`), `claude_code_cost_usage_USD_total`, `claude_code_session_count_total`, `claude_code_active_time_seconds_total` e `target_info`. Variáveis usadas: `CLAUDE_CODE_ENABLE_TELEMETRY=1`, `OTEL_METRICS_EXPORTER=otlp`, `OTEL_EXPORTER_OTLP_METRICS_PROTOCOL=http/protobuf`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT=http://<prometheus>/api/v1/otlp/v1/metrics`, `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=cumulative` e Prometheus com `--web.enable-otlp-receiver`.
