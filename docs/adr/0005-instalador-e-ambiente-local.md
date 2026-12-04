# ADR 0005 — Instalador `chronos`, ambiente Temporal local e contrato de acompanhamento

- **Status:** Aceito
- **Data:** 2026-11-14

## Contexto

Squads de vários países precisam instalar a fábrica sem clonar este repositório nem montar o ambiente na mão. Precisam também de mensagens no próprio idioma, de um Temporal rodando em Docker para acompanhar as execuções e de orientação sobre o que fazer depois da instalação. O dashboard de etapas, previsto para a fase 2, depende de um contrato estável para saber em que etapa cada story está.

## Opções consideradas

| Critério | Go | Node/TypeScript | Python | Shell + PowerShell |
|---|---|---|---|---|
| Runtime na máquina do usuário | Nenhum (binário único) | Node | Python | Shell/PowerShell |
| Multiplataforma | Compilação cruzada | Sim | Sim | Dois scripts para manter |
| Ambientes corporativos restritos (proxy, sem registry) | Melhor | Depende de npm | Depende de PyPI | Bom |
| Testes e i18n | Bons | Bons | Bons | Fracos |

## Decisão

1. **CLI `chronos` em Go**, em `installer/`, só com a biblioteca padrão e `go.yaml.in/yaml/v3`. O ADR 0002 depois adotou Go também para os workers, e o código de detecção pode ser compartilhado.
2. **Binário autocontido:** os arquivos do ambiente (`infra/temporal/`) e os pacotes de ecossistema (`docs/ecossistemas/`) são embutidos no build (`make chronos`). A instalação grava tudo em `CHRONOS_HOME` (padrão `~/.chronos`) e não depende do repositório.
3. **Idiomas:** `pt-BR`, `es-419` e `en`, em catálogos JSON (`comum/i18n/locales/`, compartilhados com o worker desde o ADR 0006). O fallback é `en`. A ordem de escolha é: `--idioma` → `CHRONOS_IDIOMA` → configuração salva → variáveis de locale do sistema. Um teste garante que todos os catálogos têm as mesmas chaves. O idioma também pode ser aplicado ao BMAD de um produto (`communication_language` e `document_output_language`).
4. **Temporal em Docker** com `temporalio/server` + `temporalio/admin-tools`, seguindo o compose oficial atual (a imagem `auto-setup` parou de ser publicada na 1.29). O ambiente também tem:
   - senha do Postgres gerada na instalação;
   - setup de schema idempotente;
   - um serviço de setup que cria o namespace e os search attributes;
   - portas configuráveis, com a UI em 8233 por padrão para evitar o conflito frequente com a 8080.
5. **Comandos:** `install`, `up`, `down`, `status`, `logs`, `doctor`, `guia`, `painel`, `perfil detectar`, `perfil validar`, `bmad idioma`, `versao`.
6. **Guia pós-instalação interativo** (`chronos guia`). Cada passo tem uma verificação automática, e o guia mostra sempre o primeiro passo pendente. Ações seguras (subir o ambiente, gerar o perfil) podem ser executadas do próprio guia. Ações manuais (instalar Docker, autenticar CLIs de IA) mostram instruções e são verificadas de novo.
7. **Acompanhamento:**
   - **Painel da squad** (`chronos painel`): servidor local servido pelo próprio binário, em `127.0.0.1:8234`, com três abas: **Quadro**, **Fluxo** e **Saúde** (ver emenda de 2026-11-20). O Quadro lê a visibilidade pela **API HTTP do Temporal** (porta 7243, exposta só em `127.0.0.1`) com a consulta `Etapa IS NOT NULL AND (ExecutionStatus = "Running" OR CloseTime > <janela>)`, sem depender do SDK. Mostra uma coluna por etapa, filtros por squad, país e projeto, e o resumo de stories em andamento, aguardando decisão humana, com falha e concluídas. Cada card abre o histórico na Temporal UI. Os textos seguem o idioma da instalação.
   - **Modo demo** (`chronos painel --demo` / `--limpar-demo`): inicia execuções do tipo `ChronosDemoWorkflow`, na fila `chronos-demo` e sem worker, já com search attributes, para mostrar o painel antes de existirem workflows reais. Elas expiram em 24 h, e o painel esconde as que já foram encerradas.
   - **Prometheus** (perfil `observabilidade` do compose, ligado por padrão e desligável com `--observabilidade=false`): coleta as métricas do servidor (`PROMETHEUS_ENDPOINT`) e expõe a API só em `127.0.0.1:8235`, de onde a aba Saúde do painel lê. O Grafana previsto na versão original desta decisão foi removido (emenda de 2026-11-20).

