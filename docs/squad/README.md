# Estrutura da squad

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
| 4. Implementação | `bmad-build-auto` → gates → `bmad-code-review` | Código integrado | Tech lead (escalonamentos) |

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

## Monorepo e projetos poliglotas

O perfil lista **componentes**, cada um com caminho, ecossistema e arquitetura próprios. Toda story indica o(s) componente(s) que altera. A implementação recebe o pacote de cada componente afetado, e os gates rodam por componente. Uma story que cruza componentes (ex.: contrato de API e frontend) deve ter critérios de aceite para os dois lados.

## Como o contexto chega à IA

1. O onboarding copia os pacotes usados para `.chronos/ecossistemas/` no repositório do produto e cria overrides em `_bmad/custom/` do produto, apontando para esses arquivos e para `.chronos/projeto.yaml` (ex.: `persistent_facts = ["file:{project-root}/.chronos/projeto.yaml", "file:{project-root}/.chronos/ecossistemas/jvm.md"]` nos skills de arquitetura, build, code review e testes).
2. A activity que chama a CLI inclui no prompt o componente da story e os comandos de gate resolvidos.
3. Atualizar um pacote na fábrica não altera produtos já em andamento. A atualização é uma story no produto, que copia a nova versão.

## Roteamento por ambiente

Pacotes com `requisitos_worker` especiais (ex.: iOS precisa de macOS e Xcode) só podem ser atendidos por workers que tenham essas capacidades. Há uma fila por CLI e ambiente (`ia-claude-macos`): o pacote declara `ambiente_worker` e o worker sobe com `--ambiente`. O padrão `ia-<cli>` continua valendo para workers Linux com as toolchains comuns (ADR 0006, `infra/workers/`).

## Referências

- Pacotes: [`docs/ecossistemas/`](../ecossistemas/README.md)
- Arquiteturas: [`docs/arquitetura/padroes.md`](../arquitetura/padroes.md)
- Perfil do projeto: [`perfil-do-projeto.md`](perfil-do-projeto.md)
- Orquestração: ADR 0001, ADR 0003; SDK da fábrica: ADR 0002; workflows, activities e contratos: ADR 0006 e [`docs/fabrica/arquitetura.md`](../fabrica/arquitetura.md)
- Pipeline da story: [`pipeline-da-story.md`](pipeline-da-story.md) e [`seguranca.md`](seguranca.md) (ADRs 0008 e 0009)
- Quando escrever ADR: ADR 0010; decisões menores: [`docs/decisoes.md`](../decisoes.md)
- Worker e comandos: [`workers/fabrica/README.md`](../../workers/fabrica/README.md)
