# Estrutura da squad

## O que é uma squad agêntica

**Squad agêntica** é um time de desenvolvimento em que os papéis (analista, PM, UX, arquiteto, dev, revisor, QA) são exercidos por agentes de IA, cada um com escopo, contexto e entregável definidos. O time trabalha num fluxo orquestrado e determinístico, a qualidade passa por gates objetivos e as decisões de produto, arquitetura e risco ficam com pessoas.

| Elemento | Na squad-chronos |
|---|---|
| Papéis especializados | Personas BMAD, uma por papel; um agente não faz o trabalho de outro |
| Fluxo da fábrica | O Temporal decide a etapa, as iterações e o escalonamento; o modelo executa dentro da etapa |
| Verificação objetiva | Gates rodados pela fábrica, não pela IA; revisão por outra IA, em outra CLI |
| Humano na decisão | Pessoas aprovam brief, PRD, arquitetura, Gherkin e escalonamentos, e autorizam deploy, apply e publicação. Push do ramo e PR da story são automáticos |

Ela **não é** um copiloto (no copiloto, a pessoa executa e a IA sugere), **não é** autonomia total (sem gates e aprovações sobra um agente sem controle) e **não é** presa a uma stack (o que muda por produto é o contexto). "Squad virtual" é sinônimo aceito para quem não é da área técnica; o termo oficial é "squad agêntica".

## Estrutura

A squad tem **papéis fixos** (as personas BMAD) e um **fluxo fixo** (orquestrado pelo Temporal, ADR 0003). O que muda de um produto para outro é o **contexto** que cada papel recebe: o perfil do projeto e os pacotes de ecossistema (ADR 0004).

```
            ┌───────────────────────── fixo ─────────────────────────┐
 Produto ─► │  Papéis BMAD  +  Workflows Temporal  +  Gates de qualidade │
            └───────────────▲──────────────────────────▲─────────────┘
                            │ contexto                 │ comandos
              .chronos/projeto.yaml  ──►  docs/ecossistemas/<id>.md
                            └──► docs/arquitetura/padroes.md
```

## Papéis e o que cada um consome

| Persona | Papel | Depende da stack? | O que lê do contexto | Entrega |
|---|---|---|---|---|
| Mary | Analista | Não | — | Product brief, pesquisa |
| John | Product Manager | Não | Restrições de plataforma (web, mobile, API) | PRD, épicos, stories |
| Sally | UX Designer | Só a plataforma | Plataforma do componente (web, iOS, Android, multiplataforma) | DESIGN.md e EXPERIENCE.md |
| Winston | Arquiteto | **Sim** | Catálogo de arquiteturas, pacotes candidatos | Arquitetura e `.chronos/projeto.yaml` (ADR só nos casos abaixo) |
| Amelia | Desenvolvedora | **Sim** | Pacote do componente: convenções, estrutura, comandos | Código e testes |
| Revisor | Code review (outra IA) | **Sim** | Checklist de revisão do pacote e regras da arquitetura | Achados da revisão |
| Murat | Arquiteto de testes | **Sim** | Pirâmide de testes e ferramentas do pacote | Plano de testes, automação, CI |

O revisor é o skill `bmad-code-review` executado por uma CLI diferente da que implementou (segregação de funções). Personas CIS (brainstorming, design thinking etc.) são opcionais e não dependem da stack.

## Fases

| Fase | Skill BMAD | Saída | Aprovação humana |
|---|---|---|---|
| 0. Onboarding | `bmad-project-context` + detecção (`OnboardingProjetoWorkflow`, activity `DetectarEcossistema`) | `.chronos/projeto.yaml`, `.chronos/ecossistemas/` | Tech lead confirma o perfil |
| 1. Análise | `bmad-product-brief` | Brief | Product owner |
| 2. Planejamento | `bmad-prd`, `bmad-ux` | PRD, UX | Product owner, design |
| 3. Solução | `bmad-architecture`, `bmad-create-epics-and-stories`, `bmad-sprint-planning` | Arquitetura, stories por componente | Arquiteto |
| Refinamento (por história) | Gherkin com `@AC` e `@SEC`; design e ameaças quando o risco é alto | História pronta | PM aprova o Gherkin no PR; tech lead aprova o design |
| 4. Implementação | `bmad-build-auto` → gates → `bmad-code-review` | Código integrado | Tech lead (escalonamentos) |

