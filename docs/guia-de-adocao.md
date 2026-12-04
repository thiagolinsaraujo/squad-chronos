# Guia de adoção

Para outra squad Chronos que quer trazer daqui o que faz sentido no seu contexto. O guia lista o que existe, onde está, do que depende e como trazer. Não é preciso adotar tudo, nem nesta ordem.

**Como trazer**
- **Copiar:** funciona como está.
- **Adaptar:** a estrutura serve, mas os nomes, comandos ou políticas mudam.
- **Ideia:** vale a decisão, não o código.

**Situação**
- **Pronto:** implementado e testado aqui.
- **Decidido:** está num ADR, mas ainda não foi implementado.
- **Planejado:** está no `epics.md`, aguardando aprovação.

## 1. Governança e documentação

| Item | O que resolve | Onde | Situação | Como trazer |
|---|---|---|---|---|
| ADRs enxutos | ADR só para decisão difícil de reverter, em uma página. Decisão reversível vira uma linha num registro | [ADR 0010](adr/0010-adrs-enxutos.md), [`decisoes.md`](decisoes.md), [`template.md`](adr/template.md) | Pronto | Copiar a regra e o modelo |
| Regras para agentes | Um `AGENTS.md` curto, com as regras que valem para gente e para IA, e um `CLAUDE.md` que só o importa | [`AGENTS.md`](../AGENTS.md) | Pronto | Adaptar ao seu repositório |
| Estrutura da squad | Papéis, fases, gates, roteamento e observabilidade num documento só | [`squad/README.md`](squad/README.md), [`squad/fluxo.md`](squad/fluxo.md) | Pronto | Adaptar |
| Guia Temporal | Determinismo, versionamento e replay, para ler antes de mexer em workflow | [`temporal/guia-temporal.md`](temporal/guia-temporal.md) | Pronto | Copiar |
| Apresentação | A squad agêntica explicada em 13 slides, com notas do apresentador | [`apresentacao/`](apresentacao/) | Pronto | Adaptar o conteúdo |

## 2. Fábrica e orquestração

| Item | O que resolve | Onde | Situação | Como trazer |
|---|---|---|---|---|
| Temporal no lugar do bmad-loop | Fluxo determinístico, retomável e auditável, com agentes não determinísticos por dentro | [ADR 0001](adr/0001-temporal-como-orquestrador.md), [ADR 0003](adr/0003-temporal-substitui-bmad-loop.md) | Pronto | Ideia (se já usa Temporal, só confira) |
| Workflows da fábrica | `OnboardingProjetoWorkflow`, `PlanejamentoWorkflow`, `SprintWorkflow` e `StoryWorkflow`, com signals `decidir` e `alterarRoteamento` e query `estado` | [ADR 0006](adr/0006-arquitetura-da-fabrica.md), [`fabrica/arquitetura.md`](fabrica/arquitetura.md), [`workers/fabrica/`](../workers/fabrica/) | Pronto | Adaptar. Os nomes são contrato: mantenha os seus, ou adote estes de uma vez |
| Pausa humana com motivo | A story para em código de motivo (`fabrica.motivo.*`) até uma pessoa decidir | `workers/fabrica/workflows/` | Pronto | Copiar a ideia dos códigos, sem texto no estado |
| Fila por CLI e ambiente | `ia-claude`, `ia-codex`, `ia-claude-macos`: o pacote declara o ambiente e o worker sobe com `--ambiente` | [ADR 0006](adr/0006-arquitetura-da-fabrica.md), [`infra/workers/`](../infra/workers/) | Pronto | Copiar |
| Revisão em outra CLI | Segregação de funções: quem implementa não revisa | `StoryWorkflow` | Pronto | Ideia, barata de trazer |
| Search attribute `Etapa` | Cada transição grava a etapa, e o painel lê dali | [ADR 0005](adr/0005-instalador-e-ambiente-local.md) | Pronto | Copiar, se for usar o painel |
| Temporal em produção | Como sair do ambiente local | [ADR 0007](adr/0007-temporal-em-producao.md) | Decidido | Ideia |