### Contrato de acompanhamento (search attributes)

Criados no namespace pelo setup. Todos são `Keyword`, porque a visibilidade em SQL aceita poucos atributos por tipo.

| Atributo | Conteúdo |
|---|---|
| `Squad` | Identificador da squad |
| `Pais` | Código ISO 3166-1 alfa-2 (ex.: `BR`, `MX`, `CO`) |
| `Projeto` | `projeto` do `.chronos/projeto.yaml` |
| `Componente` | `componentes[].id` afetado |
| `Story` | Identificador da story |
| `Etapa` | Etapa atual do fluxo (valores abaixo) |

Valores de `Etapa`: `onboarding`, `analise`, `planejamento`, `solucao`, `implementacao`, `verificacao`, `revisao`, `aguardando-humano`, `integracao`, `concluida`, `devolvida`, `falhou`.

Os workflows **devem** atualizar `Etapa` a cada transição (upsert de search attribute). Esses nomes e valores são contrato: mudá-los exige ADR.

## Consequências

- Uma squad nova instala com um binário e `chronos install`, sem Git, Go ou clone.
- O build exige o passo `make chronos`, que copia os assets antes do `go build`.
- Traduzir para um idioma novo é adicionar um arquivo JSON; o teste de catálogos acusa chaves faltando.
- Distribuição assinada (GoReleaser, cosign, Homebrew, Scoop, winget) fica para depois da fase 1.
- O painel só mostra execuções que publicam `Etapa`. Enquanto os workflows reais (em Go, ADR 0002) não forem implementados, ele exibe apenas as execuções de demonstração.
- O perfil `equipe` (compose) não serve para produção. Produção usa Helm ou Temporal Cloud e é decisão da arquitetura.

## Emenda (2026-11-20): painel no lugar do Grafana

O Grafana saiu do ambiente local. As métricas do Temporal passaram para a aba **Saúde** do próprio painel (`chronos painel`), que lê o Prometheus pela API HTTP dele.

- **Por quê:** um painel só, no idioma da instalação, sem container, senha de admin ou dashboard provisionado à parte. O Grafana mostrava títulos só em inglês e ficava separado do quadro de etapas.
- **Abas do painel:**
  - **Quadro:** colunas por etapa, como antes.
  - **Fluxo:** indicadores calculados das mesmas execuções e com os mesmos filtros: stories por etapa, situação por squad, idade das execuções abertas, concluídas por dia, lead time mediano e fila de decisões humanas.
  - **Saúde:** os mesmos indicadores do dashboard antigo (resultados, backlog por task queue, requisições, latência p95, erros, persistência), com seleção de período, zoom por arraste, mira sincronizada entre os gráficos, legenda que oculta ou isola séries e tabela equivalente a cada gráfico.
- **Contrato:** o painel expõe `GET /api/metricas?inicio=&fim=` (segundos Unix). As consultas PromQL são fixas no instalador (`installer/internal/painel/prometheus.go`). O navegador só escolhe o intervalo, limitado a no mínimo 5 minutos e no máximo 31 dias, com cerca de 90 pontos por série.
- **Mudanças na instalação:** `--porta-grafana` virou `--porta-prometheus` (padrão 8235). O `.env` troca `GRAFANA_PORT` e `GRAFANA_ADMIN_PASSWORD` por `PROMETHEUS_PORT`. O `chronos doctor` verifica `prometheus` em vez de `grafana`. O `chronos up` passa `--remove-orphans`, o que remove o container do Grafana de instalações antigas.
- **Consequência:** a aba Saúde só tem dados com o `chronos painel` no ar. Não há alertas: para alertas ou retenção longa, use a observabilidade de produção (ADR 0007).
