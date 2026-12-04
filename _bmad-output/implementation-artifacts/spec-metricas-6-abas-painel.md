---
title: 'Métricas do painel 6/6: abas IA e Qualidade e Fluxo com métricas da fábrica'
type: 'feature'
created: '2026-12-02'
status: 'done'
baseline_commit: '44b5159868f7bfb1f03eb57fa9b62966c7f1f95f'
route: 'dispatch'
review_loop_iteration: 0
context: ['{project-root}/AGENTS.md', '{project-root}/docs/fabrica/arquitetura.md']
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** As métricas `chronos_*` (3/6 e 4/6) já chegam ao Prometheus, mas o painel não as mostra. O usuário pediu todas as métricas possíveis no painel.

**Approach:** Criar duas abas novas, IA e Qualidade, e uma seção "Métricas da fábrica" na aba Fluxo, todas lidas do Prometheus pelo mesmo mecanismo da Saúde (`definicoes` + `/api/metricas`). Cada aba pede só o seu grupo. Com `--demo`, os painéis `chronos_*` sem dados mostram exemplos marcados como tais. Os textos vão nos três catálogos.

## Boundaries & Constraints

**Always:**
- Toda `definicao` ganha um `grupo` (`saude`, `workers`, `fluxo`, `ia`, `qualidade`). `/api/metricas?grupo=<g>` devolve só esse grupo; sem `grupo`, devolve `saude` e `workers`, como hoje. A aba Saúde passa a pedir esse par explicitamente.
- **Fluxo** (seção nova, abaixo do que já existe):
  - Números: lead time p95 das stories concluídas, espera humana p95, pendências na janela, decisões na janela.
  - Gráficos: lead time p95 por `workflow`, tempo p95 por `etapa` (`chronos_etapa_duracao`), espera humana p95 por `motivo`, pendências por `motivo` (colunas), encerramentos por `etapa` (colunas).
- **IA:**
  - Números: custo na janela (`sum(increase(chronos_ia_custo_microdolares[janela]))/1e6`, unidade nova `usd`), tokens na janela, execuções na janela, execuções com `status="erro"` (alerta quando maior que zero).
  - Gráficos: custo por `modelo` (colunas), custo por `etapa` (colunas), tokens por `tipo`, tokens por `cli`, execuções por `status` (colunas), duração p95 por `cli` e `etapa`.
- **Qualidade:**
  - Números: primeira passada verde na janela em `%` (unidade nova `pct`, verde ÷ total), gates com status diferente de passou na janela, achados de revisão na janela, iterações médias por story (soma de `chronos_story_iteracoes` ÷ `chronos_encerramentos{workflow="StoryWorkflow"}`).
  - Gráficos: gates por `gate` e `status` (colunas), gates reprovados por `componente`, achados por `categoria` (colunas), primeira passada verde e vermelho (colunas).
- Valores de rótulo que são códigos `fabrica.motivo.*` aparecem traduzidos. Os textos desses códigos vão para a configuração da página, a partir dos catálogos.
- Unidades novas no JS: `usd` (moeda com `Intl.NumberFormat`, currency USD) e `pct` (0 a 1 mostrado em %). O `Limitar` trata `pct` como máximo, igual a `s` e `B`.
- O teste `TestDefinicoesEstaoNaPagina` cobre as listas novas no JS e os textos de cada definição.
- O modo demo usa a flag `--demo` que já existe em `chronos painel`. As séries de exemplo são determinísticas (sem aleatório) e marcadas `demo: true` na resposta. A UI mostra a marca "dados de exemplo" no cartão.

**Never:** Mudar nomes de métrica ou rótulo (contrato da 3/6 e da 4/6). Consultar o Prometheus do navegador. Tirar painéis existentes. Texto de usuário fora dos catálogos.

</frozen-after-approval>

## Code Map

