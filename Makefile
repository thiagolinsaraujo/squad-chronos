TEMPORAL_NAMESPACE ?= chronos-dev
COMPOSE = docker compose -f infra/temporal/docker-compose.yml

.PHONY: help temporal-dev temporal-up temporal-down temporal-logs temporal-ui

help: ## Lista os comandos
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

temporal-dev: ## Servidor Temporal em memória via CLI (UI em http://localhost:8233)
	temporal server start-dev --namespace $(TEMPORAL_NAMESPACE) --db-filename .temporal-dev.db

temporal-up: ## Sobe o cluster local com Postgres (UI em http://localhost:8080)
	TEMPORAL_NAMESPACE=$(TEMPORAL_NAMESPACE) $(COMPOSE) up -d

temporal-down: ## Derruba o cluster local
	$(COMPOSE) down

temporal-logs: ## Logs do servidor Temporal
	$(COMPOSE) logs -f temporal

temporal-ui: ## Abre a UI do cluster local
	open http://localhost:8080
