# Deferred work

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Pacote fixado corrompido é trocado em silêncio pelo global do worker.
  evidence: Reproduzido com aprovado=true; pacotesDoProduto engole o erro de leitura. A 1.8 @AC-3 cobre pacote ausente, não corrompido.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Erro de digitação em campo ou gate do perfil encolhe o plano e aprova.
  evidence: Reproduzido com gates_obrigatorio, comando testar_e2ee e opcional sem comando. Nenhuma história cobre.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Componentes declarados não são conferidos contra o diff.
  evidence: CommitBase é ignorado com lista explícita. Coberto pela 1.7 @AC-2.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Aprovar no limite integra mesmo com plano recusado.
  evidence: rodarStory vai de aprovar direto à integração. Coberto pela 1.9.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Texto traduzido fica no payload e na pendência.
  evidence: i18n.T usa o idioma do worker; transportar código e argumentos exige mudar o contrato.

- source_spec: `_bmad-output/implementation-artifacts/spec-1-6-nenhuma-aprovacao-com-zero-gates.md`
  summary: Caminhos api e ./api passam como componentes distintos.
  evidence: Reproduzido com 12 gates na mesma pasta; perfil.Validar compara texto.

- source_spec: none
  summary: Métricas do painel 2/6 — worker expõe /metrics do SDK Go, Prometheus coleta e a Saúde mostra os workers (emenda ao ADR 0006).
  evidence: Separado do épico "Métricas completas no painel" por ser entregável independente; o usuário escolheu uma spec por entrega e pediu as seis em sequência.

- source_spec: none
  summary: Métricas do painel 3/6 — métricas da fábrica via workflow.GetMetricsHandler e activity.GetMetricsHandler (lead time, tempo por etapa, espera humana, escalonamentos, gates, iterações, achados de revisão), com GetVersion e replay.
  evidence: Separado do épico "Métricas completas no painel" por ser entregável independente; depende da 2/6.

- source_spec: none
  summary: Métricas do painel 4/6 — tokens e custo por execução de CLI, lidos do JSON de cada CLI, como métricas por CLI, modelo e etapa.
  evidence: Separado do épico "Métricas completas no painel" por ser entregável independente; depende da 2/6.

- source_spec: none
  summary: Métricas do painel 5/6 — OpenTelemetry do Claude Code nas CLIs do worker, com receptor OTLP no Prometheus, sem vazar credenciais (F6).
  evidence: Separado do épico "Métricas completas no painel" por ser entregável independente.

