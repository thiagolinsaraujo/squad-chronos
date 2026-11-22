# ADR 0004 — Squad agnóstica ao ecossistema do produto

- **Status:** Aceito (os nomes de activities e filas foram confirmados no ADR 0006)
- **Data:** 2026-11-14

## Contexto

A fábrica (squad-chronos) vai construir produtos em stacks diferentes: backends em JVM, Go, Node, Python ou .NET; frontends web; apps mobile; infraestrutura como código. Repositórios podem ser monorepos poliglotas. Sem um modelo explícito, cada agente de IA "adivinha" comandos de build e teste, ignora as convenções do framework e mistura estilos de arquitetura.

Duas coisas precisam ficar separadas:

- a **linguagem da fábrica** (SDK dos workers Temporal), decidida no ADR 0002;
- o **ecossistema do produto**, que muda a cada projeto e não pode exigir mudança na fábrica.

## Opções consideradas

1. **Uma squad por stack**, com agentes e workflows dedicados. Duplica o fluxo e multiplica a manutenção.
2. **Deixar a IA inferir tudo do repositório.** É barato, mas os resultados não são reproduzíveis e não há gate objetivo.
3. **Fluxo único e pacotes de ecossistema declarativos.** Os papéis e o workflow são os mesmos; o que muda vem de um pacote por ecossistema e de um perfil por projeto.

## Decisão

Opção 3.

- **Papéis fixos:** os agentes BMAD e o fluxo do ADR 0003 não mudam com a stack. A especialização entra como contexto (`docs/squad/README.md`).
- **Pacotes de ecossistema** em `docs/ecossistemas/<id>.md`: o frontmatter YAML é lido pelos workers e o corpo em Markdown é lido pelos agentes. Cada pacote declara marcadores de detecção, frameworks, comandos de gate padronizados, arquiteturas suportadas, requisitos do worker e checklist de revisão.
- **Catálogo de arquiteturas** em `docs/arquitetura/padroes.md`, com uma regra de escolha: em projeto existente, respeitar a arquitetura atual; em framework opinativo, seguir a convenção dele; nos demais casos greenfield de backend, usar hexagonal.
- **Perfil do projeto** em `.chronos/projeto.yaml`, no repositório do produto (`docs/squad/perfil-do-projeto.md`). Ele declara componentes, caminho, ecossistema, framework, arquitetura e sobrescritas de comandos. Os comandos do projeto prevalecem sobre os do pacote.
- **Gates objetivos:** depois da implementação, a fábrica roda os comandos de gate do componente em uma activity própria, sem depender do relato da IA. A revisão só começa com os gates verdes.
- **Onboarding (fase 0):** antes do brief, detectar o ecossistema (projeto existente) ou defini-lo na arquitetura (greenfield), gravar o perfil e copiar para o repositório do produto os pacotes usados, em `.chronos/ecossistemas/`. Assim cada produto fixa a versão do pacote que adotou.
- **Requisitos de execução:** um pacote pode exigir um worker com capacidades específicas (ex.: macOS + Xcode para iOS). O roteamento passa a considerar a CLI **e** o ambiente.

### Nomes propostos (confirmados no ADR 0006)

| Item | Nome proposto | Papel |
|---|---|---|
| Activity | `DetectarEcossistema` | Lê marcadores do repositório e sugere o perfil |
| Activity | `ExecutarVerificacoes` | Roda os gates do componente e devolve o resultado por gate |
| Workflow | `OnboardingProjetoWorkflow` | Fase 0: detecção, perfil, cópia dos pacotes, aprovação humana |
| Task queue | `<fila-da-cli>-<ambiente>` (ex.: `ia-claude-macos`) | Fila para pacotes com `requisitos_worker` especiais |

Esses nomes viraram contrato no ADR 0006. O ambiente de um pacote é declarado no frontmatter, em `ambiente_worker`.

## Consequências

- Para suportar uma stack nova basta criar um pacote, sem mudar workflow.
- O workflow fica genérico: recebe o perfil e repassa contexto e comandos, sem decidir com base em linguagem.
- Os workers que rodam gates precisam das toolchains instaladas (JDK, Go, Node, Python, .NET…). Imagens de worker por ambiente passam a ser parte da infraestrutura.
- Os pacotes são documentação viva: comandos e versões precisam de revisão periódica. A pessoa responsável pelo pacote fica registrada no frontmatter.
- Monorepos poliglotas são suportados por componente, e cada story deve indicar o componente que altera.
