---
id: node-typescript
nome: Node.js com TypeScript (backend)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [typescript, javascript]
marcadores: [package.json, tsconfig.json]
marcadores_conteudo:
  package.json: ["@nestjs/core", "fastify", "express", "hono"]
frameworks: [nestjs, fastify, express, hono]
requisitos_worker: [node>=20, docker]
arquiteturas: [hexagonal, clean, camadas, modular-monolito]
arquitetura_padrao: hexagonal
comandos:
  instalar: npm ci
  formatar: npx prettier --check .
  lint: npm run lint
  tipos: npx tsc --noEmit
  build: npm run build
  testar: npm test
  testar_integracao: npm run test:integration
  arquitetura: npx depcruise src --config .dependency-cruiser.cjs
  seguranca: npm audit --audit-level=high
variantes:
  pnpm:
    instalar: pnpm install --frozen-lockfile
    lint: pnpm lint
    build: pnpm build
    testar: pnpm test
    testar_integracao: pnpm test:integration
    seguranca: pnpm audit --audit-level high
  yarn:
    instalar: yarn install --immutable
    lint: yarn lint
    build: yarn build
    testar: yarn test
    testar_integracao: yarn test:integration
    seguranca: yarn npm audit --severity high
grafo:
  extensoes: [.ts, .js, .mts, .mjs]
  importa: ['(?:from|import|require\()\s*["'']([^"'']+)["'']']
---

# Node.js com TypeScript

## Convenções

- Node LTS (20+), TypeScript em `strict`. `any` só com comentário justificando.
- O gerenciador de pacotes é o do lockfile existente (`package-lock.json`, `pnpm-lock.yaml`, `yarn.lock`); nunca misture.
- ESM ou CommonJS: siga o `type` do `package.json`.
- Validação de entrada na borda com schema (zod, class-validator no NestJS, JSON Schema no Fastify).
- Erros de domínio como classes próprias; um único handler converte para HTTP.
- Logs estruturados (pino); sem `console.log` no código de produção.
- Configuração validada na inicialização, falhando cedo se faltar variável.

## Estrutura por arquitetura

`hexagonal` (padrão):

```
src/
├── domain/            # entidades e regras, sem import de framework
├── application/       # casos de uso e ports (interfaces)
├── adapters/
│   ├── http/          # rotas/controllers e DTOs
│   ├── persistence/   # repositórios (Prisma, TypeORM, Drizzle, Kysely)
│   └── messaging/
└── main.ts            # composição
```

NestJS: um módulo Nest por contexto. Dentro dele, `domain/`, `application/` e `infrastructure/`, com providers ligando ports a adapters.

`camadas`: `routes → services → repositories`.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | Vitest ou Jest (o que o projeto usa) | Domínio e casos de uso |
| HTTP | supertest, `fastify.inject` | Rotas sem rede |
| Integração | Testcontainers for Node | Banco, filas |
| Contrato | Pact | APIs consumidas por outros componentes |
| Arquitetura | dependency-cruiser | Regras de import entre camadas |

## Checklist de revisão

- Promises sem `await` ou sem tratamento (`no-floating-promises`)?
- Entrada externa validada antes de chegar ao caso de uso?
- Queries montadas com concatenação de string?
- Dependências novas: necessárias, mantidas e com licença compatível?
- Tipos do ORM vazando para o domínio?

## Armadilhas

- Trocar o gerenciador de pacotes ou regenerar o lockfile inteiro.
- Adicionar dependência para algo que a biblioteca padrão já faz (`fetch`, `crypto.randomUUID`).
- Usar `ts-ignore` para passar no gate `tipos`.
- Rodar testes de integração no gate `testar` sem dependências disponíveis.
