---
id: mobile-android
nome: Android nativo (Kotlin, Jetpack Compose)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [kotlin]
marcadores: [settings.gradle.kts, settings.gradle]
marcadores_conteudo:
  build.gradle.kts: ["com.android.application", "com.android.library"]
frameworks: [jetpack-compose, android-views]
requisitos_worker: [jdk>=17, android-sdk, emulador-android (só para testar_e2e)]
arquiteturas: [mvvm, modular-monolito]
arquitetura_padrao: mvvm
comandos:
  instalar: ./gradlew --no-daemon dependencies
  formatar: ./gradlew --no-daemon ktlintCheck
  lint: ./gradlew --no-daemon lintDebug detekt
  build: ./gradlew --no-daemon assembleDebug
  testar: ./gradlew --no-daemon testDebugUnitTest
  testar_e2e: ./gradlew --no-daemon connectedDebugAndroidTest
  seguranca: ./gradlew --no-daemon dependencyCheckAnalyze
grafo:
  extensoes: [.kt, .java]
  importa: ['^\s*import\s+(?:static\s+)?([\w.]+)']
---

# Android nativo

## Convenções

- Kotlin; Jetpack Compose para telas novas, a menos que o projeto seja só Views.
- Arquitetura recomendada pelo Android: UI → ViewModel → (casos de uso) → repositórios → fontes de dados.
- Estado de UI imutável exposto como `StateFlow`; eventos sobem da UI para o ViewModel.
- Coroutines com escopos do ciclo de vida (`viewModelScope`, `lifecycleScope`); nada de `GlobalScope`.
- Injeção com Hilt (ou o DI do projeto).
- Version catalog (`gradle/libs.versions.toml`) para dependências.
- Strings em `strings.xml`; acessibilidade com `contentDescription` e áreas de toque adequadas.

## Estrutura por arquitetura

`mvvm` (padrão), modularizado por feature:

```
app/                     # Application, navegação, DI raiz
core/
├── data/                # repositórios, Room, Retrofit/Ktor
├── domain/              # casos de uso (opcional)
├── designsystem/        # tema, componentes Compose
└── testing/
feature/
└── <feature>/           # telas, ViewModels, rotas da feature
```

`feature` não depende de outra `feature`; o que é compartilhado vai para `core`.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário (JVM) | JUnit, kotlinx-coroutines-test, Turbine, MockK | ViewModels, casos de uso, repositórios |
| UI | Compose UI Test, Robolectric | Telas sem dispositivo |
| Instrumentado | Espresso / Compose em emulador | Fluxos críticos (gate `testar_e2e`, exige emulador) |
| Screenshot | Paparazzi ou Roborazzi, se o projeto usa | Regressão visual |

## Checklist de revisão

- Trabalho pesado fora da thread principal (`Dispatchers.IO`/`Default`)?
- ViewModel segurando referência a `Context`/`Activity`?
- Estado sobrevive a rotação e morte de processo (`SavedStateHandle`)?
- Permissões novas no manifest com justificativa?
- Regras do R8/ProGuard para bibliotecas com reflexão?

## Armadilhas

- `collect` em Flow fora de `repeatOnLifecycle`/`collectAsStateWithLifecycle`.
- Lógica de negócio em Composable.
- Subir `compileSdk`/`targetSdk` numa story de funcionalidade.
