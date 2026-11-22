---
id: mobile-ios
nome: iOS nativo (Swift, SwiftUI)
versao_pacote: 1
responsavel: "[a definir]"
linguagens: [swift]
marcadores: ["*.xcodeproj", "*.xcworkspace", Package.swift]
frameworks: [swiftui, uikit]
requisitos_worker: [macos, xcode>=16, swiftlint, osv-scanner, simulador-ios]
ambiente_worker: macos
arquiteturas: [mvvm, modular-monolito]
arquitetura_padrao: mvvm
comandos:
  instalar: xcodebuild -resolvePackageDependencies -scheme "$SCHEME"
  formatar: swift format lint --recursive --strict .
  lint: swiftlint --strict
  build: xcodebuild build -scheme "$SCHEME" -destination "$DESTINO" CODE_SIGNING_ALLOWED=NO
  testar: xcodebuild test -scheme "$SCHEME" -destination "$DESTINO" -skip-testing:"$ALVO_UI_TESTS" CODE_SIGNING_ALLOWED=NO
  testar_e2e: xcodebuild test -scheme "$SCHEME" -destination "$DESTINO" -only-testing:"$ALVO_UI_TESTS" CODE_SIGNING_ALLOWED=NO
  seguranca: osv-scanner scan source --recursive .
variantes:
  swift-package:
    instalar: swift package resolve
    build: swift build
    testar: swift test
---

# iOS nativo

> Exige worker **macOS com Xcode**. Stories deste ecossistema só podem ser roteadas para filas com esse ambiente (ADR 0004).
> As variáveis `SCHEME`, `DESTINO` (ex.: `platform=iOS Simulator,name=iPhone 16`) e `ALVO_UI_TESTS` vêm de `componentes[].comandos` ou do ambiente no perfil do projeto.

## Convenções

- Swift 6 com concorrência estrita quando o projeto já migrou; senão, siga o modo atual do projeto.
- SwiftUI para telas novas; UIKit apenas onde o projeto já usa ou onde o SwiftUI não cobre.
- Estado observável com `@Observable` (iOS 17+) ou `ObservableObject`, conforme o alvo mínimo.
- `async/await` e `actor` para concorrência; UI em `@MainActor`.
- Dependências via Swift Package Manager.
- Textos em String Catalogs; acessibilidade com rótulos, Dynamic Type e contraste.
- Nada de assinatura de código no gate: certificados ficam fora dos workers de IA.

## Estrutura por arquitetura

`mvvm` (padrão), com pacotes locais por feature:

```
App/                    # @main, navegação, composição
Packages/
├── Core/               # modelos, rede, persistência
├── DesignSystem/
└── Features/
    └── <Feature>/      # Views, ViewModels, testes da feature
```

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | Swift Testing ou XCTest | ViewModels, regras, rede com protocolos |
| Snapshot | swift-snapshot-testing, se o projeto usa | Regressão visual |
| UI | XCUITest (gate `testar_e2e`) | Fluxos críticos no simulador |

## Checklist de revisão

- Atualizações de UI fora do `@MainActor`?
- Ciclos de retenção em closures (`[weak self]`) em código não estruturado?
- Força de unwrap (`!`) e `try!` sem justificativa?
- Permissões novas em `Info.plist` com texto de uso?
- Dados sensíveis no Keychain, e não em `UserDefaults`?

## Armadilhas

- Alterar `project.pbxproj` à mão de forma inconsistente: prefira pacotes SPM ou ferramentas como XcodeGen/Tuist, se o projeto usar.
- Subir o deployment target numa story de funcionalidade.
- Depender de certificados ou de perfis de provisionamento no gate.
