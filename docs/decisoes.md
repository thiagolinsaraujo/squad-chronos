# Registro de decisões

Decisões reversíveis, que não precisam de ADR (ADR 0010). Uma linha por decisão, da mais recente para a mais antiga. Se uma decisão daqui passar a ser difícil de reverter, ela vira ADR.

| Data | Decisão | Motivo | Quem decidiu |
|---|---|---|---|
| 2026-12-03 | Não ligar a telemetria OpenTelemetry do Claude Code nos workers | Os dados da telemetria levam e-mail, ID da organização e ID do usuário; tokens e custo já vêm do JSON da execução (`_bmad-output/implementation-artifacts/spec-metricas-5-otel-claude.md`) | Responsável pelo projeto |
