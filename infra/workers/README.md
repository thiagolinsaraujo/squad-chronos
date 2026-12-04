# Imagens de worker

O worker da fábrica (`workers/fabrica`) executa três coisas na mesma máquina: a CLI de IA, o Git e os **gates** do produto. Por isso cada ambiente de worker precisa das toolchains dos ecossistemas que atende (ADR 0004, ADR 0006).

| Imagem | Dockerfile | Conteúdo |
|---|---|---|
| `chronos-worker` | `workers/fabrica/Dockerfile` | Worker, Git, gh, uv e as CLIs `claude`, `codex` e `gemini` |
| `chronos-worker-go` | `infra/workers/go.Dockerfile` | Base + Go, golangci-lint e govulncheck (pacote `go`) |

```sh
make worker-imagem                                   # chronos-worker:<versão>
docker build -f infra/workers/go.Dockerfile -t chronos-worker-go --build-arg BASE=chronos-worker:<versão> .
```

## Rodar

Um container por fila, cada um só com a credencial da própria CLI:

```sh
docker run --rm --network chronos_default \
  -e ANTHROPIC_API_KEY -e GH_TOKEN \
  -v chronos-worker-claude:/home/chronos/.chronos \
  chronos-worker-go --filas ia-claude --orquestracao=false
```

- `--orquestracao=false` nos workers de IA; a fila `chronos-orquestracao` fica em um processo sem credenciais. Sem CLIs de IA no PATH e sem `--filas`, o worker atende só os workflows.
- O repositório do produto entra como URL Git na entrada dos workflows: o worker clona em `CHRONOS_HOME/repos`. Workers em máquinas diferentes se encontram pelo remoto (`origin`), então a integração é por pull request.
- O volume em `CHRONOS_HOME` preserva clones e worktrees entre reinícios; uma activity repetida reencontra o trabalho.
- Métricas: dentro do container, o padrão `127.0.0.1:8236` não é alcançável de fora. Use `-e CHRONOS_METRICAS=0.0.0.0:8236` (dentro do container isso não abre a porta no host, a menos que você publique com `-p`) e acrescente o container como alvo do job `chronos-worker` no Prometheus (ex.: `chronos-worker-claude:8236` na mesma rede). Vazio desliga.

## Outro ecossistema

1. Copie `go.Dockerfile` e instale o que está em `requisitos_worker` do pacote (`docs/ecossistemas/<id>.md`).
2. Se o pacote declara `ambiente_worker` (ex.: `macos` para iOS), não há imagem Linux que sirva: rode `chronos-worker --ambiente macos` em uma máquina com esse ambiente. Ele passa a atender também `ia-<cli>-macos`.
3. Valide com `chronos doctor`, que confere as ferramentas dos ecossistemas instalados.
