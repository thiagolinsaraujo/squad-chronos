# Pacotes de ecossistema

Cada arquivo `<id>.md` descreve um ecossistema que a squad sabe construir. O **frontmatter YAML** é lido pela fábrica (detecção, gates, roteamento) e o **corpo** é lido pelos agentes (convenções, estrutura, revisão). Ver ADR 0004.

## Catálogo

| id | Cobre | Arquitetura padrão |
|---|---|---|
| [`jvm`](jvm.md) | Java e Kotlin no servidor: Spring Boot, Quarkus, Micronaut | `hexagonal` |
| [`go`](go.md) | Go: net/http, chi, gin, echo | `hexagonal` |
| [`node-typescript`](node-typescript.md) | Node.js com TypeScript: NestJS, Fastify, Express | `hexagonal` |
| [`web-frontend`](web-frontend.md) | React, Next.js, Angular, Vue, Nuxt | `feature-based` |
| [`python`](python.md) | FastAPI, Django, Flask | `hexagonal` (`mvc-framework` com Django) |
| [`dotnet`](dotnet.md) | C# / ASP.NET Core | `clean` |
| [`rust`](rust.md) | Axum, Actix Web | `hexagonal` |
| [`php`](php.md) | Laravel, Symfony | `mvc-framework` |
| [`ruby`](ruby.md) | Ruby on Rails | `mvc-framework` |
| [`mobile-android`](mobile-android.md) | Kotlin, Jetpack Compose | `mvvm` |
| [`mobile-ios`](mobile-ios.md) | Swift, SwiftUI | `mvvm` |
| [`mobile-multiplataforma`](mobile-multiplataforma.md) | Flutter, React Native | `mvvm` / `feature-based` |
| [`iac`](iac.md) | Terraform, OpenTofu | `iac-modular` |

## Detecção (projeto existente)

A activity de detecção procura os `marcadores` de cada pacote a partir da raiz e de cada subpasta de primeiro e segundo nível. Cada pasta com marcador vira um componente candidato. Quando mais de um pacote casa na mesma pasta, vale o mais específico (ex.: `package.json` com `next` → `web-frontend`, e não `node-typescript`). O resultado é uma **sugestão**: um humano confirma o perfil no onboarding.

## Formato do frontmatter

```yaml
id: go                         # igual ao nome do arquivo
nome: Go
versao_pacote: 1               # incremente ao mudar comandos ou regras
responsavel: "[a definir]"     # quem mantém o pacote
linguagens: [go]
marcadores: [go.mod]           # arquivos que identificam o ecossistema
marcadores_conteudo: {}        # opcional: arquivo → trechos que desempatam
frameworks: [net/http, chi, gin, echo]
requisitos_worker: [go>=1.22, golangci-lint, govulncheck]
ambiente_worker: ""            # opcional: ambiente especial do worker (ex.: macos → fila ia-<cli>-macos)
arquiteturas: [hexagonal, clean, camadas, modular-monolito]
arquitetura_padrao: hexagonal
comandos:                      # chaves = nomes de gate (docs/squad/README.md)
  instalar: go mod download
  build: go build ./...
  testar: go test -race ./...
variantes: {}                  # opcional: ferramenta → comandos que substituem os padrões
grafo:                         # opcional: contexto de dependências para a IA (ADR 0011)
  extensoes: [.go]
  importa: ['"([^"]+)"']       # expressões Go aplicadas linha a linha; o grupo 1 é o módulo importado
```

Sem o bloco `grafo`, a IA trabalha sem esse contexto. Produto já instalado só o recebe quando o pacote em `.chronos/ecossistemas/` for atualizado. O comando `ataque` é opcional e segue o contrato de [`docs/squad/seguranca.md`](../squad/seguranca.md#6-gates).

Os comandos rodam na pasta do componente (`caminho` no perfil). Use só comandos não interativos e que terminem com código de saída diferente de zero quando o gate falha.

## Corpo do pacote

Seções esperadas, nesta ordem:

1. **Convenções**: versões, estilo, nomes, tratamento de erro, logs.
2. **Estrutura por arquitetura**: árvore de pastas de cada arquitetura suportada.
3. **Testes**: pirâmide, ferramentas e o que cada nível cobre.
4. **Checklist de revisão**: itens que o revisor verifica neste ecossistema.
5. **Armadilhas**: erros comuns de IA neste ecossistema.

## Adicionar um ecossistema

1. Copie o pacote mais parecido e ajuste frontmatter e corpo.
2. Adicione a linha no catálogo acima.
3. Valide com um repositório de exemplo: detecção, todos os gates obrigatórios rodando e um ciclo de story completo.
4. Se o pacote exigir um ambiente novo de worker (`requisitos_worker`), registre a imagem/infra necessária antes de rotear stories para ele.
