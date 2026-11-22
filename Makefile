TEMPORAL_NAMESPACE ?= chronos-dev
COMPOSE = docker compose -f infra/temporal/docker-compose.yml --env-file .env
ASSETS = installer/internal/assets/data
VERSAO ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS = -s -w -X squad-chronos/installer/internal/cli.Versao=$(VERSAO)
WORKFLOWCHECK_VERSAO ?= latest
PLATAFORMAS = darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64

.PHONY: help temporal-dev temporal-up temporal-down temporal-logs temporal-ui chronos-assets chronos chronos-test chronos-dist comum-test worker worker-test worker-lint worker-integracao worker-imagem test

help: ## Lista os comandos
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

temporal-dev: ## Servidor Temporal em memória via CLI (UI em http://localhost:8233)
	temporal server start-dev --namespace $(TEMPORAL_NAMESPACE) --db-filename .temporal-dev.db

temporal-up: ## Sobe o cluster local a partir do repositório (exige .env com POSTGRES_PASSWORD; prefira `chronos up`)
	$(COMPOSE) up -d

temporal-down: ## Derruba o cluster local
	$(COMPOSE) down

temporal-logs: ## Logs do servidor Temporal
	$(COMPOSE) logs -f temporal

temporal-ui: ## Abre a UI do cluster local
	open http://localhost:8233

chronos-assets: ## Copia o ambiente e os pacotes de ecossistema para dentro do instalador
	rm -rf $(ASSETS)/infra $(ASSETS)/ecossistemas
	mkdir -p $(ASSETS)/infra $(ASSETS)/ecossistemas
	cp -R infra/temporal $(ASSETS)/infra/temporal
	cp docs/ecossistemas/*.md $(ASSETS)/ecossistemas/

chronos: chronos-assets ## Compila o instalador em bin/chronos
	cd installer && go build -ldflags "$(LDFLAGS)" -o ../bin/chronos .

chronos-test: chronos-assets ## Testes do instalador
	cd installer && go vet ./... && go test ./...

chronos-dist: chronos-assets ## Binários para todas as plataformas em bin/dist/
	@for p in $(PLATAFORMAS); do \
		os=$${p%/*}; arch=$${p#*/}; ext=""; [ $$os = windows ] && ext=".exe"; \
		echo "  $$os/$$arch"; \
		(cd installer && CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags "$(LDFLAGS)" -o ../bin/dist/chronos-$$os-$$arch$$ext .) || exit 1; \
	done

comum-test: ## Testes do módulo comum (detecção, perfil e catálogos de mensagens)
	cd comum && go vet ./... && go test ./...

worker: ## Compila o worker da fábrica em bin/chronos-worker
	cd workers/fabrica && go build -ldflags "-s -w" -o ../../bin/chronos-worker ./worker

worker-test: ## Testes do worker: domínio, activities, workflows e replay
	cd workers/fabrica && go vet ./... && go test -race -count=1 ./...

worker-lint: ## Determinismo dos workflows (workflowcheck, ADR 0002)
	cd workers/fabrica && go run go.temporal.io/sdk/contrib/tools/workflowcheck@$(WORKFLOWCHECK_VERSAO) ./...

worker-integracao: ## Ciclo completo contra um servidor Temporal de teste, com CLIs de IA falsas
	cd workers/fabrica && go test -count=1 -tags=integration -run Integracao -v ./tests/

worker-imagem: ## Imagem Docker do worker (contexto: raiz do repositório)
	docker build -f workers/fabrica/Dockerfile -t chronos-worker:$(VERSAO) .

test: comum-test chronos-test worker-test ## Todos os testes
