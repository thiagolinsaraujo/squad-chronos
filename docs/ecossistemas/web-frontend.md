---
id: web-frontend
nome: Frontend web (React, Next.js, Angular, Vue, Nuxt)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [typescript, javascript]
marcadores: [package.json]
marcadores_conteudo:
  package.json: ["react", "next", "@angular/core", "vue", "nuxt", "svelte"]
frameworks: [react-vite, nextjs, angular, vue, nuxt, sveltekit]
requisitos_worker: [node>=20, playwright-browsers]
arquiteturas: [feature-based, modular-monolito, bff]
arquitetura_padrao: feature-based
comandos:
  instalar: npm ci
  formatar: npx prettier --check .
  lint: npm run lint
  tipos: npx tsc --noEmit
  build: npm run build
  testar: npm test
  testar_e2e: npx playwright test
  arquitetura: npx depcruise src --config .dependency-cruiser.cjs
  seguranca: npm audit --audit-level=high --omit=dev
variantes:
  pnpm:
    instalar: pnpm install --frozen-lockfile
    lint: pnpm lint
    build: pnpm build
    testar: pnpm test
    testar_e2e: pnpm exec playwright test
    seguranca: pnpm audit --audit-level high --prod
  angular:
    lint: npx ng lint
    tipos: npx tsc --noEmit -p tsconfig.app.json
    build: npx ng build
    testar: npx ng test --watch=false
  vue:
    tipos: npx vue-tsc --noEmit
grafo:
  extensoes: [.ts, .tsx, .js, .jsx, .vue, .svelte]
  importa: ['(?:from|import|require\()\s*["'']([^"'']+)["'']']
---

# Frontend web

## Convenções

- TypeScript em `strict`. O gerenciador de pacotes é o do lockfile.
- Siga o modelo do framework: Server Components e App Router no Next.js; standalone components e signals no Angular recente; Composition API no Vue 3.
- Estado: estado local primeiro; servidor via biblioteca de cache (TanStack Query, SWR, Angular resources); store global (Zustand, Pinia, NgRx) só para estado realmente global.
- Acessibilidade é requisito: HTML semântico, rótulos em controles, foco visível, contraste AA.
- Textos visíveis em arquivos de i18n quando o projeto tiver mais de um idioma.
- Design system: use os componentes e tokens do projeto (DESIGN.md do BMAD UX); não crie estilos soltos.
- Segredos nunca no bundle: só variáveis públicas explícitas (`NEXT_PUBLIC_`, `VITE_`).

## Estrutura por arquitetura

`feature-based` (padrão):

```
src/
├── app/ (ou pages/, routes/)   # rotas do framework, finas
├── features/
│   └── <feature>/
│       ├── components/
│       ├── hooks/ (ou composables/, services/)
│       ├── api/                # chamadas ao backend desta feature
│       └── index.ts            # API pública da feature
├── shared/
│   ├── ui/                     # componentes do design system
│   └── lib/
└── tests/e2e/
```

Features não importam internals umas das outras; só `index.ts`.

`bff`: rotas de servidor do framework (Next.js Route Handlers, Nuxt server) agregam APIs para a UI, sem regra de negócio.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | Vitest ou Jest; Karma/Jest no Angular conforme o projeto | Funções, hooks, stores |
| Componente | Testing Library (React, Vue, Angular) | Comportamento visível, não implementação |
| Mock de API | MSW | Respostas do backend |
| E2E | Playwright | Fluxos críticos dos critérios de aceite |
| Acessibilidade | `@axe-core/playwright` | Violações em páginas principais |

## Checklist de revisão

- Estados de carregando, vazio e erro tratados?
- Componente busca dados e também renderiza layout complexo? (separe)
- Chaves estáveis em listas; efeitos com dependências corretas?
- Imagens otimizadas e com `alt`; nada bloqueando a primeira renderização?
- Chamada ao backend respeitando o contrato em `contratos` do perfil?

## Armadilhas

- Selecionar elementos por classe CSS no teste em vez de por papel e rótulo.
- `useEffect` para derivar estado.
- Marcar tudo como `"use client"` no Next.js.
- Introduzir uma segunda biblioteca de UI ou de estado.
