# Registro de decisões

Decisões reversíveis, que não precisam de ADR (ADR 0010). Uma linha por decisão, da mais recente para a mais antiga. Se uma decisão daqui passar a ser difícil de reverter, ela vira ADR.

| Data | Decisão | Motivo | Quem decidiu |
|---|---|---|---|
| 2026-12-30 | Sem Telegram: o painel mostra o que espera decisão e o resultado da operação | Um lugar só para acompanhar a fábrica, sem credencial nem serviço externo | Responsável pelo projeto |
| 2026-12-30 | Padrões da operação: backup e logs a cada 24 h, 7 backups; escala de story points 1 a 13 | Valores de partida, todos por opção de `fabrica operar`, menos a escala | Responsável pelo projeto |
| 2026-12-04 | Teto de custo por story em USD (`orcamentoUsd`, `--orcamento`), opcional, sem estimar custo de Codex e Gemini e sem ler do perfil por ora | A fábrica já mede o custo do Claude Code, e o limite de iterações não segura uma iteração cara; Codex e Gemini não informam custo (`_bmad-output/implementation-artifacts/spec-tokens-2-orcamento-por-story.md`) | Responsável pelo projeto |
| 2026-12-03 | Não ligar a telemetria OpenTelemetry do Claude Code nos workers | Os dados da telemetria levam e-mail, ID da organização e ID do usuário; tokens e custo já vêm do JSON da execução (`_bmad-output/implementation-artifacts/spec-metricas-5-otel-claude.md`) | Responsável pelo projeto |
