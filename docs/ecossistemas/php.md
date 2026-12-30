---
id: php
nome: PHP (Laravel, Symfony)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [php]
marcadores: [composer.json]
marcadores_conteudo:
  composer.json: ["laravel/framework", "symfony/framework-bundle"]
frameworks: [laravel, symfony]
requisitos_worker: [php>=8.2, composer, docker]
arquiteturas: [mvc-framework, hexagonal, camadas, modular-monolito]
arquitetura_padrao: mvc-framework
comandos:
  instalar: composer install --no-interaction --prefer-dist
  formatar: vendor/bin/php-cs-fixer fix --dry-run --diff
  lint: vendor/bin/phpstan analyse --no-progress
  build: composer validate --strict
  testar: vendor/bin/phpunit --testsuite Unit
  testar_integracao: vendor/bin/phpunit --testsuite Integration
  arquitetura: vendor/bin/deptrac analyse
  seguranca: composer audit
variantes:
  laravel:
    formatar: vendor/bin/pint --test
    testar: php artisan test --testsuite=Unit
    testar_integracao: php artisan test --testsuite=Feature
grafo:
  extensoes: [.php]
  importa: ['^use\s+([\w\\]+)']
---

# PHP

## Convenções

- PHP 8.2+, `declare(strict_types=1);` em arquivos novos, tipos em parâmetros, retornos e propriedades.
- PSR-4 para autoload e PSR-12/PER para estilo (o formatador do projeto manda).
- Laravel: Form Requests para validação, regras em Actions/Services, Eloquent fora do domínio quando o componente for `hexagonal`.
- Symfony: serviços com autowiring, Messenger para assíncrono, Doctrine na infraestrutura.
- Migrações versionadas; nunca alterar uma migração já aplicada.
- Configuração via `.env` não versionado; `.env.example` atualizado.

## Estrutura por arquitetura

`mvc-framework` (padrão): estrutura do framework, com regras de negócio em `app/Actions` ou `app/Domain` (Laravel) e `src/Domain` (Symfony), e não em controllers ou models.

`hexagonal`:

```
src/
├── Domain/
├── Application/       # casos de uso e interfaces
└── Infrastructure/
    ├── Http/
    └── Persistence/   # Eloquent ou Doctrine
```

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | PHPUnit ou Pest (o que o projeto usa) | Domínio e serviços |
| Feature/HTTP | testes de feature do Laravel, `WebTestCase` do Symfony | Rotas, validação, autorização |
| Integração | banco de teste ou Testcontainers | Repositórios, filas |
| Arquitetura | Deptrac, Pest Arch | Camadas |

## Checklist de revisão

- Mass assignment protegido (`$fillable`/`$guarded`, DTOs)?
- Autorização em policies/voters, não só no frontend?
- N+1 no Eloquent ou no Doctrine (`with`, `fetch join`)?
- SQL cru com parâmetros ligados?
- Jobs de fila idempotentes?

## Armadilhas

- Lógica de negócio em model Eloquent "gordo".
- Facades espalhadas no domínio, dificultando testes.
- Rodar `composer update` em vez de `composer install`.
