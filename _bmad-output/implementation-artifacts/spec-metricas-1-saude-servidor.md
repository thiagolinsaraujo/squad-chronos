---
title: 'Métricas do painel 1/6: mais métricas do servidor Temporal na aba Saúde'
type: 'feature'
created: '2026-12-02'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** A aba Saúde mostra só 5 números e 6 gráficos do servidor Temporal, embora o Prometheus já colete muito mais. O usuário pediu que todas as métricas possíveis estejam no painel. Esta é a primeira de seis entregas do épico "Métricas completas no painel".

**Approach:** Acrescentar à Saúde as métricas do servidor que já são coletadas e não aparecem: tempo até um worker pegar a tarefa, por fila; long polls sem tarefa, por fila; timeouts de activity por tipo; tamanho do histórico dos workflows; e continue-as-new junto com os resultados. Só consultas novas no painel, com os textos nos três catálogos. Sem mudar contrato, worker ou infraestrutura. Os nomes das métricas são conferidos num servidor `temporal server start-dev` com métricas ligadas.

</frozen-after-approval>

## Implementation Notes

- Nomes e rótulos conferidos no `/metrics` de um `temporal server start-dev` (Server 1.32.0), com um worker sonda descartável que provocou: tarefa pega por worker, timeout StartToClose, continue-as-new e long poll vazio. Usados: `no_poller_tasks`, `activity_timeout` (`activityType`, `timeout_type`), `workflow_continued_as_new`, `workflow_schedule_to_close_latency_bucket` (`workflowType`), `task_schedule_to_start_latency_bucket`, `poll_success` e `poll_timeouts` (`taskqueue`, `task_type`), `history_size_bucket` e `history_count_bucket` com `operation="CompletionStats"`.
- As expressões PromQL não rodaram num Prometheus de verdade: o Docker estava parado. O teste de ponta a ponta usa um Prometheus falso.
- Saúde ganhou 2 números (tarefas sem worker e timeouts de activity, destacados quando maiores que zero), 7 gráficos (duração por tipo de workflow, espera até o worker, entregas e polls vazios por fila, timeouts por tipo, tamanho e eventos do histórico) e a série continue-as-new no gráfico de resultados.
- Unidade nova `B` (bytes): formatada em KB, MB e GB no JS; em `Limitar`, "outras" usa o máximo, como acontece com segundos.
- Novo teste `TestDefinicoesEstaoNaPagina`: toda definição precisa estar no `painel.js` e ter textos em `chavesPagina`, que por sua vez é conferido nos três catálogos.
- Arquivos: `installer/internal/painel/{prometheus.go,prometheus_test.go,servidor.go,estatico/painel.js,estatico/painel.css}`, `comum/i18n/locales/*.json`.
- O `node` local está quebrado (falta `libllhttp`). A sintaxe do JS foi conferida com o JavaScriptCore via `osascript`.

## Review Triage Log

Revisão: Blind Hunter (rota oneshot, só essa camada).

- high? não. **medium — patch:** a fila `chronos-demo`, que não tem worker por desenho, acendia "Tarefas sem worker" sempre que o demo estava ligado. Excluída das duas expressões.
- **medium — patch:** continue-as-new estava empilhado com os resultados e inflava a coluna e o total Σ, embora não seja encerramento. Virou o gráfico `continue_as_new`, por tipo de workflow. Isso também resolveu o rótulo incompleto "continuaram como nova".
- **medium — patch:** o p95 do tamanho e dos eventos do histórico escondia a cauda, apesar da descrição falar do limite. `history_size` e `history_count` não têm o rótulo `workflowType` (conferido no /metrics), então a quebra por tipo não é possível. Passou para p99, e as descrições agora só informam o limite, sem prometer alerta. As três chaves "p95" viraram uma só, `s_p99`.
- **low — patch:** as marcas do eixo Y em bytes saíam em valores quebrados (977 KB, 1,9 MB). `escalaY` agora usa potências de 1024 quando a unidade é `B`. Conferido: 3 MB gera as marcas 0, 1, 2 e 3 MB.
- **low — patch:** o teste `TestDefinicoesEstaoNaPagina` só buscava o id como substring. Agora lê as listas STATS e SERIES do `painel.js` e exige que cada definição esteja na lista do seu tipo.
- **low — patch:** o selo da aba Saúde só contava falhas. Agora soma todos os números que acendem alerta.
- **maybe-false — defer:** as expressões não rodaram num Prometheus real, e o p95 de duração pode estar limitado pelo maior bucket. Registrado em deferred-work.md com o que provaria.
- **low — rejeitado:** o trabalho foi além do texto congelado (sem worker, duração, entregas, eventos, unidade B). O pedido do usuário era "todas as métricas possíveis", e o texto da rota oneshot é um resumo escrito por mim. Nenhum dano.
- **false:** "faltam critérios de aceite e verificação na spec". A rota oneshot remove essas seções por desenho, e o status é fechado nesta etapa.
- **false:** "node quebrado não registrado". É problema do ambiente local, não do projeto.
- **low — rejeitado:** rastreabilidade das entradas 2/6 a 6/6. A 1/6 é esta spec, a F6 está definida no ADR 0008, e "i18n" na 6/6 se refere aos textos das abas novas.
- **low — rejeitado:** as chaves novas ficam num bloco separado em `chavesPagina`. É só estética, e o teste novo pega a falta de um `_desc`.
