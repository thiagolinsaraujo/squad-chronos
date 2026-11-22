# Worker com as ferramentas do pacote de ecossistema `go` (docs/ecossistemas/go.md, requisitos_worker).
#   docker build -f infra/workers/go.Dockerfile -t chronos-worker-go --build-arg BASE=chronos-worker .
#
# Modelo para os demais ecossistemas: parta da imagem base e instale o que os gates do pacote usam.
ARG BASE=chronos-worker
FROM golang:1.26-bookworm AS go
RUN go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest \
 && go install golang.org/x/vuln/cmd/govulncheck@latest

FROM ${BASE}
USER root
COPY --from=go /usr/local/go /usr/local/go
COPY --from=go /go/bin/golangci-lint /go/bin/govulncheck /usr/local/bin/
ENV PATH=/usr/local/go/bin:$PATH
USER chronos
