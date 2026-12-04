# Catálogo de arquiteturas

Os ids desta página são usados em `.chronos/projeto.yaml` (`componentes[].arquitetura`) e em `arquiteturas` de cada pacote de ecossistema. São três dimensões independentes, e um componente combina uma de organização de código com zero ou mais padrões de sistema e de integração.

## Como escolher

1. **Projeto existente:** detecte e respeite a arquitetura atual. Migrar de estilo é uma decisão com ADR no produto e um plano incremental (Strangler Fig), nunca efeito colateral de uma story.
2. **Framework opinativo** (Rails, Laravel, Django, Angular, Next.js App Router, SwiftUI, Jetpack Compose): siga a convenção do framework. Isole o domínio dentro dela quando a regra de negócio for relevante, sem brigar com a estrutura do framework.
3. **Greenfield de backend com regra de negócio:** `hexagonal` como padrão.
4. **CRUD simples ou script/ferramenta:** `camadas`. Hexagonal aqui é custo sem retorno.
5. **Na dúvida entre monólito e microsserviços:** `modular-monolito`. Extrair serviços depois de as fronteiras se provarem.

## Organização de código (uma por componente)

| id | Quando usar | Regra de dependência verificável |
|---|---|---|
| `hexagonal` | Domínio com regras, várias integrações, vida longa | `domain` não importa nada de `adapters` nem de framework; adapters dependem de ports |
| `clean` | Variante com casos de uso explícitos (`usecases`/`application`) | Dependências apontam para dentro: entities ← usecases ← interface adapters ← frameworks |
| `camadas` | CRUD, APIs finas, ferramentas internas | `controller → service → repository`, sem atalhos e sem ciclos |
| `modular-monolito` | Vários subdomínios, um deploy | Módulos se falam só pela API pública do módulo; sem acesso ao banco de outro módulo |
| `mvc-framework` | Rails, Laravel, Django, ASP.NET MVC | Convenções do framework; regras de negócio em objetos de domínio/serviço, não em controllers |
| `feature-based` | Frontends web e apps (React, Vue, Angular, Next.js) | Uma feature não importa internals de outra; compartilhado só via `shared`/`ui` |
| `mvvm` | Mobile (SwiftUI, Compose, Flutter) e desktop | View não acessa dados diretamente; ViewModel não conhece a View |
| `iac-modular` | Terraform/OpenTofu | Módulos reutilizáveis sem estado; ambientes compõem módulos; nada de recurso solto na raiz |

## Estilo de sistema (opcional, nível de produto)

| id | Quando usar | Cuidado |
|---|---|---|
| `microsservicos` | Times e ritmos de deploy independentes, fronteiras estáveis | Custo operacional; exige observabilidade e contratos |
| `orientada-a-eventos` | Desacoplamento temporal, vários consumidores | Idempotência, ordenação e reprocessamento |
| `serverless` | Carga intermitente, funções pequenas | Cold start, limites de execução, testes locais |
| `bff` | Frontends diferentes com necessidades diferentes | Não duplicar regra de negócio no BFF |

## Padrões de integração e dados (combináveis)

| id | Resolve | Nota |
|---|---|---|
| `cqrs` | Leitura e escrita com modelos e cargas muito diferentes | Comece sem; adote por agregado |
| `event-sourcing` | Auditoria completa e reconstrução de estado | Só com necessidade clara; alto custo de evolução |
| `saga` | Transação distribuída com compensação | Em produtos orquestrados pelo Temporal, prefira um workflow Temporal como saga |
| `outbox` | Gravar no banco e publicar evento de forma consistente | Obrigatório com `orientada-a-eventos` e banco relacional |
| `strangler-fig` | Migração incremental de legado | Roteamento por funcionalidade, com métricas de corte |
| `api-first` | Contratos entre times/componentes | Contrato versionado em `contratos` no perfil |

## Como a squad usa este catálogo

- **Arquiteto:** registra no perfil a organização de cada componente e, no documento de arquitetura do produto, os padrões adotados. ADR no produto só para migrar de estilo, mudar a stack ou mudar contrato público.
- **Dev:** segue a estrutura de pastas da arquitetura escolhida conforme a seção correspondente do pacote de ecossistema.
- **Revisor:** verifica a regra de dependência da tabela acima. Quando o pacote define o gate `arquitetura` (ArchUnit, dependency-cruiser, import-linter, Deptrac…), a regra também é checada automaticamente.
- **Arquiteto de testes:** testes de arquitetura entram no plano sempre que o componente for `hexagonal`, `clean` ou `modular-monolito`.
