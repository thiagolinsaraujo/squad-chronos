---
id: dotnet
nome: .NET (C# / ASP.NET Core)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [csharp]
marcadores: ["*.sln", "*.slnx", "*.csproj", global.json]
frameworks: [aspnet-core-minimal-api, aspnet-core-mvc, worker-service, blazor]
requisitos_worker: [dotnet-sdk>=8, docker]
arquiteturas: [clean, hexagonal, camadas, modular-monolito, mvc-framework]
arquitetura_padrao: clean
comandos:
  instalar: dotnet restore
  formatar: dotnet format --verify-no-changes
  lint: dotnet build --no-restore -warnaserror
  build: dotnet build --no-restore -c Release
  testar: dotnet test --no-restore --filter "Category!=Integration"
  testar_integracao: dotnet test --no-restore --filter "Category=Integration"
  arquitetura: dotnet test --no-restore --filter "Category=Architecture"
  seguranca: "dotnet list package --vulnerable --include-transitive | tee /dev/stderr | (! grep -q 'has the following vulnerable packages')"   # o comando sozinho sai com 0 mesmo com vulnerabilidades
grafo:
  extensoes: [.cs]
  importa: ['^\s*(?:global\s+)?using\s+(?:static\s+)?([\w.]+)\s*;']
---

# .NET

## Convenções

- .NET LTS (8 ou superior), versão do SDK fixada em `global.json`.
- `Nullable` habilitado e avisos tratados como erro no código novo.
- Analyzers (`Microsoft.CodeAnalysis.NetAnalyzers`) e `.editorconfig` como fonte de estilo.
- Injeção de dependência nativa; options pattern (`IOptions<T>`) para configuração.
- `async`/`await` de ponta a ponta, com `CancellationToken` propagado.
- Erros: exceções de domínio ou tipo `Result`, conforme o projeto; `ProblemDetails` na API.
- EF Core: migrações versionadas e `DbContext` só na infraestrutura.

## Estrutura por arquitetura

`clean` (padrão):

```
src/
├── <App>.Domain/          # entidades, value objects; sem referências de pacote de infraestrutura
├── <App>.Application/     # casos de uso, interfaces (ports), DTOs
├── <App>.Infrastructure/  # EF Core, clientes HTTP, mensageria
└── <App>.Api/             # endpoints, composição
tests/
├── <App>.UnitTests/
├── <App>.IntegrationTests/
└── <App>.ArchitectureTests/
```

As dependências entre projetos (`ProjectReference`) seguem a direção para dentro; `Domain` não referencia ninguém.

`modular-monolito`: um conjunto `Domain/Application/Infrastructure` por módulo, com contratos públicos em `<Modulo>.Contracts`.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | xUnit (ou NUnit/MSTest, se já for o padrão), FluentAssertions ou Shouldly, NSubstitute | Domínio e casos de uso |
| API | `WebApplicationFactory` | Endpoints em memória |
| Integração | Testcontainers for .NET, `[Trait("Category","Integration")]` | Banco, filas |
| Arquitetura | NetArchTest ou ArchUnitNET, `[Trait("Category","Architecture")]` | Direção das dependências |

## Checklist de revisão

- `.Result`/`.Wait()` em código assíncrono?
- `DbContext` com tempo de vida correto (scoped) e sem uso concorrente?
- Consultas com `Include` excessivo ou N+1?
- Validação de entrada (FluentValidation ou data annotations) na borda?
- Segredos em `appsettings.json` versionado?

## Armadilhas

- `async void` fora de event handlers.
- Capturar `Exception` e engolir o erro.
- Referenciar `Infrastructure` a partir de `Domain` para resolver erro de compilação.
- Atualizar o `TargetFramework` numa story de funcionalidade.
