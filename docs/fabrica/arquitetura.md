# Arquitetura da fábrica

Desenho atual do worker `workers/fabrica`. As decisões e a lista de nomes de contrato estão no [ADR 0006](../adr/0006-arquitetura-da-fabrica.md). Este documento acompanha o código: muda sem ADR, desde que não mude contrato (nome, payload ou semântica de workflow, activity, signal, query ou task queue).

## Um worker, várias filas

O binário `chronos-worker` (`workers/fabrica/`, Go, ADR 0002) atende:

| Task queue | Registra | Precisa de |
|---|---|---|
| `chronos-orquestracao` | Só workflows | Nada: sem credenciais e sem toolchains |
| `ia-claude`, `ia-codex`, `ia-gemini` | Só activities | A CLI da fila, Git e as toolchains dos gates |
| `ia-<cli>-<ambiente>` (ex.: `ia-claude-macos`) | Só activities | O mesmo, em uma máquina com o ambiente |
| `chronos-ops` | Só activities | Docker da instalação local e `ops.env`; nenhuma CLI de IA |

Em uma máquina de desenvolvimento, um processo atende tudo. Em produção, um processo por fila. A fila com ambiente confirma a proposta do ADR 0004: o pacote de ecossistema declara `ambiente_worker` no frontmatter, o perfil leva isso ao workflow, e o workflow só acrescenta o sufixo à fila. Nenhum workflow olha linguagem.

## Workflows

| Workflow | ID | Papel |
|---|---|---|
| `OnboardingProjetoWorkflow` | `onboarding-<projeto>` | Fase 0: detecta, propõe o perfil, espera confirmação, grava perfil, pacotes e overrides do BMAD |
| `PlanejamentoWorkflow` | `planejamento-<projeto>` | Fases 1 a 3: um skill BMAD por passo, com aprovação humana e ciclo de ajustes |
| `SprintWorkflow` | `sprint-<projeto>` | Seleciona a próxima story e a executa como filho; checkpoints, escalonamento e triagem do adiado |
| `StoryWorkflow` | `story-<projeto>-<story>` | Implementação → gates → revisão → ataque → integração |
| `AnaliseIssueWorkflow` | `issue-<projeto>-<n>` | Estima uma issue do GitHub e comenta nela depois da aprovação |
| `OperacaoWorkflow` | `operacao` | Avisos no Telegram, backup e análise de logs, até ser cancelado |

O `SprintWorkflow` executa uma story por vez, na ordem do planejamento, porque cada story parte do que a anterior entregou. Ele usa continue-as-new quando o servidor sugere.

## Activities

| Activity | Papel | Idempotência |
|---|---|---|
| `CarregarPerfil` | Lê `.chronos/projeto.yaml` no commit atual | Leitura |
| `DetectarEcossistema` | Sugere o perfil pelos marcadores | Leitura |
| `GravarPerfil` | Valida e grava perfil, pacotes e overrides do BMAD | Conteúdo igual não regrava |
| `PrepararWorktree` | Cria ou reencontra o worktree do ramo | Caminho e ramo determinísticos |
| `ExecutarSkill` | Roda um skill BMAD na CLI da fila | Ver abaixo |
| `PublicarRamo` | Commit do que ficou pendente e push, se houver remoto | Sem mudança, sem commit |
| `ExecutarVerificacoes` | Roda os gates dos componentes afetados | Comandos só leem e compilam |
| `AtualizarComBase` | Incorpora o branch base ao ramo; em conflito, desfaz | Base já contida não faz nada |
| `IntegrarWorktree` | Fast-forward local ou pull request | PR existente é reaproveitado |
| `RemoverWorktree` | Apaga o worktree e o ramo já integrado | Ausente não é erro |
| `SelecionarProximaStory` | Próxima story do `stories.yaml` ou do `sprint-status.yaml` | Leitura |
| `AtualizarStatusStory` | Marca a story no `sprint-status.yaml` | Status igual não regrava |
| `ReabrirStory` | Devolve um spec `blocked` a `draft` | Só altera spec bloqueado |
| `RegistrarAdiados` | Acrescenta o trabalho adiado ao `deferred-work.md` | Seção por story |
| `GerarGrafo` | Monta o grafo de imports em `.chronos/tmp/grafo.json` e devolve o resumo | Regrava o mesmo arquivo |
| `LerIssue` | Lê a issue com `gh` | Leitura |
| `RedigirAnaliseIssue` | Confere os arquivos no worktree e escreve o comentário | Leitura |
| `ComentarIssue` | Publica a análise aprovada | Atualiza o comentário da própria conta |
| `PrepararAtaque` | Decide se o gate se aplica e sobe o ambiente | Depende do `subir` do produto |
| `VarrerAlvos` | Roda o comando `ataque` e lê o SARIF | Repetível no ambiente efêmero |
| `DispararRequisicoes` | Executa as requisições do agente nos alvos | Repetível no ambiente efêmero |
| `DerrubarAmbiente` | Roda `derrubar` | Depende do `derrubar` do produto |
| `NotificarPendencias` | Avisa no Telegram cada pausa nova | Pelo menos uma vez: uma queda no meio pode repetir o aviso |
| `Avisar` | Envia uma mensagem do catálogo ao Telegram | Pelo menos uma vez |
| `FazerBackup` | `pg_dumpall` do banco local, comprimido e conferido | Cada chamada gera um arquivo |
| `ColetarLogs` | Agrupa erros e avisos, com segredos mascarados | Leitura |
| `RegistrarDiagnostico` | Grava o relatório e avisa se houver erros | Um arquivo por dia |

