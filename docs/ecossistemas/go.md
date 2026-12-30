---
id: go
nome: Go
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [go]
marcadores: [go.mod]
frameworks: [net/http, chi, gin, echo, grpc-go]
requisitos_worker: [go>=1.22, golangci-lint, govulncheck, docker]
arquiteturas: [hexagonal, clean, camadas, modular-monolito]
arquitetura_padrao: hexagonal
comandos:
  instalar: go mod download
  formatar: test -z "$(gofmt -l .)"
  lint: golangci-lint run ./...
  build: go build ./...
  testar: go test -race -count=1 ./...
  testar_integracao: go test -race -count=1 -tags=integration ./...
  seguranca: govulncheck ./...
grafo:
  extensoes: [.go]
  importa: ['^\s*(?:import\s+)?(?:[\w.]+\s+)?"([^"\s]+)"\s*$']
---

# Go

## Convenções

- Versão definida em `go.mod` (`go` e `toolchain`). Não suba de versão dentro de uma story de funcionalidade.
- Prefira a biblioteca padrão (`net/http` com o roteador do Go 1.22+, `log/slog`, `context`). Adote framework só se o projeto já usar.
- `context.Context` é o primeiro parâmetro de toda função que faz I/O.
- Erros: retorne `error`, envolva com `fmt.Errorf("...: %w", err)` e compare com `errors.Is`/`errors.As`. Sem `panic` fora de `main`/inicialização.
- Interfaces pequenas, definidas por quem **consome**; construtores retornam structs concretas.
- Nomes de pacote curtos, em minúsculas e sem `util`/`common`.

## Estrutura por arquitetura

`hexagonal` (padrão):

```
cmd/<app>/main.go       # wiring: lê config, monta adapters, sobe servidor
internal/
├── domain/             # tipos e regras puras
├── app/                # casos de uso; interfaces (ports) que o domínio precisa
├── adapters/
│   ├── http/           # handlers, DTOs, middlewares
│   ├── postgres/       # repositórios
│   └── <integração>/
└── platform/           # config, logger, observabilidade
```

`camadas`: `internal/handler → internal/service → internal/repository`.

`modular-monolito`: `internal/<modulo>/` com um arquivo `api.go` exportando só o que outros módulos podem usar.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | `testing` + table-driven tests; `testify` se o projeto já usa | Domínio e casos de uso |
| HTTP | `net/http/httptest` | Handlers sem rede |
| Integração | testcontainers-go, build tag `integration` | Repositórios e integrações reais |
| Fuzz | `go test -fuzz` | Parsers e validações |

Mocks gerados por ferramenta (`mockgen`, `moq`) só se o projeto já usa; prefira fakes escritos à mão para interfaces pequenas.

## Checklist de revisão

- Goroutines sempre com término garantido (cancelamento via contexto, `errgroup`)?
- Erros ignorados (`_ =`) com justificativa?
- `defer rows.Close()` / `resp.Body.Close()` presentes?
- Condições de corrida: o gate `testar` roda com `-race`, e ele passou?
- Pacote `domain` importando `database/sql`, `net/http` ou drivers?

## Armadilhas

- Criar interface para cada struct "para testar".
- Usar `init()` para efeitos colaterais.
- Retornar `nil, nil`.
- Capturar variável de loop em goroutine em código para Go < 1.22.
