---
id: rust
nome: Rust (Axum, Actix Web)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [rust]
marcadores: [Cargo.toml]
frameworks: [axum, actix-web, tonic]
requisitos_worker: [rust-stable, cargo-audit, docker]
arquiteturas: [hexagonal, clean, camadas, modular-monolito]
arquitetura_padrao: hexagonal
comandos:
  instalar: cargo fetch --locked
  formatar: cargo fmt --all -- --check
  lint: cargo clippy --all-targets --all-features --locked -- -D warnings
  build: cargo build --locked --all-targets
  testar: cargo test --locked
  testar_integracao: cargo test --locked -- --ignored
  seguranca: cargo audit
grafo:
  extensoes: [.rs]
  importa: ['^\s*(?:pub\s+)?use\s+([\w:]+)']
---

# Rust

## Convenções

- Toolchain fixada em `rust-toolchain.toml`; edição do Rust definida no `Cargo.toml`.
- Workspace Cargo para separar camadas em crates quando a arquitetura pedir.
- Erros: `thiserror` em bibliotecas e domínio; `anyhow` só em binários e testes.
- Async com Tokio; nada bloqueante dentro de tarefas assíncronas (use `spawn_blocking`).
- `unwrap`/`expect` só em testes ou com invariante documentada.
- Logs e tracing com a crate `tracing`.

## Estrutura por arquitetura

`hexagonal` (padrão), como workspace:

```
crates/
├── domain/        # tipos e regras; sem tokio, sem sqlx
├── application/   # casos de uso; ports como traits
├── adapters/      # http (axum), persistência (sqlx), clientes
└── app/           # binário: composição e configuração
```

Em serviço pequeno, os mesmos limites podem ser módulos de uma crate só.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | `#[test]`, `#[tokio::test]` | Domínio e casos de uso |
| HTTP | `tower::ServiceExt::oneshot` (Axum), `actix_web::test` | Handlers sem rede |
| Integração | `tests/` + testcontainers-rs, marcados `#[ignore]` | Banco e serviços externos |
| Propriedades | proptest | Parsers e invariantes |

## Checklist de revisão

- `clone()` desnecessário para contornar o borrow checker?
- `unsafe` presente? Precisa de justificativa e revisão humana.
- `Mutex` segurado através de `.await`?
- Erros de domínio expostos na API sem tradução?
- Novas crates: mantidas, com licença compatível e sem `features` excessivas?

## Armadilhas

- Espalhar `Arc<Mutex<_>>` pelo domínio.
- Adicionar `#[allow(clippy::...)]` para passar no gate.
- Usar `block_on` dentro de contexto async.