O refinamento por história e o pipeline de nove passos estão decididos (ADR 0008, detalhe em [`pipeline-da-story.md`](pipeline-da-story.md)), mas entram em ondas; o que já roda está no [fluxograma](fluxo.md), com a situação de cada caixa.

Em greenfield, a fase 0 produz um perfil provisório e quem fecha ecossistema, framework e arquitetura é a fase 3. Em projeto existente, a fase 0 detecta o que já existe e a arquitetura **respeita** esse estado; mudar a stack exige ADR no produto.

**ADR no produto** só para mudar a stack, migrar a arquitetura ou mudar um contrato público (ADR 0010). As demais decisões ficam no documento de arquitetura do produto.

## Gates de qualidade

Os gates usam nomes padronizados, iguais em todos os pacotes. O comando real vem do pacote, sobrescrito pelo perfil do projeto quando houver.

| Gate | Para quê | Obrigatório por padrão |
|---|---|---|
| `instalar` | Dependências reprodutíveis (lockfile) | Sim |
| `formatar` | Formatação sem diferenças | Sim |
| `lint` | Análise estática | Sim |
| `tipos` | Checagem de tipos, quando a linguagem não compila | Quando o pacote define |
| `build` | Compila ou empacota | Sim |
| `testar` | Testes unitários | Sim |
| `testar_integracao` | Testes com dependências reais (Testcontainers etc.) | Configurável |
| `testar_e2e` | Fluxos ponta a ponta (Playwright, Maestro…) | Configurável |
| `arquitetura` | Regras de dependência entre camadas e módulos | Quando o pacote define |
| `seguranca` | Vulnerabilidades em dependências e na configuração | Sim |

Regras:

1. **A fábrica roda os gates**, não a IA. Depois do `bmad-build-auto`, a activity `ExecutarVerificacoes` executa os gates do componente no worktree e devolve o resultado de cada um ao workflow.
2. **Gate vermelho volta para a implementação** com a saída do comando como contexto, e conta no limite de iterações.
3. **A revisão começa só com gates verdes.** O revisor gasta tempo com design e regra de negócio, não com lint.
4. **Gates com efeito externo nunca rodam automaticamente** (`terraform apply`, deploy, publicação de pacote). Eles viram pausa para aprovação humana.

## Gates planejados

Decididos e ainda não implementados. Entram com os mesmos nomes padronizados, com o comando no pacote de ecossistema.

| Gate | Para quê | Quando |
|---|---|---|
| `testar_aceitacao` | Cada cenário do Gherkin tem teste, escrito antes do código | Onda 2 (ADR 0008) |
| `segredos` | Segredo no código reprova (gitleaks proposto) | Epic 2, story 2.1 |
| `sast` | Falhas comuns de código (Semgrep proposto) | Epic 2, story 2.2 |
| `mutacao` | 100% dos mutantes válidos mortos no código alterado, em risco médio e alto | Onda 3 (ADR 0008) |
| `imagem` | Vulnerabilidades na imagem de container | Onda 3 (ADR 0009) |
| `desempenho` | p95, erros e vazão no orçamento, em caminho crítico | Onda 4 (ADR 0008) |

