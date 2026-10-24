# Guia Temporal — squad-chronos

Regras e convenções que valem para **qualquer** SDK (Go, Java, TypeScript, Python).
A escolha do SDK de cada worker é decidida na fase de arquitetura (ver `docs/adr/0002-escolha-sdk-temporal.md`).

## 1. Conceitos e onde ficam

| Conceito | Responsabilidade | Pode fazer I/O? |
|---|---|---|
| **Workflow** | Orquestração: ordem, decisões, timers, espera por sinais | **Não** — precisa ser determinístico |
| **Activity** | Trabalho com efeito colateral: HTTP, banco, filas, arquivos | Sim |
| **Worker** | Processo que faz polling de uma Task Queue e executa workflows/activities | — |
| **Task Queue** | Roteamento entre clientes e workers | — |
| **Signal / Update / Query** | Interação externa com um workflow em execução | — |

## 2. Determinismo (regra inegociável)

Código de workflow é re-executado (replay) a partir do histórico. Dentro de workflows **nunca**:

- ler relógio do sistema, gerar aleatórios ou UUIDs — use as APIs do SDK (`workflow.Now`, `Workflow.currentTimeMillis`, `workflow.SideEffect`, `workflow.uuid4()`…);
- fazer I/O (rede, disco, banco, variáveis de ambiente);
- usar threads/goroutines/promises nativas — use as primitivas do SDK (`workflow.Go`, `Async`, `Promise.all` no sandbox);
- iterar sobre mapas sem ordem garantida para tomar decisões;
- usar `sleep` nativo — use timers do SDK.

Toda mudança em workflow já em produção deve ser **versionada** (`GetVersion` / `Workflow.getVersion` / `patched()` / `workflow.patched()`) ou feita via Worker Versioning, e coberta por **teste de replay** com histórico real.

## 3. Activities

- **Idempotentes** por padrão: podem rodar mais de uma vez. Use uma chave de idempotência derivada de `workflowId + activityId` ou do domínio.
- Sempre definir `StartToCloseTimeout`; `ScheduleToCloseTimeout` quando houver SLA de ponta a ponta.
- Retry policy explícita; erros de negócio não-recuperáveis marcados como **non-retryable**.
- Activities longas enviam **heartbeat** e definem `HeartbeatTimeout`.
- Payloads pequenos (limite prático ~2 MB por payload). Dados grandes vão para storage externo e trafega-se a referência.

## 4. Convenções de nomes

| Item | Convenção | Exemplo |
|---|---|---|
| Namespace | `<ambiente>` ou `<produto>-<ambiente>` | `chronos-dev` |
| Task Queue | `<dominio>-<finalidade>` em kebab-case | `pagamentos-orquestracao` |
| Workflow type | `PascalCase` + sufixo `Workflow` | `ProcessarPedidoWorkflow` |
| Activity | verbo no infinitivo, `PascalCase` | `ReservarEstoque` |
| Workflow ID | determinístico e de negócio, para garantir unicidade | `pedido-<pedidoId>` |
| Signal / Update | verbo, `camelCase` | `cancelarPedido` |

Nomes de workflow/activity/signal são **contrato**: mudar o nome quebra execuções em andamento e clientes de outras linguagens. Workers em linguagens diferentes podem se comunicar desde que respeitem esses nomes e o formato dos payloads (JSON).

## 5. Estrutura de um worker (independente de linguagem)

```
workers/<nome-do-worker>/
├── README.md            # task queue(s), workflows e activities expostos, SDK escolhido
├── workflows/           # só orquestração, sem I/O
├── activities/          # integrações e efeitos colaterais
├── domain/              # regras de negócio puras (sem SDK)
├── adapters/            # clientes HTTP, repositórios, filas (usados pelas activities)
├── worker/              # bootstrap: conexão, registro, task queue, graceful shutdown
└── tests/               # unitários, integração (test env do SDK) e replay
```

Workflows dependem de **interfaces** de activities; activities dependem de **ports** do domínio (arquitetura hexagonal).

## 6. Testes obrigatórios

1. **Unitário de workflow** com o ambiente de teste do SDK (time-skipping) e activities mockadas.
2. **Unitário de activity** sem o servidor Temporal.
3. **Replay** contra históricos exportados (`temporal workflow show --output json`) a cada mudança de workflow.
4. **Integração** com `temporal server start-dev` ou o compose em `infra/temporal`.

## 7. Observabilidade

- Logger do SDK dentro de workflows (respeita replay); nunca `print`/`fmt.Println`.
- Search Attributes customizados para busca de negócio (ex.: `PedidoId`, `ClienteId`).
- Métricas do SDK exportadas (Prometheus/OpenTelemetry) e tracing propagado via interceptors.

## 8. Referência rápida por SDK

| | Go | Java | TypeScript | Python |
|---|---|---|---|---|
| Pacote | `go.temporal.io/sdk` | `io.temporal:temporal-sdk` (+ `temporal-spring-boot-starter`) | `@temporalio/client`, `worker`, `workflow`, `activity` | `temporalio` |
| Tempo no workflow | `workflow.Now(ctx)` | `Workflow.currentTimeMillis()` | `Date.now()` (sandbox determinístico) | `workflow.now()` |
| Versionamento | `workflow.GetVersion` | `Workflow.getVersion` | `patched()` | `workflow.patched()` |
| Ambiente de teste | `testsuite.WorkflowTestSuite` | `TestWorkflowEnvironment` | `TestWorkflowEnvironment` | `WorkflowEnvironment.start_time_skipping()` |
| Replay | `worker.NewWorkflowReplayer` | `WorkflowReplayer` | `Worker.runReplayHistory` | `Replayer` |
