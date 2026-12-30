# Worker da fábrica

O `chronos-worker` executa os workflows da fábrica e as activities que rodam as CLIs de IA, o Git e os gates do produto. Contratos: [ADR 0006](../../docs/adr/0006-arquitetura-da-fabrica.md). Desenho: [`docs/fabrica/arquitetura.md`](../../docs/fabrica/arquitetura.md).

## Rodar

```sh
make worker            # compila bin/chronos-worker
bin/chronos-worker     # atende a orquestração e uma fila por CLI de IA instalada
```

O worker lê endereço e namespace de `~/.chronos/config.json` (gravado pelo `chronos install`). `chronos doctor` avisa quando não há worker no ar.

| Opção | Variável | Padrão |
|---|---|---|
| `--endereco` | `TEMPORAL_ADDRESS` | Porta da instalação local |
| `--namespace` | `TEMPORAL_NAMESPACE` | Namespace da instalação |
| `--filas` | `CHRONOS_FILAS` | Uma fila `ia-<cli>` por CLI encontrada no PATH |
| `--ambiente` | `CHRONOS_AMBIENTE` | Vazio; `macos` atende também `ia-<cli>-macos` |
| `--orquestracao` | | `true`: atende também a fila de workflows |
| `--paralelo` | | 2 activities simultâneas por fila |
| `--pacotes` | `CHRONOS_PACOTES` | `~/.chronos/ecossistemas` |
| `--ops` | `CHRONOS_OPS` | Ligado se houver instalação local (`~/.chronos/infra/temporal`): atende a fila `chronos-ops` e grava o log em `~/.chronos/logs/chronos-worker.log` |
| `--metricas` | `CHRONOS_METRICAS` | `127.0.0.1:8236`; vazio desliga o endpoint `/metrics` |

**Atenção:** as CLIs de IA rodam com aprovação automática dentro dos worktrees (`~/.chronos/worktrees`), porque o `bmad-build-auto` precisa executar scripts e testes sem perguntar. Em produção, rode o worker em container ou VM (`infra/workers/`). `CHRONOS_ARGS_CLAUDE`, `CHRONOS_ARGS_CODEX` e `CHRONOS_ARGS_GEMINI` substituem as opções padrão de cada CLI.

### Métricas

O worker expõe as métricas do SDK em `http://127.0.0.1:8236/metrics` (formato texto do Prometheus). Com a observabilidade da instalação ligada, o Prometheus coleta esse endpoint (job `chronos-worker`) e a aba Saúde do painel mostra a seção Workers. Se a porta estiver ocupada, o worker avisa e segue sem métricas.

No Linux, o container do Prometheus chega ao host pelo IP da bridge do Docker (`host-gateway`, em geral `172.17.0.1`), não pelo `127.0.0.1` do host: rode o worker com `--metricas 172.17.0.1:8236`. Fora de container, evite `0.0.0.0`: o `/metrics` não tem autenticação e ficaria aberto na rede. No Docker Desktop (macOS e Windows), o padrão funciona. Dois workers na mesma máquina precisam de portas diferentes (`--metricas 127.0.0.1:8237`) e de um alvo cada no job `chronos-worker`. Se usarem a mesma porta, o segundo só avisa e segue sem métricas; se esse for o worker de orquestração, as métricas `chronos_*` somem.

## Usar a fábrica

Com o worker no ar, os workflows são iniciados e acompanhados pelo instalador:

```sh
chronos fabrica onboarding <repo>            # fase 0: propõe o perfil do projeto
chronos fabrica estado onboarding-<projeto> --proposta perfil.yaml
chronos fabrica decidir onboarding-<projeto> aprovar --arquivo perfil.yaml

chronos fabrica planejar <repo> --briefing @ideia.md  # fases 1 a 3, com aprovação a cada passo
chronos fabrica sprint <repo>                # executa as stories em ordem
chronos fabrica story <repo> <story>         # uma story só
chronos fabrica story <repo> <story> --orcamento 10   # pausa quando a story gastar 10 USD (também em sprint)

chronos fabrica issue <repo> 42              # estima a issue 42; aprovar publica o comentário

chronos fabrica pendentes                    # o que espera decisão humana
chronos fabrica decidir <id> aprovar|retomar|devolver -m "comentário"
chronos fabrica rotear <id> --revisao ia-gemini
```

O produto precisa ter o BMAD instalado (`_bmad/`). O painel (`chronos painel --abrir`) mostra a etapa de cada execução.

## Operação

Faz backup do Temporal local e analisa os logs, a cada 24 h (ADR 0011). Com o worker no ar, rode `chronos fabrica operar`. `--parar` encerra, e `--backup 0` ou `--logs 0` desligam uma parte.