## 3. Qualidade

| Item | O que resolve | Onde | Situação | Como trazer |
|---|---|---|---|---|
| Gates com nomes padronizados | `instalar`, `formatar`, `lint`, `build`, `testar`, `seguranca`… O comando vem do pacote de ecossistema. Quem roda é a fábrica, não a IA | [`squad/README.md`](squad/README.md#gates-de-qualidade) | Pronto | Copiar os nomes e as quatro regras |
| Nenhuma aprovação com zero gates | Um ecossistema inexistente não aprova mais a story sem verificar nada | Story 1.6, [`fabrica/arquitetura.md`](fabrica/arquitetura.md) | Pronto | Copiar. Vale conferir se a sua fábrica tem o mesmo buraco |
| Falhas de confiança F1 a F7 | Lista do que deixa a IA contornar a verificação: gates lidos do worktree, `aprovar` no limite, commit na revisão, autor da decisão, arquivo de resultado, credenciais herdadas, scanners que passam sem proteger | [ADR 0008](adr/0008-refinamento-bdd-e-pipeline-de-qualidade.md), Epic 1 em [`epics.md`](../_bmad-output/planning-artifacts/epics.md) | Decidido (Epic 1 em andamento) | **Ideia, e a mais valiosa:** audite a sua fábrica contra esta lista |
| Refinamento BDD e pipeline da story | Gherkin aprovado pelo PM, testes de aceitação antes do código, teste mutante, desempenho, com limites de iteração por tipo | [ADR 0008](adr/0008-refinamento-bdd-e-pipeline-de-qualidade.md), [`squad/pipeline-da-story.md`](squad/pipeline-da-story.md) | Decidido (ondas 2 a 4) | Ideia |
| Segurança no desenvolvimento | Gates de segredos, SAST, dependências, imagem e ataque, com regras de bloqueio | [ADR 0009](adr/0009-seguranca-no-desenvolvimento.md), [`squad/seguranca.md`](squad/seguranca.md) | Decidido | Adaptar à política da empresa |
| Epic 2 | Gates de segredos (gitleaks) e SAST (Semgrep), scanner comum (OSV-Scanner), evals dos skills, tempo de ciclo no painel | [`epics.md`](../_bmad-output/planning-artifacts/epics.md) | Planejado, com Gherkin pronto | Copiar as stories e ajustar |

## 4. Produtos e stacks

| Item | O que resolve | Onde | Situação | Como trazer |
|---|---|---|---|---|
| Perfil do projeto | `.chronos/projeto.yaml` declara componentes, ecossistema e arquitetura de cada produto, inclusive monorepo | [`squad/perfil-do-projeto.md`](squad/perfil-do-projeto.md) | Pronto | Copiar o formato |
| Pacotes de ecossistema | 13 stacks (JVM, Go, Node, Python, .NET, mobile, IaC…) com comandos de gate, convenções e checklist | [`ecossistemas/`](ecossistemas/README.md) | Pronto | Copiar os que usam e ajustar os comandos |
| Catálogo de arquiteturas | Padrões e a regra de escolha que o arquiteto segue | [`arquitetura/padroes.md`](arquitetura/padroes.md) | Pronto | Adaptar ao padrão da empresa |
| Fábrica agnóstica à stack | Nenhum workflow decide por linguagem. Stack nova é pacote novo | [ADR 0004](adr/0004-squad-agnostica-de-ecossistema.md) | Pronto | Ideia |

## 5. Operação e observabilidade

| Item | O que resolve | Onde | Situação | Como trazer |
|---|---|---|---|---|
| Instalador `chronos` | Sobe Temporal, Postgres e Prometheus locais, tem guia de próximos passos, `doctor` e i18n (pt-BR, es-419, en) | [`installer/`](../installer/README.md) | Pronto | Copiar, se não tiverem um |
| Painel com cinco abas | Quadro, Fluxo, Saúde, IA e Qualidade, com `--demo` para dados de exemplo | [`installer/internal/painel/`](../installer/internal/painel/) | Pronto | Copiar. Depende das métricas abaixo |
| Métricas da fábrica | `chronos_*`: lead time, tempo por etapa, espera humana, gates, primeira passada, achados, iterações | Emenda ao [ADR 0006](adr/0006-arquitetura-da-fabrica.md), [`fabrica/arquitetura.md`](fabrica/arquitetura.md) | Pronto | Copiar. Os nomes são contrato |
| Tokens e custo por execução | Lidos do JSON das CLIs (Claude Code e Codex verificados; Gemini não), por CLI, modelo e etapa | `workers/fabrica/adapters/consumo.go` | Pronto | Copiar. É a base para otimizar tokens (seção 6) |
| Sem dado pessoal nas métricas | A telemetria OpenTelemetry do Claude Code fica desligada, porque envia e-mail e IDs da conta | [`decisoes.md`](decisoes.md) | Decidido | Ideia: confira com a área de segurança antes de ligar |
| CI | Formatação, testes, `workflowcheck`, integração e build | [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) | Pronto | Copiar |

## 6. Contexto e tokens

Propostas, ainda não implementadas aqui. Em ordem de retorno esperado:

1. **Medir antes de otimizar.** Rode de 5 a 10 stories reais e veja na aba IA:
   - em que etapa e em que modelo o gasto se concentra;
   - quantos turnos cada execução leva;
   - a taxa de cache, ou seja, `cache_leitura` dividido por `entrada` mais `cache_leitura`.
2. **Gates que se corrigem sem IA.** A fábrica roda o formatador (e o `lint --fix`, quando é seguro) antes de verificar. Uma iteração de IA para corrigir formatação é o desperdício mais fácil de cortar.
3. **Retorno de gate mais enxuto.** Hoje a correção recebe os últimos 12 KB da saída dos gates. Mandar só os gates vermelhos, sem barras de progresso e sem frames de bibliotecas, corta tokens e ruído.
4. **Teto por execução e orçamento por story.** Use `--max-turns` onde a CLI oferecer. Um custo acima do orçamento da story vira escalonamento, do mesmo jeito que o limite de iterações.
5. **Modelo por etapa.** Um modelo menor para corrigir gate simples e rascunhar. O maior para implementar e revisar.
   - Muda o payload de `alterarRoteamento`, então exige emenda ao ADR 0006.
   - Valide com evals (story 2.4) antes, para não trocar qualidade por economia.
6. **Início do prompt estável.** Regras fixas, skill e fatos persistentes sempre na mesma ordem, e o que varia (story, saída de gate) no fim. Isso aumenta a taxa de cache, que o item 1 mede.
7. **Ler menos código.** Ripgrep e ast-grep, e um MCP de navegação por símbolos (como o Serena), em teste numa story real antes de adotar. Documentação de biblioteca via MCP (como o Context7) só na implementação.

Os pacotes de ecossistema são pequenos (cerca de 4 KB cada), então transformá-los em skills rende pouco.

## O que não trazer

- **O produto de exemplo `onboarding-cartao`** e os artefatos de revisão dele em `_bmad-output/review-artifacts/`. São exemplo, não referência.
- **`_bmad/custom/*.user.toml`** e qualquer configuração pessoal.
- **O `bmad-loop-setup`:** a orquestração é do Temporal (ADR 0003).

## Como pedir à sua squad

Um ponto de partida para o agente da squad do trabalho:

> Leia `docs/guia-de-adocao.md` em https://github.com/thiagolinsaraujo/squad-chronos e compare cada item com a nossa squad. Para cada um, diga se já temos, se vale trazer (copiar, adaptar ou só a ideia) e o que muda no nosso contexto. Comece pela lista de falhas F1 a F7 do ADR 0008. Não altere nada: entregue uma tabela e uma proposta de ordem.
