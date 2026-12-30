---
id: python
nome: Python (FastAPI, Django, Flask)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [python]
marcadores: [pyproject.toml, requirements.txt, setup.py]
marcadores_conteudo:
  pyproject.toml: ["fastapi", "django", "flask"]
frameworks: [fastapi, django, flask]
requisitos_worker: [python>=3.11, uv, docker]
arquiteturas: [hexagonal, clean, camadas, modular-monolito, mvc-framework]
arquitetura_padrao: hexagonal
comandos:
  instalar: uv sync --frozen
  formatar: uv run ruff format --check .
  lint: uv run ruff check .
  tipos: uv run mypy .
  build: uv build
  testar: uv run pytest -m "not integration"
  testar_integracao: uv run pytest -m integration
  arquitetura: uv run lint-imports
  seguranca: uv run pip-audit
variantes:
  poetry:
    instalar: poetry install --no-interaction --sync
    formatar: poetry run ruff format --check .
    lint: poetry run ruff check .
    tipos: poetry run mypy .
    build: poetry build
    testar: poetry run pytest -m "not integration"
    testar_integracao: poetry run pytest -m integration
    arquitetura: poetry run lint-imports
    seguranca: poetry run pip-audit
  django:
    build: uv run python manage.py check
    testar: uv run pytest
grafo:
  extensoes: [.py]
  importa: ['^\s*(?:from|import)\s+([\w.]+)']
---

# Python

## Convenções

- Python 3.11+; versão fixada em `pyproject.toml` (`requires-python`) e `.python-version`.
- Ferramenta de projeto: a do repositório (uv, Poetry). Em projeto novo, uv. Dependências sempre com lockfile.
- Tipagem em todo código novo (`mypy` ou `pyright` em modo estrito no domínio).
- FastAPI: Pydantic v2 para entrada e saída; `Depends` para injetar casos de uso; endpoints `async` só quando a pilha inteira for assíncrona.
- Django: apps por subdomínio; regra de negócio em `services.py`/`domain/` e não em views ou signals; migrações versionadas.
- Erros de domínio como exceções próprias, convertidas em HTTP num handler único.
- Logs estruturados (`structlog` ou `logging` com formatter JSON); sem `print`.

## Estrutura por arquitetura

`hexagonal` (padrão para FastAPI/Flask):

```
src/<pacote>/
├── domain/            # entidades, regras; sem FastAPI, sem SQLAlchemy
├── application/       # casos de uso; ports como typing.Protocol
├── adapters/
│   ├── api/           # routers, schemas Pydantic
│   └── persistence/   # SQLAlchemy, repositórios
└── main.py            # composição
tests/{unit,integration}/
```

`mvc-framework` (Django): estrutura padrão de projeto e apps, com `domain/` ou `services.py` dentro de cada app para regras.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Unitário | pytest | Domínio e casos de uso |
| API | `httpx` + `TestClient` (FastAPI), `pytest-django` | Rotas e serialização |
| Integração | testcontainers-python, marcador `integration` | Banco, filas |
| Propriedades | Hypothesis | Validações e parsers |
| Arquitetura | import-linter (`lint-imports`) | Contratos de import entre camadas |

## Checklist de revisão

- Funções bloqueantes chamadas dentro de código `async`?
- Sessão de banco com escopo por requisição e fechada corretamente?
- Consultas N+1 no ORM (`select_related`, `selectinload`)?
- Tipos `Any` ou `# type: ignore` sem justificativa?
- Configuração via `pydantic-settings`/variáveis de ambiente, sem segredo no código?

## Armadilhas

- Argumento padrão mutável (`def f(x=[])`).
- `except Exception: pass`.
- Instalar pacote com `pip install` fora do lockfile.
- Misturar `requirements.txt` e `pyproject.toml` como fontes da verdade.
