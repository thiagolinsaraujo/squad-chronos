---
id: mobile-multiplataforma
nome: Mobile multiplataforma (Flutter, React Native)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [dart, typescript]
marcadores: [pubspec.yaml, app.json, metro.config.js]
marcadores_conteudo:
  package.json: ["react-native", "expo"]
frameworks: [flutter, react-native, expo]
requisitos_worker: [flutter-sdk ou node>=20, android-sdk (build Android), macos+xcode (build iOS)]
arquiteturas: [mvvm, feature-based]
arquitetura_padrao: mvvm
comandos:
  instalar: flutter pub get
  formatar: dart format --output=none --set-exit-if-changed .
  lint: flutter analyze
  build: flutter build apk --debug
  testar: flutter test
  testar_e2e: flutter test integration_test
  seguranca: dart pub outdated --no-dev-dependencies
variantes:
  react-native:
    instalar: npm ci
    formatar: npx prettier --check .
    lint: npm run lint
    tipos: npx tsc --noEmit
    build: npx expo export --platform android
    testar: npm test
    testar_e2e: maestro test .maestro
    seguranca: npm audit --audit-level=high --omit=dev
grafo:
  extensoes: [.dart, .ts, .tsx, .js, .jsx]
  importa: ['(?:from|import|require\()\s*["'']([^"'']+)["'']']
---

# Mobile multiplataforma

O frontmatter usa Flutter como padrão. Com React Native ou Expo, o perfil declara `framework: react-native` e os comandos vêm da variante `react-native`. O build iOS exige worker macOS, do mesmo jeito que no pacote `mobile-ios`.

> O gate `seguranca` do Flutter (`dart pub outdated`) é só informativo. Se o projeto tiver uma ferramenta de SCA (ex.: OSV-Scanner com `pubspec.lock`), sobrescreva-o no perfil.

## Convenções

**Flutter**
- Versão do SDK fixada (`.fvmrc`/FVM, ou `environment` no `pubspec.yaml`).
- Gerência de estado: a do projeto (Riverpod, Bloc, Provider). Em projeto novo, siga a arquitetura recomendada pelo Flutter: Views + ViewModels, repositórios e serviços.
- Lints com `flutter_lints` ou `very_good_analysis`; `const` sempre que possível.

**React Native**
- Expo para projetos novos, a menos que haja necessidade nativa clara.
- TypeScript em `strict`; navegação com React Navigation ou Expo Router.
- Dados remotos com TanStack Query; estado global mínimo.

**Ambos**
- Código específico de plataforma isolado (canais de plataforma / módulos nativos) atrás de uma interface.
- Acessibilidade: rótulos semânticos e tamanhos de fonte dinâmicos.

## Estrutura por arquitetura

`mvvm` (Flutter):

```
lib/
├── ui/<feature>/{views,view_models}/
├── data/{repositories,services}/
├── domain/models/
└── main.dart
test/  integration_test/
```

`feature-based` (React Native): igual ao pacote `web-frontend`, com `src/features/<feature>/` e `src/shared/`.

## Testes

| Nível | Flutter | React Native |
|---|---|---|
| Unitário | `flutter test` | Jest |
| Componente/Widget | widget tests | React Native Testing Library |
| E2E | `integration_test`, Patrol | Maestro ou Detox |

## Checklist de revisão

- Lógica de negócio dentro de widgets ou componentes de tela?
- `setState`/re-render causando trabalho pesado no build?
- Diferenças iOS/Android tratadas (safe areas, permissões, back button)?
- Pacotes nativos novos compatíveis com as duas plataformas?

## Armadilhas

- Introduzir uma segunda solução de estado.
- Rodar `flutter upgrade` ou subir a versão do Expo SDK numa story de funcionalidade.
- Esquecer `pod install` / prebuild ao adicionar módulo nativo.
