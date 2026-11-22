# Imagem base do worker da fábrica (ADR 0006). Contexto de build: a raiz do repositório.
#   docker build -f workers/fabrica/Dockerfile -t chronos-worker .
#
# Traz o worker, Git, gh, uv (o BMAD roda scripts com `uv run`) e as três CLIs de IA.
# As toolchains dos produtos NÃO estão aqui: cada ambiente estende esta imagem com o que os
# gates do ecossistema pedem (requisitos_worker do pacote). Exemplo em infra/workers/go.Dockerfile.
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY comum/ comum/
COPY workers/fabrica/ workers/fabrica/
RUN cd workers/fabrica && CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/chronos-worker ./worker

FROM node:22-bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends git gh ca-certificates curl openssh-client \
 && rm -rf /var/lib/apt/lists/*
COPY --from=ghcr.io/astral-sh/uv:latest /uv /uvx /usr/local/bin/
RUN npm install -g @anthropic-ai/claude-code @openai/codex @google/gemini-cli && npm cache clean --force

COPY --from=build /out/chronos-worker /usr/local/bin/chronos-worker
COPY docs/ecossistemas/ /opt/chronos/ecossistemas/

# O worker não roda como root: as CLIs de IA executam comandos com aprovação automática.
RUN useradd --create-home --shell /bin/bash chronos
USER chronos
ENV CHRONOS_HOME=/home/chronos/.chronos \
    CHRONOS_PACOTES=/opt/chronos/ecossistemas \
    TEMPORAL_ADDRESS=temporal:7233 \
    TEMPORAL_NAMESPACE=chronos-dev
WORKDIR /home/chronos

# Credenciais das CLIs (ANTHROPIC_API_KEY, OPENAI_API_KEY, GEMINI_API_KEY) e o token do Git/gh
# entram por variável de ambiente ou secret, só no worker da fila correspondente (ADR 0003).
ENTRYPOINT ["chronos-worker"]
