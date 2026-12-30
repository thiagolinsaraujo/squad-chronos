# Perfil do projeto (`.chronos/projeto.yaml`)

Arquivo versionado **no repositório do produto**. É a entrada que a fábrica usa para saber o que cada parte do produto é e como verificá-la. É criado na fase 0 (onboarding) e fechado na arquitetura.

## Exemplo

```yaml
versao: 1
projeto: exemplo-loja
descricao: Loja online com API, web e app

componentes:
  - id: api
    caminho: services/api
    ecossistema: jvm            # id de um pacote em docs/ecossistemas/
    framework: spring-boot
    arquitetura: hexagonal      # id em docs/arquitetura/padroes.md
    build: gradle               # quando o pacote tem mais de uma ferramenta
    comandos:                   # opcional: sobrescreve o pacote, gate a gate
      testar_integracao: ./gradlew integrationTest

  - id: web
    caminho: apps/web
    ecossistema: web-frontend
    framework: nextjs
    arquitetura: feature-based
    gerenciador_pacotes: pnpm

  - id: app
    caminho: apps/mobile
    ecossistema: mobile-multiplataforma
    framework: flutter
    arquitetura: mvvm

  - id: infra
    caminho: infra/terraform
    ecossistema: iac
    framework: terraform
    arquitetura: iac-modular

contratos:                      # interfaces entre componentes
  - tipo: openapi
    arquivo: services/api/openapi.yaml
    produtor: api
    consumidores: [web, app]

politicas:
  gates_obrigatorios: [instalar, formatar, lint, build, testar, seguranca]
  gates_opcionais: [testar_integracao, testar_e2e, arquitetura]
  limite_iteracoes: 2
  branch_base: main
```

## Campos

| Campo | Obrigatório | Descrição |
|---|---|---|
| `versao` | Sim | Versão do formato do perfil (hoje `1`) |
| `projeto` | Sim | Identificador do produto; vira prefixo de workflow IDs |
| `componentes[].id` | Sim | Nome curto e estável; as stories o referenciam |
| `componentes[].caminho` | Sim | Pasta relativa à raiz; `.` para repositório de um componente só |
| `componentes[].ecossistema` | Sim | `id` de um pacote existente |
| `componentes[].framework` | Não | Um dos `frameworks` do pacote; guia convenções |
| `componentes[].arquitetura` | Sim | Um dos ids do catálogo; precisa estar em `arquiteturas` do pacote |
| `componentes[].build` / `gerenciador_pacotes` | Não | Desempata quando o pacote suporta mais de uma ferramenta |
| `componentes[].comandos` | Não | Sobrescreve comandos do pacote, chave = nome do gate |
| `contratos` | Não | Contratos entre componentes (OpenAPI, AsyncAPI, gRPC/proto, GraphQL) |
| `politicas` | Não | Gates exigidos, limite de iterações, branch base |
| `ataque` | Não | Liga o gate `ataque`; sem ele, a story não é atacada |
| `ataque.superficies` | Com `ataque` | Pastas ou arquivos expostos (rotas, telas, webhooks). Mudar um deles aciona o gate |
| `ataque.subir` / `ataque.derrubar` | Com `ataque` | Comandos, na raiz, que sobem e derrubam o ambiente efêmero. `subir` precisa terminar, deixando o ambiente no ar |
| `ataque.alvos` | Com `ataque` | URLs do ambiente. Só `localhost`, `127.0.0.1` ou `::1` |

```yaml
ataque:
  superficies: [services/api/src/main/java/loja/web]
  subir: docker compose -f compose.ataque.yml up -d --wait
  derrubar: docker compose -f compose.ataque.yml down -v
  alvos: ["http://localhost:18080"]
```

Use só dados sintéticos e credenciais descartáveis nesse ambiente.

## Resolução de comandos

Para cada gate de um componente, a fábrica usa a primeira fonte que definir o comando:

1. `componentes[].comandos.<gate>` do perfil;
2. a variante do pacote para o `build`/`gerenciador_pacotes` escolhido;
3. o comando padrão do pacote.

Se um gate obrigatório ficar sem comando, o onboarding falha e pede decisão humana, em vez de pular o gate.

## Validação

O onboarding valida o perfil antes de gravar:

- todo `ecossistema` existe em `.chronos/ecossistemas/`;
- `arquitetura` está entre as suportadas pelo pacote;
- `caminho` existe (projeto existente) ou está planejado na arquitetura (greenfield);
- não há dois componentes com o mesmo `caminho` ou `id`.

A verificação de cada story repete a validação no worktree. Com erro, aparece o gate vermelho `perfil/configuracao` e **nenhum gate roda**, nem dos componentes não afetados. O caminho de cada componente verificado também precisa ser uma pasta dentro do repositório. Para sair: corrija as causas listadas no `projeto.yaml` ou na estrutura de pastas.