O gate `ataque` (passo 8A) já roda quando o perfil tem o bloco `ataque`: ver [`seguranca.md`](seguranca.md#6-gates) e o ADR 0011. Nenhum pacote traz comando de DAST; sem ele, só o agente atacante roda.

## Monorepo e projetos poliglotas

O perfil lista **componentes**, cada um com caminho, ecossistema e arquitetura próprios. Toda story indica o(s) componente(s) que altera. A implementação recebe o pacote de cada componente afetado, e os gates rodam por componente. Uma story que cruza componentes (ex.: contrato de API e frontend) deve ter critérios de aceite para os dois lados.

## Como o contexto chega à IA

1. O onboarding copia os pacotes usados para `.chronos/ecossistemas/` no repositório do produto e cria overrides em `_bmad/custom/` do produto, apontando para esses arquivos e para `.chronos/projeto.yaml` (ex.: `persistent_facts = ["file:{project-root}/.chronos/projeto.yaml", "file:{project-root}/.chronos/ecossistemas/jvm.md"]` nos skills de arquitetura, build, code review e testes).
2. A activity que chama a CLI inclui no prompt o componente da story e os comandos de gate resolvidos.
3. Atualizar um pacote na fábrica não altera produtos já em andamento. A atualização é uma story no produto, que copia a nova versão.

## Roteamento por ambiente

Pacotes com `requisitos_worker` especiais (ex.: iOS precisa de macOS e Xcode) só podem ser atendidos por workers que tenham essas capacidades. Há uma fila por CLI e ambiente (`ia-claude-macos`): o pacote declara `ambiente_worker` e o worker sobe com `--ambiente`. O padrão `ia-<cli>` continua valendo para workers Linux com as toolchains comuns (ADR 0006, `infra/workers/`).

## Observabilidade

O painel (`chronos painel --abrir`; `--demo` para exemplos) tem cinco abas:

| Aba | Mostra | Fonte |
|---|---|---|
| Quadro | Execuções por etapa | Search attribute `Etapa` |
| Fluxo | Funil, idade e espera; lead time, tempo por etapa, espera humana por motivo, pendências e encerramentos | Execuções e métricas `chronos_*` |
| Saúde | Servidor Temporal e workers (duração e falhas por activity, vagas, pollers) | Prometheus: servidor e `/metrics` do worker |
| IA | Custo, tokens por tipo, CLI e modelo, execuções e duração | `chronos_ia_*` |
| Qualidade | Primeira passada verde, gates, achados de revisão, iterações | `chronos_*` |

Os nomes e rótulos das métricas `chronos_*` são contrato; a tabela está na emenda ao [ADR 0006](../adr/0006-arquitetura-da-fabrica.md) e o comportamento em [`docs/fabrica/arquitetura.md`](../fabrica/arquitetura.md). Nenhum rótulo leva dado pessoal. A telemetria OpenTelemetry do Claude Code fica desligada porque mandaria e-mail e IDs da conta ([`docs/decisoes.md`](../decisoes.md)).

## Próximos passos

1. **Epic 1, Fábrica confiável** (stories 1.1 a 1.21, em `_bmad-output/planning-artifacts/epics.md`): fechar as falhas F1 a F7. Até lá, um gate verde ainda não é prova, porque quem implementa consegue contornar parte da verificação.
2. **Epic 2, Fábrica medida e protegida** (stories 2.1 a 2.7, aguardando aprovação do PM): gates de segredos e de análise estática antes do push, scanner de dependências comum, evals dos skills, tempo de ciclo no painel, gates novos nos produtos em andamento e override de ADR.
3. **Ondas 2 a 4 do ADR 0008:** testes de aceitação antes do código, teste mutante, performance e ataque automatizado.

## Referências

- Pacotes: [`docs/ecossistemas/`](../ecossistemas/README.md)
- Arquiteturas: [`docs/arquitetura/padroes.md`](../arquitetura/padroes.md)
- Perfil do projeto: [`perfil-do-projeto.md`](perfil-do-projeto.md)
- Orquestração: ADR 0001, ADR 0003; SDK da fábrica: ADR 0002; workflows, activities e contratos: ADR 0006 e [`docs/fabrica/arquitetura.md`](../fabrica/arquitetura.md)
- Pipeline da story: [`pipeline-da-story.md`](pipeline-da-story.md) e [`seguranca.md`](seguranca.md) (ADRs 0008 e 0009)
- Quando escrever ADR: ADR 0010; decisões reversíveis: [`docs/decisoes.md`](../decisoes.md)
- Worker e comandos: [`workers/fabrica/README.md`](../../workers/fabrica/README.md)