- source_spec: none
  summary: Métricas do painel 6/6 — abas IA e Qualidade, Fluxo ampliado, demo e i18n nos três catálogos.
  evidence: Separado do épico "Métricas completas no painel" por ser entregável independente; depende das 3/6 a 5/6.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-1-saude-servidor.md`
  summary: As consultas novas da Saúde não rodaram num Prometheus de verdade, e o p95 de duração dos workflows pode estar limitado pelo maior bucket do histograma.
  evidence: maybe-false (seria medium). O Docker estava parado; os nomes foram conferidos no /metrics do servidor, mas não as expressões. Prova: subir o compose (make temporal-up), abrir a Saúde e ver os 9 gráficos novos com dados; conferir o maior `le` de `workflow_schedule_to_close_latency_bucket` contra workflows que esperam dias por uma pessoa.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-2-worker-sdk.md`
  summary: Nenhum teste prova que o registro servido em /metrics é o mesmo passado ao client.Dial.
  evidence: rodar() precisa de um frontend Temporal. Fechar a lacuna exige extrair a decisão "endereço → (servidor, handler)" para um helper testável; tirar o MetricsHandler do Dial hoje passaria nos testes.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-2-worker-sdk.md`
  summary: Instalações existentes podem não pegar o job chronos-worker e o extra_hosts sem recriar o container do Prometheus.
  evidence: maybe-false (seria medium). O Extrair regrava os arquivos, mas o prometheus.yml montado só é relido com reinício, e o extra_hosts exige recriar. Prova: rodar chronos install numa instalação antiga e ver o alvo chronos-worker em /targets.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-2-worker-sdk.md`
  summary: A regra "nenhum rótulo com dado sensível" só existe em texto; falta uma lista de rótulos permitidos ou um teste.
  evidence: Entra com as métricas da fábrica (3/6), que são as que definem rótulos próprios.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-3-fabrica.md`
  summary: O lead time e as transições do SprintWorkflow reiniciam a cada continue-as-new.
  evidence: WorkflowStartTime e o estado reiniciam na nova execução. Corrigir exige levar o início da sprint na entrada do continue-as-new (muda o payload, que é contrato). Por enquanto está documentado como limite em docs/fabrica/arquitetura.md.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-4-tokens-custo.md`
  summary: Tokens e custo das tentativas da CLI que falham antes da última não são contados.
  evidence: ExecutarSkill devolve FalhaDaCLI (retentável) antes de ler o consumo, e um erro do Rodar também volta sem ele. Corrigir exige levar o consumo nos detalhes do ApplicationError e o medirIA ler esses detalhes. Limite documentado em docs/fabrica/arquitetura.md.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-4-tokens-custo.md`
  summary: Nenhum teste cancela a story durante ExecutarSkill para provar que o cancelamento não conta como erro.
  evidence: A proteção é uma linha (temporal.IsCanceledError) e está documentada; testar cancelamento no meio da activity no testsuite é trabalhoso.

- source_spec: `_bmad-output/implementation-artifacts/spec-metricas-6-abas-painel.md`
  summary: O selo das abas Saúde, IA e Qualidade só atualiza com a aba aberta; e o JS do painel não tem testes que o executem.
  evidence: carregarMetricas só roda para a vista ativa; o repositório não tem runner de JS (o node local está quebrado).
- source_spec: `_bmad-output/implementation-artifacts/spec-tokens-1-retorno-de-gate.md`
  summary: Exportar um histórico real de story com gate vermelho para `tests/testdata/`, para o replay cobrir o ramo da versão `contexto-gates-por-gate`.
  evidence: os históricos atuais (`story.json`) só têm gates verdes, então o replay passa pelo `GetVersion` sem exercitar nenhum dos dois ramos. Os ramos são cobertos pelos testes de workflow com `OnGetVersion`.
- source_spec: `_bmad-output/implementation-artifacts/spec-tokens-2-orcamento-por-story.md`
  summary: Somar ao orçamento da story o custo de execuções de CLI que falham ou são retentadas pelo SDK (FalhaDaCLI, timeout, heartbeat).
  evidence: Só o retorno com sucesso de ExecutarSkill traz Consumo. Uma tentativa que falha gastou tokens e não soma, então o teto pode ser passado em até uma execução perdida por chamada. É a mesma causa do item já registrado sobre consumo perdido nas métricas: levar o consumo nos detalhes do ApplicationError resolve os dois.
- source_spec: `_bmad-output/implementation-artifacts/spec-tokens-2-orcamento-por-story.md`
  summary: Mostrar gasto e teto da story na query `estado`, no `chronos fabrica estado` e no ResultadoStory, como já acontece com iteração e limite.
  evidence: Hoje só a pausa mostra o gasto (`12.34/10.00 USD`). Antes do teto, ninguém vê quão perto a story está, e o sprint não consegue somar o custo das stories.
- source_spec: `_bmad-output/implementation-artifacts/spec-tokens-2-orcamento-por-story.md`
  summary: Quando o PR #5 entrar no main, atualizar a seção 6 do docs/guia-de-adocao.md, marcando como implementados o retorno de gate enxuto e o orçamento por story.
  evidence: O guia lista os dois como propostas, e a atualização foi pulada porque o arquivo ainda não estava no main.
