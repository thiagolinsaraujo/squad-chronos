---
title: 'Métricas do painel 5/6: OpenTelemetry do Claude Code'
type: 'feature'
created: '2026-12-02'
status: 'done'
route: 'dispatch'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Parte do que o Claude Code mede (tempo ativo, sessões, linhas alteradas, commits e PRs, decisões de ferramenta) não aparece no JSON da execução (4/6).

**Approach:** Ligar a telemetria OpenTelemetry do Claude Code nas CLIs do worker, com envio por OTLP ao Prometheus do compose, sem vazar credenciais nem dado pessoal (F6).

</frozen-after-approval>

## Decisão (2026-12-03)

O responsável do projeto escolheu **não ligar** a telemetria OpenTelemetry do Claude Code. Os pontos chegam com `user_email`, `organization_id` e `user_id`, mesmo com `OTEL_METRICS_INCLUDE_ACCOUNT_UUID=false`, e o receptor OTLP do Prometheus não filtra atributos de ponto. Tokens, custo, duração e execuções por CLI, modelo e etapa já vêm da 4/6, sem dado pessoal. Ficam de fora tempo ativo, sessões, linhas, commits e PRs. Se voltar a ser preciso, as opções são um Collector com `attributes/delete` ou um proxy no worker.

## Implementation Notes

- Nomes reais no Prometheus (tradução padrão do v3): `claude_code_token_usage_tokens_total` (`type`: input, output, cacheRead, cacheCreation; `model`), `claude_code_cost_usage_USD_total`, `claude_code_session_count_total`, `claude_code_active_time_seconds_total` e `target_info`. Variáveis usadas: `CLAUDE_CODE_ENABLE_TELEMETRY=1`, `OTEL_METRICS_EXPORTER=otlp`, `OTEL_EXPORTER_OTLP_METRICS_PROTOCOL=http/protobuf`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT=http://<prometheus>/api/v1/otlp/v1/metrics`, `OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE=cumulative` e Prometheus com `--web.enable-otlp-receiver`.
