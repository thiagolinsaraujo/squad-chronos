---
id: iac
nome: Infraestrutura como código (Terraform, OpenTofu)
versao_pacote: 2
responsavel: "[a definir]"
linguagens: [hcl]
marcadores: ["*.tf", ".terraform.lock.hcl"]
frameworks: [terraform, opentofu]
requisitos_worker: [terraform>=1.6 ou opentofu, tflint, checkov]
arquiteturas: [iac-modular]
arquitetura_padrao: iac-modular
comandos:
  instalar: terraform init -backend=false -input=false
  formatar: terraform fmt -check -recursive
  lint: tflint --recursive
  build: terraform validate
  testar: terraform test
  seguranca: checkov -d . --quiet --compact
variantes:
  opentofu:
    instalar: tofu init -backend=false -input=false
    formatar: tofu fmt -check -recursive
    build: tofu validate
    testar: tofu test
grafo:
  extensoes: [.tf]
  importa: ['^\s*source\s*=\s*"(\.[^"]+)"']
---

# Infraestrutura como código

> **Nenhuma IA executa `plan` com credenciais reais, `apply` ou `destroy`.** Os gates rodam sem backend e sem credenciais. `plan` e `apply` acontecem no pipeline do produto, com aprovação humana. O workflow trata isso como pausa para aprovação (docs/squad/README.md, regra 4 dos gates).

## Convenções

- Versões de Terraform/OpenTofu e providers fixadas (`required_version`, `required_providers`, lockfile versionado).
- Estado remoto com lock; nunca versionar `*.tfstate`.
- Nada de segredo em `.tf` ou `.tfvars` versionados; use o gerenciador de segredos da nuvem.
- Nomes e tags padronizados (ambiente, produto, responsável).
- Variáveis com `type`, `description` e `validation` quando fizer sentido; outputs documentados.

## Estrutura por arquitetura

`iac-modular`:

```
modules/
└── <modulo>/            # main.tf, variables.tf, outputs.tf, versions.tf, README.md
    └── tests/*.tftest.hcl
envs/
├── dev/                 # composição dos módulos + backend + tfvars do ambiente
├── hml/
└── prd/
```

Módulos não definem backend nem provider com credenciais; ambientes não declaram recursos soltos, só compõem módulos.

## Testes

| Nível | Ferramenta | Cobre |
|---|---|---|
| Estático | `fmt`, `validate`, tflint | Sintaxe, boas práticas do provider |
| Segurança | Checkov ou Trivy (`trivy config .`) | Configuração insegura |
| Unitário | `terraform test` com `command = plan` e providers mockados | Lógica dos módulos |
| Integração | `terraform test` com `apply` em conta isolada | Somente no pipeline, com aprovação |

## Checklist de revisão

- A mudança recria recurso com estado (banco, bucket) por causa de renomeação? Use bloco `moved`.
- `lifecycle { prevent_destroy = true }` nos recursos críticos?
- Regras de rede abertas para `0.0.0.0/0`?
- Criptografia em repouso e em trânsito habilitada?
- Permissões IAM com privilégio mínimo, sem curingas?

## Armadilhas

- Rodar `terraform init -upgrade` e alterar o lockfile sem pedido.
- Fixar `count`/`for_each` em valores só conhecidos depois do apply.
- Colocar `provider` dentro de módulo reutilizável.
