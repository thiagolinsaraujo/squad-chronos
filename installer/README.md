# chronos: instalador da fábrica

CLI que instala e opera o ambiente local da squad-chronos em qualquer máquina com Docker (ADR 0005). O binário é autocontido: traz embutidos o ambiente Temporal (`infra/temporal/`) e os pacotes de ecossistema (`docs/ecossistemas/`). Quem instala não precisa clonar este repositório nem ter Go.

Idiomas: português (`pt-BR`), espanhol latino-americano (`es-419`) e inglês (`en`).

## Uso

```sh
chronos install            # pergunta idioma, squad, país, portas e ecossistemas; sobe o Temporal
chronos guia               # guia pós-instalação: mostra e executa o próximo passo pendente
chronos doctor [--json]    # verifica Docker, Temporal, UI, API HTTP, Prometheus, CLIs de IA, worker e ferramentas dos ecossistemas
chronos painel [--abrir]   # painel em http://localhost:8234: Quadro, Fluxo, Saúde, IA e Qualidade (métricas do Temporal e da fábrica)
chronos painel --demo      # cria execuções de exemplo em todas as etapas (--limpar-demo remove) e preenche com exemplos as métricas da fábrica que ainda não têm dados
chronos up | down | status | logs [serviço]
chronos perfil detectar <repo> [--gravar]   # sugere o .chronos/projeto.yaml de um produto
chronos perfil validar <repo>
chronos bmad idioma <repo>                  # aplica o idioma da squad no BMAD do produto
chronos fabrica onboarding|planejar|sprint|story <repo>   # inicia workflows da fábrica
chronos fabrica sprint|story <repo> --orcamento <usd>      # teto de custo por story; atingido, pausa para decisão
chronos fabrica estado|decidir|rotear <id>  # acompanha, decide uma pausa humana, troca a fila
chronos fabrica pendentes                   # execuções que esperam decisão
```

Os comandos `fabrica` só andam com um worker no ar (`chronos-worker`, ver [`workers/fabrica/README.md`](../workers/fabrica/README.md)). O `doctor` e o `guia` avisam quando falta.

Instalação sem perguntas (CI ou script):

```sh
chronos install --idioma es-419 --nao-interativo --squad pagos --pais MX --ecossistemas go,web-frontend
```

O idioma vem, nesta ordem, de `--idioma`, `CHRONOS_IDIOMA`, da configuração salva e do locale do sistema (`LANG`). A instalação fica em `CHRONOS_HOME` (padrão `~/.chronos`):

| Arquivo | Conteúdo |
|---|---|
| `config.json` | Idioma, squad, país, namespace, portas, ecossistemas, produto e passos pulados do guia |
| `.env` | Variáveis do compose, incluindo a senha do Postgres gerada na instalação (permissão 0600) |
| `infra/temporal/` | Compose, scripts de setup e dynamic config, substituídos a cada `install` |
| `ecossistemas/` | Pacotes de ecossistema desta versão do instalador |

Portas padrão: Temporal 7233, Temporal UI 8233, API HTTP 7243, painel 8234 e Prometheus 8235. Se alguma estiver ocupada, o `install` sugere a próxima livre. A API HTTP, o painel e o Prometheus escutam só em `127.0.0.1`.

O Prometheus vem ligado por padrão (`--observabilidade=false` desliga). Ele coleta as métricas do servidor Temporal, e a aba **Saúde** do painel as mostra: resultados dos workflows, backlog por task queue, requisições, latência p95, erros e persistência. A aba tem seleção de período, zoom por arraste, legenda clicável e tabela por gráfico. A aba **Fluxo** calcula indicadores das execuções: stories por etapa, situação por squad, idade, concluídas por dia, lead time e decisões pendentes. Atalhos: `1` `2` `3` trocam de aba, `R` atualiza, `T` troca o tema e `?` lista os atalhos. O setup cria o namespace e os search attributes `Squad`, `Pais`, `Projeto`, `Componente`, `Story` e `Etapa`. Eles formam o contrato que os workflows atualizam e que o dashboard da fase 2 lê.

Há um ambiente por máquina: o projeto do compose se chama `chronos`, então dois `CHRONOS_HOME` diferentes compartilham os mesmos containers.

## Desenvolvimento

Requer Go 1.22+. Na raiz do repositório:

```sh
make chronos        # copia os assets e gera bin/chronos
make chronos-test   # go vet + testes
make chronos-dist   # binários para macOS, Linux e Windows em bin/dist/
```

O `make` copia `infra/temporal/` e `docs/ecossistemas/*.md` para `internal/assets/data/` (ignorado pelo Git) antes do build. Um `go build` direto gera um binário sem esses arquivos, e o `install` avisa.

| Pacote | Responsabilidade |
|---|---|
| `internal/cli` | Comandos, saída e guia |
| `internal/doctor` | Verificações (as mesmas que o guia usa) |
| `internal/ambiente` | `docker compose` sobre `CHRONOS_HOME` |
| `internal/bmad` | Bloco gerenciado de idioma no `_bmad/custom/config.toml` do produto |
| `internal/painel` | Painel e comandos da fábrica: cliente da API HTTP do Temporal, consultas ao Prometheus (`prometheus.go`), servidor local, página embutida (`pagina.html`, `estatico/`) e modo demo |
| `internal/prompt` | Perguntas só com a entrada padrão (funciona em qualquer terminal e em pipes) |

Três pacotes são compartilhados com o worker e ficam no módulo [`comum/`](../comum) (`make comum-test`):

| Pacote | Responsabilidade |
|---|---|
| `comum/i18n` | Catálogos em `locales/*.json` e resolução do idioma |
| `comum/ecossistema` | Frontmatter dos pacotes, requisitos e detecção |
| `comum/perfil` | Validação e sugestão do `.chronos/projeto.yaml` |

O instalador não depende do SDK do Temporal: `chronos fabrica` usa a API HTTP e repete as constantes do contrato em `internal/painel/comandos.go` (ADR 0006).

### Adicionar um idioma

1. Copie `comum/i18n/locales/en.json` para `<id>.json` e traduza os valores.
2. Adicione o id em `Suportados`, `Nome`, `NomeParaBMAD` e `Normalizar` (`comum/i18n/i18n.go`).
3. Aceite as respostas de sim/não do idioma em `internal/prompt/prompt.go`.
4. `make chronos-test`: os testes acusam chaves faltando, número de argumentos diferente e chaves usadas no código que não existem.

Os pacotes de ecossistema continuam em português; traduzi-los é trabalho separado.

## Próximos passos (fora da fase 1)

- Distribuição assinada: GoReleaser, cosign, Homebrew, Scoop e winget.
- Tempo na etapa atual: exige um search attribute novo (ex.: `EtapaDesde`) e, portanto, mudança no contrato do ADR 0005.
- Painel compartilhado pela squad (hoje cada pessoa roda o seu, local).
- TLS e API key para Temporal fora da máquina local (ADR 0007).