- `installer/internal/painel/prometheus.go` -- `definicao`, `definicoes`, `Coletar`, `Limitar`. Acrescentar `grupo` e o filtro.
- `installer/internal/painel/servidor.go` -- `metricas()` (`?grupo`), `chavesPagina`, a montagem da configuração da página (`pagina()`) e o campo de demo do `Servidor`. Ver como `chronos painel --demo` chega aqui em `installer/internal/cli` (procurar `--demo`).
- `installer/internal/painel/estatico/painel.js` -- `VISTAS`, `montarSaude`/`carregarMetricas` (modelo para as abas novas), `fmt`, `partes`, `escalaY`, `tile`, `cartao`, `GraficoTempo`, `nomeSerie`, `ALERTA`.
- `installer/internal/painel/pagina.html` e `estatico/painel.css` -- contêineres `v-ia`, `v-qualidade` e a seção nova em `v-fluxo`.
- `installer/internal/painel/prometheus_test.go` -- `TestDefinicoesEstaoNaPagina` e `TestMetricasDePontaAPonta`.
- `comum/i18n/locales/{pt-BR,es-419,en}.json` -- chaves `painel.*`. Os códigos `fabrica.motivo.*` já existem nos catálogos.
- `workers/fabrica/domain/metricas.go` -- nomes e rótulos de contrato (só leitura).

## Tasks & Acceptance

**Execution:**
- [x] `prometheus.go` -- `grupo`, filtro, definições novas e `Limitar` para `pct`
- [x] `servidor.go` -- `?grupo`, chaves, textos de motivo na configuração e séries de exemplo no demo
- [x] `pagina.html`, `painel.js` e `painel.css` -- abas, seção, unidades e marca de demo
- [x] catálogos -- todas as chaves novas nos três idiomas
- [x] testes -- filtro por grupo, demo e listas do JS

**Acceptance Criteria:**
- Given o Prometheus com séries `chronos_ia_*`, when a aba IA abre, then o custo na janela aparece em US$ e os gráficos por modelo e etapa têm dados.
- Given `chronos painel --demo` sem dados `chronos_*`, when as abas IA, Qualidade e Fluxo abrem, then todos os cartões mostram exemplos marcados como "dados de exemplo".
- Given `GET /api/metricas` sem `grupo`, then a resposta é a mesma de antes (saúde e workers).

## Implementation Notes

- Checkpoint 1 dado por antecipação: o usuário pediu "faça tudo" e escolheu as seis entregas em sequência.
- A 5/6 (OpenTelemetry do Claude Code) está em rascunho, à espera de decisão por causa de dado pessoal. Esta entrega não depende dela.

## Review Triage Log

- **medium — patch:** o modo demo escondia erros do Prometheus e trocava zeros reais por exemplos. Agora troca só quando o grupo inteiro está sem dados e sem erro (`trocarPorExemplos`).
- **low — patch:** corrida de dados nos testes (mutex), nil no teste do demo, spinner parado por pedido de outra aba, Qualidade sem selo e sem alerta em `q_gates_falhos`, texto do `--demo` e README.
- **gap — patch:** novo teste de que a página leva `demo` e `motivos` na configuração.
- **defer:** o selo só atualiza com a aba aberta; não há teste que execute o JS.
- **false:** catálogos fora do diff (excluídos de propósito do arquivo de revisão); grupos misturados com Prometheus desligado (o JS nunca mistura); motivo ausente num catálogo (o teste exige as mesmas chaves).
- **low — rejeitado:** grupo desconhecido sem erro, exemplos fixos em relação à janela, dois interruptores de demo, filtros visíveis sobre a seção da fábrica, rótulo de período antigo, guarda de zero em `q_primeira_verde`.
- Ponta a ponta (servidor de desenvolvimento, worker real e Prometheus em container): os alvos ficaram `up`, as 54 consultas rodaram sem erro e a aba IA renderizou no Chrome.

## Verification

**Commands:**
- `make chronos-test` -- expected: verde
- `cd comum && go test ./...` -- expected: verde
- Sintaxe do JS: `osascript -l JavaScript -e 'ObjC.import("Foundation"); new Function($.NSString.stringWithContentsOfFileEncodingError("installer/internal/painel/estatico/painel.js",4,null).js); "ok"'` (o `node` local está quebrado) -- expected: `ok`
