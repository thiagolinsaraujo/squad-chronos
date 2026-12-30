---
id: ruby
nome: Ruby (Ruby on Rails)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [ruby]
marcadores: [Gemfile]
marcadores_conteudo:
  Gemfile: ["rails"]
frameworks: [rails, rails-api, sinatra]
requisitos_worker: [ruby>=3.2, bundler, docker]
arquiteturas: [mvc-framework, modular-monolito, camadas]
arquitetura_padrao: mvc-framework
comandos:
  instalar: bundle install --jobs 4
  formatar: bundle exec rubocop --format simple --only Layout
  lint: bundle exec rubocop
  build: bin/rails zeitwerk:check
  testar: bundle exec rspec --exclude-pattern "spec/system/**/*_spec.rb"
  testar_e2e: bundle exec rspec spec/system
  arquitetura: bundle exec packwerk check
  seguranca: bundle exec brakeman --no-pager --quiet && bundle exec bundle-audit check --update
variantes:
  minitest:
    testar: bin/rails test
    testar_e2e: bin/rails test:system
grafo:
  extensoes: [.rb]
  importa: ['^\s*require(?:_relative)?\s+["'']([^"'']+)["'']']
---

# Ruby on Rails

## Convenções

- Versão do Ruby em `.ruby-version`; versão do Rails no `Gemfile.lock`.
- Siga as convenções do Rails ("convention over configuration"); não invente estrutura paralela.
- Regras de negócio que cruzam modelos vão para objetos de serviço ou de domínio em `app/services` ou `app/domain`, e não para callbacks.
- Validação no model e strong parameters no controller.
- Jobs (Active Job, Sidekiq, Solid Queue) idempotentes e com argumentos simples (ids, não objetos).
- Migrações reversíveis; nunca editar migração já aplicada.
- Credenciais em `config/credentials` ou variáveis de ambiente.

## Estrutura por arquitetura

`mvc-framework` (padrão): estrutura padrão do Rails, mais:

```
app/
├── services/ (ou domain/)   # operações de negócio
├── queries/                 # consultas complexas
└── components/              # ViewComponent, se o projeto usa
```

`modular-monolito`: pacotes Packwerk (`packs/<nome>/`) com API pública declarada e `packwerk check` como gate de arquitetura.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | RSpec ou Minitest (o que o projeto usa), FactoryBot | Models, serviços |
| Request | request specs / integration tests | Endpoints, autorização |
| Sistema | Capybara + navegador headless | Fluxos dos critérios de aceite |

## Checklist de revisão

- N+1 (`includes`, `preload`)? Se o projeto usa Bullet, ele está limpo?
- Callbacks com efeitos externos (e-mail, HTTP)? Mova para jobs ou serviços.
- Strong parameters cobrindo os campos novos?
- Índices de banco para as colunas novas de busca e chaves estrangeiras?
- Saídas do Brakeman tratadas ou justificadas?

## Armadilhas

- `default_scope`.
- Lógica em `before_save` que depende de outros modelos.
- Usar `update_column`/`update_all` e pular validações sem querer.
- Rodar `bundle update` sem pedir.