`DetectarEcossistema` e `ExecutarVerificacoes` confirmam os nomes propostos no ADR 0004.

## Signals e query

| Nome | Tipo | Payload |
|---|---|---|
| `decidir` | Signal | `{acao: aprovar\|retomar\|devolver, comentario, autor, conteudo}` |
| `alterarRoteamento` | Signal | `{planejamento, implementacao, revisao, permitirMesmaCli}` |
| `estado` | Query | Etapa, iteração, roteamento, pendência e histórico resumido |

Toda pausa humana é a etapa `aguardando-humano` com uma pendência que lista as ações aceitas. Uma decisão fora da lista é ignorada, e decisões enviadas antes da pausa são descartadas. O estado carrega **códigos de mensagem** (`fabrica.motivo.*`, `fabrica.evento.*`), não texto: quem apresenta traduz pelo catálogo em `comum/i18n/locales/`, no idioma de quem lê.

## Ciclo da story

1. **Implementação:** `bmad-build-auto` na fila de implementação. O primeiro despacho usa pasta+id (`stories.yaml`), o arquivo de spec ou a chave do sprint.
2. **Verificação:** os gates rodam na mesma fila. A fábrica descobre os componentes afetados pelos arquivos alterados quando a story não os informa.
3. **Gate vermelho** volta para a implementação com a saída do comando no prompt e conta no limite de iterações (`politicas.limite_iteracoes`).
   - A activity guarda a cauda de 16 KB da saída bruta, descarta a primeira linha quando a cauda foi cortada no meio e limpa o resto com `domain.LimparSaida`: tira códigos ANSI, deixa só o último trecho das linhas reescritas com `\r` (barras de progresso) e junta linhas iguais consecutivas numa só, com a contagem. Depois corta a saída limpa em 4.000 bytes, o tamanho que vai para o histórico.
   - O prompt de correção (`domain.ContextoGates`) tem orçamento de 12 KB. O cabeçalho fica sempre, e o orçamento é dividido entre os gates obrigatórios vermelhos: cada um guarda a cauda da própria saída, e o que um gate curto não usa vai para os outros. Quando nem os títulos cabem, os gates que sobram são nomeados numa linha, em vez de sumirem.
   - A troca está versionada com `GetVersion("contexto-gates-por-gate")`. Execuções iniciadas antes seguem com o corte único no texto inteiro (`ContextoGatesLegado`).