O painel mostra o resultado na aba **Saúde**. O que espera decisão aparece no topo da aba **Quadro**, com motivo, detalhe e o comando para decidir; o título da página leva a contagem. A decisão continua na CLI.

Uma operação iniciada antes de 2026-12-30 (a versão com Telegram) não continua no worker atual. Encerre-a antes de rodar `chronos fabrica operar`: `temporal workflow terminate -w operacao -n chronos-dev`. O `--parar` só funciona com o worker antigo ainda no ar.

- **Backups:** `~/.chronos/backups/chronos-<data>.sql.gz`, os 7 mais novos. Contêm o histórico dos workflows, inclusive prompts. O `.env` não entra: guarde-o à parte.
- **Relatórios de log:** `~/.chronos/logs/analise-<data>.md`.

Para restaurar, com o banco **vazio** (volume novo) e só o PostgreSQL no ar:

```sh
gunzip -c <backup> | docker compose -f ~/.chronos/infra/temporal/docker-compose.yml --env-file ~/.chronos/.env exec -T postgresql psql -U temporal -d postgres
```

## Contrato

| Task queue | Registra |
|---|---|
| `chronos-orquestracao` | Workflows `OnboardingProjetoWorkflow`, `PlanejamentoWorkflow`, `SprintWorkflow`, `StoryWorkflow`, `AnaliseIssueWorkflow`, `OperacaoWorkflow` |
| `ia-claude`, `ia-codex`, `ia-gemini`, `ia-<cli>-<ambiente>` | Activities (lista nos ADRs 0006 e 0011) |
| `chronos-ops` | Activities da operação (ADR 0011) |

Signals `decidir` e `alterarRoteamento`; query `estado`. Os nomes ficam em `domain/contrato.go` e não mudam sem ADR.

## Estrutura

| Pasta | Conteúdo |
|---|---|
| `domain/` | Contrato, roteamento, prompts, leitura de resultados e plano de gates. Sem I/O: é o que os workflows podem chamar |
| `workflows/` | Os seis workflows; só APIs do SDK |
| `activities/` | Efeitos colaterais: worktree, skill, gates, perfil e arquivos de sprint |
| `adapters/` | Processos, CLIs de IA, Git, `gh` e alvos de ataque |
| `metricas/` | Registro de métricas e endpoint `/metrics` (formato texto do Prometheus) |
| `worker/` | `main` do binário |
| `tests/` | Workflows com o ambiente de teste do SDK, replay e integração |

## Testes

```sh
make worker-test        # unitários, workflows simulados e replay
make worker-lint        # workflowcheck: determinismo dos workflows
make worker-integracao  # onboarding, story com ataque, issue e operação em um servidor Temporal de teste, com CLIs de IA falsas
```

### Mudar um workflow

1. Proteja a mudança com `workflow.GetVersion`.
2. Rode `make worker-test`: o replay reexecuta os históricos de `tests/testdata/`. Se falhar, a mudança quebra execuções em andamento.
3. Exporte um histórico que passe pelo caminho novo e acrescente em `tests/testdata/`:

```sh
temporal workflow show --output json -n chronos-dev -w <workflow-id> > tests/testdata/<nome>.json
```

Remova caminhos e nomes da máquina do arquivo antes de versionar.

## Limites conhecidos

- Subagentes no Codex e no Gemini não foram validados com uma story real; a implementação fica em `ia-claude` por padrão.
- `spec_checkpoint` do `stories.yaml` não é atendido.
- O orçamento por story (`--orcamento`) só soma o custo que a CLI informa. Codex e Gemini não informam custo, e suas execuções não contam para o teto.
  - Execuções que falham ou que o SDK repete (`FalhaDaCLI`, timeout, heartbeat) não trazem consumo, e o custo delas também não conta, como nas métricas.
  - O teto vale por execução do workflow: iniciar de novo uma story devolvida começa do zero.
  - O comentário de `retomar` na pausa antes da revisão chega à próxima correção, não à revisão.
  - Implante o worker antes do CLI: um worker antigo ignora `orcamentoUsd` e roda sem teto.
- O modo somente leitura só teve execução real no Claude (diagnóstico de logs). No Codex, foi montado pela ajuda da CLI e testado com uma CLI falsa.
- A restauração do backup não foi testada de ponta a ponta.
- O gate `ataque` depende das correções F1 a F7 para ser garantia, e não só redução de risco (ADR 0011).
- O worker conecta sem TLS nem API key (ADR 0007).
- Sem tracing; as métricas do SDK estão em `/metrics`.
