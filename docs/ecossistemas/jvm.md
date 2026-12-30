---
id: jvm
nome: JVM (Java e Kotlin no servidor)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [java, kotlin]
marcadores: [pom.xml, build.gradle, build.gradle.kts]
frameworks: [spring-boot, quarkus, micronaut]
requisitos_worker: [jdk>=21, docker]
arquiteturas: [hexagonal, clean, camadas, modular-monolito]
arquitetura_padrao: hexagonal
comandos:
  instalar: ./mvnw -B -q dependency:go-offline
  formatar: ./mvnw -B spotless:check
  lint: ./mvnw -B checkstyle:check
  build: ./mvnw -B -DskipTests package
  testar: ./mvnw -B test
  testar_integracao: ./mvnw -B verify
  arquitetura: ./mvnw -B test -Dtest='*ArchTest'
  seguranca: ./mvnw -B org.owasp:dependency-check-maven:check -DfailBuildOnCVSS=7
variantes:
  gradle:
    instalar: ./gradlew --no-daemon dependencies
    formatar: ./gradlew --no-daemon spotlessCheck
    lint: ./gradlew --no-daemon check -x test
    build: ./gradlew --no-daemon assemble
    testar: ./gradlew --no-daemon test
    testar_integracao: ./gradlew --no-daemon integrationTest
    arquitetura: ./gradlew --no-daemon test --tests '*ArchTest'
    seguranca: ./gradlew --no-daemon dependencyCheckAnalyze
grafo:
  extensoes: [.java, .kt]
  importa: ['^\s*import\s+(?:static\s+)?([\w.]+)']
---

# JVM (Java e Kotlin)

## Convenções

- Java 21 LTS ou superior; Kotlin 2.x quando o projeto já usa Kotlin. Não misture as duas linguagens no mesmo módulo sem ADR.
- Sempre use o wrapper (`./mvnw`, `./gradlew`) e nunca o binário global.
- Spring Boot: injeção por construtor, `@ConfigurationProperties` com tipos em vez de `@Value` espalhado, perfis por ambiente.
- Quarkus/Micronaut: prefira injeção em tempo de build e evite reflexão quando houver build nativo.
- Records (Java) e data classes (Kotlin) para DTOs e value objects. Entidades JPA não saem da camada de persistência.
- Erros: exceções de domínio próprias; tradução para HTTP em um único `@ControllerAdvice` (ou equivalente), com `ProblemDetail` (RFC 9457).
- Logs estruturados via SLF4J; nunca registrar dados pessoais ou segredos.

## Estrutura por arquitetura

`hexagonal` (padrão):

```
src/main/java/<pacote>/
├── domain/            # entidades, value objects, regras; sem Spring, sem JPA
├── application/       # casos de uso; define ports (interfaces) de entrada e saída
│   └── port/{in,out}/
├── adapters/
│   ├── in/web/        # controllers, DTOs de request/response
│   ├── in/messaging/  # consumidores
│   └── out/persistence/  # repositórios JPA, mapeadores
└── config/            # wiring do framework
```

`camadas`: `controller/ → service/ → repository/`, com DTOs separados de entidades.

`modular-monolito`: um pacote raiz por módulo (`<pacote>/pedidos`, `<pacote>/pagamentos`), cada um com a própria estrutura interna. No Spring, verifique com Spring Modulith.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | JUnit 5, AssertJ, Mockito (Java) / MockK (Kotlin) | Domínio e casos de uso, sem framework |
| Fatia | `@WebMvcTest`, `@DataJpaTest` (Spring), `@QuarkusTest` | Um adapter isolado |
| Integração | Testcontainers (Postgres, Kafka etc.) | Adapters com dependências reais |
| Contrato | Spring Cloud Contract ou Pact | APIs entre componentes |
| Arquitetura | ArchUnit (classes `*ArchTest`) | Regras de dependência da arquitetura |

Testes de integração ficam no `verify` (Failsafe, `*IT`) ou em `integrationTest` no Gradle.

## Checklist de revisão

- O domínio importa algo de `org.springframework`, `jakarta.persistence` ou de adapters?
- Transações (`@Transactional`) no caso de uso, não no controller nem no repositório?
- Consultas N+1 em relacionamentos JPA (`fetch` explícito, `@EntityGraph`)?
- Validação de entrada (`jakarta.validation`) no adapter de entrada?
- Migrações de banco (Flyway/Liquibase) versionadas, sem `ddl-auto=update`?
- Segredos fora do `application.yml` versionado?

## Armadilhas

- Gerar `@Autowired` em campo: use construtor.
- Usar `Optional` como parâmetro ou campo.
- Expor entidade JPA no JSON da API.
- Subir versão de Spring Boot ou do JDK dentro de uma story de funcionalidade.
- `Thread.sleep` ou `@SpringBootTest` completo em teste unitário.