4. **Revisão:** `bmad-code-review` em outra CLI, só com gates verdes. O revisor não altera o repositório. Achados `patch` voltam para a implementação; `decision-needed` pausa para uma pessoa; `defer` vira trabalho adiado.
5. **Ataque:** se a story alterou uma superfície do bloco `ataque` do perfil, na fila da revisão ([`seguranca.md`](../squad/seguranca.md#6-gates)). Vulnerabilidade confirmada volta para a implementação, até 2 vezes; depois pausa só com `retomar`, que concede mais uma, ou `devolver`.
6. **Integração:** o ramo incorpora o branch base. Se a base trouxe commits, os gates rodam de novo antes da entrega. Conflito pausa para uma pessoa.
7. **Escalonamento:** no limite de iterações, quando a IA bloqueia e quando a CLI falha, o workflow pausa. `retomar` concede novas iterações e leva o comentário ao prompt; `aprovar` segue com o que existe; `devolver` encerra com a etapa `devolvida`.
   - **Orçamento de custo:** com `orcamentoUsd` na entrada da story (ou da sprint, que o repassa), o workflow soma o custo de cada execução de CLI. Antes de uma nova implementação, correção ou revisão, se o gasto atingiu o teto, pausa com o motivo `fabrica.motivo.orcamento` e o detalhe `gasto/teto USD`. As opções são só `retomar`, que soma mais um teto do mesmo valor, e `devolver`; não há `aprovar`, porque integraria código que não passou pelos gates nem pela revisão. O limite de iterações não muda. Zero é sem teto. Só conta o custo que a CLI informa: execuções no Codex e no Gemini não somam.
     - Execuções que falham ou que o SDK repete (`FalhaDaCLI`, timeout, heartbeat) não trazem consumo, e o custo delas não conta. É o mesmo limite das métricas de IA.
     - O teto vale por execução do workflow: iniciar de novo uma story devolvida começa do zero.
     - O comentário de `retomar` na pausa antes da revisão chega à próxima correção, não à revisão.
     - Implante o worker antes do CLI: um worker antigo ignora `orcamentoUsd` e roda sem teto.

A etapa `falhou` fica para o que não tem conserto por decisão humana dentro do workflow: entrada inválida, perfil ausente ou inválido.

## Contexto em grafo

`GerarGrafo` aplica as expressões do bloco `grafo` do pacote aos arquivos de cada componente e liga cada import a um arquivo ou pasta do repositório. O prompt de implementação, correção, revisão, ataque e análise de issue recebe até 4.000 bytes: os arquivos alterados com quem os importa e o que importam, e os nós mais importados. O grafo inteiro fica no worktree.

É aproximado: import dinâmico, alias de build e injeção de dependência não aparecem. Uma falha não para a story, só vai para o histórico resumido.

## Execução somente leitura

Prompt com texto de terceiros (issue, resposta de alvo, log) usa `soLeitura` em `ExecutarSkill`: o Claude só com `Read`, `Grep` e `Glob`, e o Codex na sandbox `read-only`. A saída vem do texto final da CLI. `CHRONOS_ARGS_<CLI>` não vale nesse modo, e o Gemini é recusado.

## Operação

`OperacaoWorkflow` acorda a cada intervalo (padrão 1 min), lista as execuções em `aguardando-humano` e avisa no Telegram as que ainda não avisou. A cada 24 h faz o backup e analisa os logs. A IA que diagnostica recebe só o resumo mascarado, e a falta dela não impede o relatório. Uso e restauração: [`workers/fabrica/README.md`](../../workers/fabrica/README.md#operação).

## Resultado de um skill

A activity lê o resultado, nesta ordem:

1. **Arquivo de resultado:** um JSON em `.chronos/tmp/` do worktree, com o caminho passado no prompt e na variável `CHRONOS_RESULTADO`. A pasta é ignorada pelo Git por `info/exclude`, sem tocar no `.gitignore` do produto. O `bmad-build-auto` grava o arquivo pelo `on_complete`, que o onboarding configura em `_bmad/custom/bmad-build-auto.toml`.
2. **Spec da story:** o `status` do frontmatter (`done` ou `blocked`) e a `Blocking condition`.
3. **Sem evidência:** erro, se a CLI saiu com código diferente de zero; senão `bloqueado`, exceto em uma correção, que segue para os gates.

O nome do arquivo deriva do workflow e da activity. Uma nova tentativa que encontra o arquivo devolve o resultado sem rodar a IA de novo. Com `MaximumAttempts: 2`, heartbeat a cada 20 s e `StartToCloseTimeout` de 3 h, isso atende às restrições do ADR 0003 para activities não idempotentes.

## Isolamento e integração

- Um ramo `chronos/story-<id>` e um worktree em `CHRONOS_HOME/worktrees/<projeto>/` por story.
- `repositorio` na entrada é um caminho local ou uma URL Git. A URL é clonada em `CHRONOS_HOME/repos/`.
- Workers em máquinas diferentes se sincronizam pelo remoto: `PublicarRamo` faz push e `PrepararWorktree` faz fast-forward. Em uma máquina só, compartilham o worktree.
- Integração `merge`: fast-forward do branch base local, nunca push. Integração `pr`: push do ramo e pull request com `gh`. Vazio escolhe `pr` quando há remoto e `gh`.
- Nada com efeito externo além do push do ramo e do PR roda automaticamente (regra 4 dos gates).

## Execução não assistida das CLIs

| CLI | Opções padrão |
|---|---|
| `claude` | `-p --output-format json --dangerously-skip-permissions` |
| `codex` | `exec --json --sandbox workspace-write -` |
| `gemini` | `--output-format json --skip-trust --approval-mode yolo -p` |

Sem aprovação automática o `bmad-build-auto` não consegue rodar os próprios scripts nem os testes. O isolamento vem do worktree e, em produção, do container ou da VM do worker (`infra/workers/`). `CHRONOS_ARGS_<CLI>` substitui as opções.

## Plano de gates incompleto

`ExecutarVerificacoes` recusa, sem rodar gate nenhum (story 1.6, ADR 0008): perfil legível com erro de validação, componente pedido inexistente e caminho de componente do plano que não seja pasta dentro do worktree.

- Devolve `aprovado: false` com um resultado obrigatório de componente `perfil` e gate `configuracao`, sem comando.
- `saida` traz até 10 causas de até 300 bytes cada e a contagem das omitidas. `componentes` traz só ids que existem no perfil.
- Os campos do payload não mudam.
- A regra da etapa `falhou` (parágrafo logo depois do ciclo da story) continua valendo para perfil ausente, perfil com YAML ilegível e perfil inválido no início da story (`CarregarPerfil`): esses terminam em `falhou`.

## Métricas do worker

O `chronos-worker` expõe `/metrics` no formato texto do Prometheus (0.0.4), com um `client.MetricsHandler` próprio em `workers/fabrica/metricas`, sem dependência nova.

- Endereço padrão `127.0.0.1:8236`. `--metricas` ou `CHRONOS_METRICAS` mudam o endereço; vazio desliga o endpoint, e o SDK passa a usar o handler nulo. Porta ocupada: o worker avisa no stderr e segue sem métricas. No Linux, o Prometheus em container chega ao host pelo IP da bridge; rode o worker com `--metricas 172.17.0.1:8236`.
- Na primeira coleta HTTP, cada série nova de contador ou histograma sai zerada; o valor real vem a partir da segunda. Sem isso, o `increase()` do Prometheus perderia o primeiro evento de cada combinação de rótulos.
- Contadores e gauges do SDK saem com o nome original (`temporal_*`). Timers viram histogramas em segundos (`_bucket`, `_sum`, `_count`), com buckets de 5 ms a 30 dias.
- A saída é determinística: famílias, séries e rótulos em ordem alfabética. Valores de rótulo têm `\`, `"` e quebra de linha escapados.
- O Prometheus do compose coleta `host.docker.internal:8236` no job `chronos-worker`. A aba Saúde lê desse job a duração p95 e as falhas por activity (`temporal_activity_execution_latency`, `temporal_activity_execution_failed`), as vagas livres por fila e tipo de worker (`temporal_worker_task_slots_available`) e os pollers (`temporal_num_pollers`).
- As métricas da fábrica vão para o mesmo registro. Os nomes viram contrato (ADR 0006) e nenhum rótulo leva prompt, caminho de repositório ou credencial.

## Métricas da fábrica

Os workflows emitem métricas `chronos_*` no mesmo registro, sempre por `workflow.GetMetricsHandler` (não emite no replay, não gera comando) e a partir dos helpers de `workers/fabrica/workflows/metricas.go`. Nomes, rótulos e valores estão em `workers/fabrica/domain/metricas.go` e são contrato (emenda de 2026-12-02 ao ADR 0006).

- Transição de etapa (`execucao.etapa`): `chronos_etapa_transicoes{workflow, etapa}` conta a etapa em que entrou; `chronos_etapa_duracao{workflow, etapa}` mede, por `workflow.Now`, o tempo na etapa que terminou. A etapa final não tem duração.
- Pausa humana (`execucao.aguardar`): `chronos_pendencias{workflow, motivo}` ao pausar; ao fim da pausa (decisão válida ou cancelamento), `chronos_espera_humana{workflow, motivo}`; na decisão válida, também `chronos_decisoes{workflow, acao}`. Decisão ignorada não conta.
- Encerramento (`execucao.encerrar`): `chronos_encerramentos{workflow, etapa}` e `chronos_lead_time{workflow, etapa}`, desde `WorkflowStartTime`.
- Story: `chronos_story_iteracoes{resultado}` soma as iterações pela etapa final, só de stories que terminam sem erro (concluída ou devolvida por decisão); `chronos_story_encerradas{resultado}` conta as mesmas stories e é o divisor da média (story cancelada não entra em nenhum dos dois); `chronos_story_primeira_passada{resultado}` (`verde` ou `vermelho`) na primeira verificação; `chronos_gates{componente, gate, status}` para cada resultado de gate de cada verificação, com os valores normalizados (`[a-z0-9._-]`, fora disso `outro`); `chronos_revisao_achados{categoria}` para cada achado, com categoria fora do contrato agrupada em `outra`.
- Consumo de IA (logo depois de cada `ExecutarSkill`, em `execucao.medirIA`): `chronos_ia_execucoes{cli, etapa, status}` com o status do resultado (fora do contrato vira `outro`) ou `erro` quando a activity falha sem cancelamento; `chronos_ia_duracao{cli, etapa}` a partir de `duracaoSegundos` (sem amostra quando a duração é desconhecida); para cada item de `consumo`, `chronos_ia_tokens{cli, modelo, etapa, tipo}` (`entrada`, `saida`, `cache_leitura`, `cache_escrita`) e `chronos_ia_custo_microdolares{cli, modelo, etapa}` (USD × 1e6, arredondado). Valores zero não criam série. `cli` vem da fila e `etapa` é a etapa no momento da chamada. Conta uma execução por chamada da activity: as tentativas que falham antes da última (`FalhaDaCLI`, timeout) não devolvem consumo, então tokens gastos nelas não aparecem. Resultado com `reaproveitado` também conta: a tentativa anterior rodou a CLI e caiu antes de devolver, e nunca chegou ao workflow. A activity grava consumo, turnos e duração num arquivo ao lado do resultado logo que a CLI termina, e a retentativa devolve esses dados; sem o arquivo, conta só a execução.
- O consumo vem do campo aditivo `consumo` de `ResultadoSkill` (`[]ConsumoIA{modelo, tokensEntrada, tokensSaida, tokensCacheLeitura, tokensCacheEscrita, custoUsd}`) e de `turnos`. `ExecutarSkill` o preenche com `adapters.LerConsumo` a partir da cauda de 16 KB da saída: no Claude, `modelUsage` (um item por modelo, inclusive subagentes; sem ele, `usage` e `total_cost_usd` com modelo `desconhecido`) e `num_turns`; no Codex, a soma dos `turn.completed` (modelo `desconhecido`, custo 0, `cached_input_tokens` como cache de leitura e descontado de `input_tokens`); no Gemini, `stats.models.<modelo>.tokens` (custo 0, `cached` descontado de `prompt`, `thoughts` somado à saída; formato não verificado). Em todas as CLIs, `entrada` é só o que não veio do cache, então somar os quatro tipos dá o total sem contar nada duas vezes. No Claude, o nome do modelo vem de `canonicalModel` quando existe (tira sufixos como `[1m]`). O parser procura a chave e decodifica a partir dela, para aguentar o começo truncado; saída ilegível dá consumo vazio, nunca erro. Modelo fora de `[a-z0-9._-]` ou com mais de 64 caracteres vira `desconhecido`. A retentativa que reaproveita o arquivo de resultado volta sem consumo.
- Nas métricas `chronos_*` o registro aceita só os rótulos `namespace`, `task_queue`, `workflow_type`, `workflow`, `etapa`, `motivo`, `acao`, `resultado`, `componente`, `gate`, `status`, `categoria`, `cli`, `modelo` e `tipo`. O resto é descartado quando a série é criada, então séries que diferem só num rótulo descartado são somadas numa só.
- `chronos_etapa_duracao{etapa="aguardando-humano"}` mede quase o mesmo intervalo de `chronos_espera_humana`; o painel usa `chronos_espera_humana`, que traz o motivo.
- Limite conhecido: o `SprintWorkflow` faz continue-as-new, que reinicia `WorkflowStartTime` e a etapa. Para ele, `chronos_lead_time` cobre só a última execução da cadeia, e cada execução nova conta uma transição de entrada.
- O tempo de etapa (`etapaDesde`) fica fora do `Estado`, então a query `estado` não muda.
- A entrega é "pelo menos uma vez": uma workflow task que falha depois de emitir (worker caiu, timeout da task) é reexecutada fora do replay e emite de novo.
