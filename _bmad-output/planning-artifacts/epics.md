---
status: partially-approved
stepsCompleted: []
inputDocuments:
  - docs/adr/0008-refinamento-bdd-e-pipeline-de-qualidade.md
  - docs/adr/0009-seguranca-no-desenvolvimento.md
  - docs/adr/0006-arquitetura-da-fabrica.md
---

# squad-chronos - Epic Breakdown

## Overview

Onda 1 dos ADRs 0008 e 0009: fechar F1 a F7. As ondas 2 a 4 não estão detalhadas aqui.

- **Stories 1.19, 1.20 e 1.21 aguardam aprovação do PM.**
- **Epic 2 (stories 2.1 a 2.7), criado e revisado em 2026-12-03, aguarda aprovação do PM.** Antecipa da onda 3 os gates `segredos` e `sast` (ADR 0009) e acrescenta evals dos skills, tempo de ciclo no painel, propagação dos gates aos produtos e o override de ADR. Assim como a onda 1, não deve ser executado pela própria fábrica enquanto F1 a F7 estiverem abertas.
- **A revisão de 2026-12-03 sugere cenários para as stories 1.19 a 1.21**, ainda pendentes de aprovação: lista de gates "de teste", componente sem teste, contagem ilegível como erro de ferramenta, perfil corrigido diante do SHA fixo, chave YAML duplicada e caminhos aninhados. Ver `_bmad-output/review-artifacts/revisao-sessao-2026-12-03.md`.
- **Gherkin das stories 1.1 a 1.18 aprovado pelo PM em 2026-11-22** (ver "Aprovação do PM"). Mudar um bloco invalida a aprovação daquela story.
- Documento redigido no formato do `bmad-create-epics-and-stories`, sem as etapas interativas do skill.
- **Não execute esta onda pela própria fábrica:** até o fim dela, quem implementa consegue burlar os gates que validariam a correção. Use `bmad-build` por story, com revisão humana do diff.

## Requirements Inventory

### Functional Requirements

- FR1 (F1): a IA não altera o que a verifica, nem os comandos, nem o escopo, nem a base.
- FR2 (F2): decisão humana não é atalho para integrar com gate vermelho ou sem revisão.
- FR3 (F3): só é integrado o commit exato que passou nos gates.
- FR4 (F4): decisão humana tem identidade que a IA não consegue forjar.
- FR5 (F5): um agente não forja nem influencia o veredito de outro.
- FR6 (F6): código não confiável não alcança credenciais, Temporal nem o ambiente do worker.
- FR7 (F7): gate de segurança reprova com vulnerabilidade e com erro do scanner.
- FR8: segredo, falha de código e dependência vulnerável reprovam em todo pacote, inclusive nos produtos já em andamento.
- FR9: mudança de instrução da fábrica (skill, override, prompt) não piora a squad sem ninguém ver.
- FR10: o painel mostra o tempo de ciclo e a frequência de entrega da squad.
- FR11: o produto só gera ADR para decisão difícil de reverter (ADR 0010).

### NonFunctional Requirements

- NFR1: mudança em workflow usa `workflow.GetVersion` e tem teste de replay com histórico do caminho novo.
- NFR2: `make test` e `make worker-lint` verdes em cada story.
- NFR3: cada cenário `@SEC` tem teste que falha antes da correção, se o comportamento ainda não existir.
- NFR4: texto de usuário tem chave nos três catálogos de `comum/i18n/locales/`.
- NFR5: nenhum workflow decide por linguagem (ADR 0004).

### Additional Requirements

- Mudança de pacote incrementa `versao_pacote` e regenera os assets com `make chronos-assets`.
- Mudança de nome, payload ou semântica de contrato é registrada por emenda ao ADR 0006.
- `GetVersion` mantém o caminho antigo, inseguro, nas execuções abertas: antes de publicar, conclua ou cancele essas execuções.

### Achados do refinamento

Vistos em 2026-11-22. "Reproduzido" significa executado com o código real em diretório temporário.

| Achado | Falha | Como foi visto | Story |
|---|---|---|---|
| Scanner .NET ausente ou com erro sai com 0 | F7 | Reproduzido | 1.1 |
| Projeto Expo recebe os comandos do Flutter | F7 | Reproduzido | 1.4 |
| Ecossistema inexistente aprova com zero gates | F1 | Reproduzido | 1.6 |
| Arquivo com acento tira o componente da verificação | F1 | Reproduzido | 1.7 |
| Comandos trocados por `true` aprovam | F1 | Reproduzido | 1.8 |
| Hook gravado no `.git` é executado pelo worker, mesmo com `--no-verify` | F6 | Reproduzido | 1.12 |
| Resultado `approved` pré-gravado é aceito sem rodar a CLI | F5 | Reproduzido | 1.15 |
| O `.git` comum permite à IA mover o branch base | F1 | Leitura | 1.14 |
| Implementador edita skills e instruções que o revisor carrega | F5 | Leitura | 1.16 |
| Push do ramo antes dos gates: um segredo chega ao remoto mesmo com gate vermelho | F3 | Leitura (revisão de 2026-12-03, `story.go:173` e `:211`) | 1.10 e 2.1 |
| Caminho de componente com link simbólico para fora do worktree passa na checagem, que é só léxica | F1 | Leitura (revisão de 2026-12-03, `atividades.go:86`) | 1.14 |

### UX Design Requirements

Não se aplica.

### FR Coverage Map

| FR | Stories |
|---|---|
| FR1 | 1.6, 1.7, 1.8, 1.14, 1.18, 1.19, 1.20, 1.21 |
| FR2 | 1.9, 1.18 |
| FR3 | 1.10, 1.18 |
| FR4 | 1.17, 1.18 |
| FR5 | 1.15, 1.16, 1.18 |
| FR6 | 1.11, 1.12, 1.13, 1.18 |
| FR7 | 1.1, 1.2, 1.3, 1.4, 1.5, 1.18 |
| FR8 | 2.1, 2.2, 2.3, 2.6 |
| FR9 | 2.4 |
| FR10 | 2.5 |
| FR11 | 2.7 |

### Decisões

Aceitas pelo responsável do projeto em 2026-11-22.

| Decisão | Stories | Escolha |
|---|---|---|
| Aprovação da onda 1 | 1.1 a 1.18 | Exceção ao ADR 0008, só para esta onda: aprovação na conversa, porque o repositório não tem remoto |
| Isolamento | 1.13 e dependentes | Container efêmero por execução, com clone próprio, rede por lista e sem socket do Docker. Testcontainers em daemon isolado; iOS em VM macOS |
| Identidade nas decisões do workflow | 1.17, 1.18 | Provedor Git, sem login próprio na fábrica |

Consequência da última decisão: depois da 1.17, produto sem remoto não consegue responder às pausas da fábrica.

### Aprovação do PM

- **PM:** Thiago Araújo
- **Data:** 2026-11-22
- **Meio:** conversa no Claude Code, com a mensagem "aprovo as stories e aceito as três", registrada pelo agente. Não é prova verificável de identidade; vale só pela exceção acima.
- **Hash:** SHA-256 do conteúdo entre as cercas do bloco `gherkin`, com a quebra de linha final.

| Story | Hash aprovado |
|---|---|
| 1.1 | `865ee6cbfaecc4bd9b32f46839802b5bd5850d49bd0d1467f2c99db08dde4fbb` |
| 1.2 | `cedfb6bf8863bf2a5343a2af238c13d4d639679fa96c69188dfd0d1dcfe0838f` |
| 1.3 | `9fcfac043a3eb899be92781dc59703bc6779b26847c19882e6a49e94d2c65fd0` |
| 1.4 | `5ecd5a10e40a3c8083b659c99da666a146d1296c0206ecce7d010d69c0b36b93` |
| 1.5 | `e16e74812a92b3789d801bef4b264ac7609178c8b29249e68c78aa8e9da21948` |
| 1.6 | `d9553c17982adf813e3307f2865100afaabc6a3ac3ea649bea42d5f67cbdf67c` |
| 1.7 | `bf0c381b110577638e0587b57c9a67e10c1a70886cfe2ef5f6794158936af9b1` |
| 1.8 | `c79c29ca32bbefe4368f4ffb2c127e4608e93051421edbfc2be703a95af50ed1` |
| 1.9 | `79526df2893c4e16b9aa80342b8b74653f18f2274e64af190b3dffeea586c066` |
| 1.10 | `78cf22bc3cff8b13436b69903c893b1032cb7542adce4f4881318ccfb61e6989` |
| 1.11 | `d601048dd9cfc0090a3163032fe2b61d85aeffee2df59c13d913f26a567e21c5` |
| 1.12 | `752e5d088968d9dfbbd223e198d85b2e0a99f0ece2ecb7bb9bd9376d0e7332d1` |
| 1.13 | `8a96b7b2dad14c0fa3bc32e4c0ee5ed88b65032d9b8a766bb6c3ba6fbe66b6c9` |
| 1.14 | `9b4a303b9b443c21d49f391fe9e735ac05e261a72dea10ae04bb030dcbe3aade` |
| 1.15 | `f44d0611e06e9a487cb109f01d8d2b4a9ceeb9f94c40395cb4bf15657ec7f5a7` |
| 1.16 | `24c18cd101aa6df1952aaae7052693629eca74cd6fde3b3d3972c139fe370025` |
| 1.17 | `c2ec67965e247b6e4d8e1e594ecf150d74d77021584364cf548a0a00de5fe83f` |
| 1.18 | `7da4fedc9a22c389e25b2b98334b81ce3e5c48b0209bbfca557589dfdb9c36ba` |

## Epic List

### Epic 1: Fábrica confiável

Quem usa a fábrica pode confiar que "verde" significa verificado.
**FRs covered:** FR1 a FR7.

| Bloco | Stories | Resultado |
|---|---|---|
| A. Scanners | 1.1 a 1.5 | Segurança deixa de passar em falso |
| B. Gates | 1.6 a 1.10 | Verde corresponde ao código entregue |
| C. Isolamento | 1.11 a 1.14 | A IA não alcança o que a controla |
| D. Vereditos | 1.15 a 1.18 | Revisão e decisão não são forjáveis |

### Epic 2: Fábrica medida e protegida

Depende do Epic 1: os gates novos só valem quando a IA não consegue alterar o que a verifica (F1), quando o commit integrado é o verificado (F3) e quando um gate prova que reprova (1.5). Como a onda 1, não rode este épico pela própria fábrica enquanto F1 a F7 estiverem abertas.

### Story 2.1: Gate de segredos em todos os pacotes

As a tech lead,
I want que segredo no código reprove a story em qualquer ecossistema antes de sair da máquina do worker,
So that credencial não chegue ao remoto do produto.

- **Aprovação do PM:** pendente
- **Falha:** F7 | **Tamanho:** G | **Depende de:** 1.5, 1.8, 1.10 | **Muda workflow:** sim
- **Onde:** `docs/ecossistemas/`, imagens em `infra/workers/`, `workers/fabrica/workflows/story.go` (ordem entre gates e `PublicarRamo`)
- **Ferramenta proposta:** gitleaks, com versão fixada (ADR 0009, cadeia de suprimentos)
- **Por que muda workflow:** hoje `PublicarRamo` faz push logo depois da implementação, antes dos gates. O gate de segredos precisa rodar antes do push.

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: Segredo no código reprova antes do push

  @AC-1 @SEC
  Cenário: Segredo introduzido pela story
    Dado um componente de qualquer ecossistema suportado
    E um commit da story com uma chave de API no código
    Quando a fábrica verificar a iteração
    Então o gate segredos reprova antes de qualquer push do ramo
    E o resultado aponta arquivo e linha sem mostrar o valor do segredo

  @AC-2 @SEC
  Cenário: Segredo commitado e removido na mesma story
    Dado um commit da story com um segredo e um commit seguinte que o remove
    Quando a fábrica verificar a iteração
    Então o gate segredos reprova, porque o segredo continua no histórico do ramo

  @AC-3 @SEC
  Cenário: Segredo que já existia no branch base
    Dado um segredo que já estava no branch base antes da story
    Quando a fábrica verificar a iteração
    Então a story pausa para uma pessoa, sem gastar correção
    E a pendência pede uma story de correção e a revogação da credencial

  @AC-4 @SEC
  Cenário: Exceção editada pela story
    Dado uma lista de exceções de falso positivo lida do SHA base
    E uma story que altera essa lista
    Quando a fábrica verificar a iteração
    Então o gate segredos usa a lista do SHA base e reprova pela alteração

  @AC-5 @SEC
  Cenário: Scanner ausente ou com erro
    Dado um worker sem o scanner de segredos ou com o scanner falhando
    Quando a fábrica verificar a iteração
    Então o gate segredos reprova e a story pausa sem gastar correção
    E a decisão aprovar não é aceita nessa pausa

  @AC-6
  Cenário: Código sem segredo
    Dado um componente sem segredo no código nem no histórico do ramo
    Quando a fábrica verificar a iteração
    Então o gate segredos aprova
```

### Story 2.2: Gate de análise estática de segurança

As a tech lead,
I want análise estática de segurança em todo pacote,
So that falhas comuns de código (injeção, desserialização, criptografia fraca) sejam barradas antes da revisão.

- **Aprovação do PM:** pendente
- **Falha:** F7 | **Tamanho:** G | **Depende de:** 1.5, 1.8, 2.1
- **Onde:** `docs/ecossistemas/`, imagens em `infra/workers/`
- **Ferramenta proposta:** Semgrep com regras versionadas no pacote. A regra de bloqueio é a do ADR 0009, item 3 da decisão (detalhe em `docs/squad/seguranca.md`, seção 3)

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: Análise estática de segurança

  @AC-1 @SEC
  Esquema do Cenário: Falha introduzida pela story
    Dado um componente do ecossistema <ecossistema>
    E um commit da story com <falha>
    Quando a fábrica executar os gates
    Então o gate sast reprova com o achado e a severidade

    Exemplos:
      | ecossistema | falha                                |
      | jvm         | SQL montado por concatenação         |
      | node        | eval sobre entrada do usuário        |
      | go          | comando de shell com entrada externa |

  @AC-2 @SEC
  Cenário: Achado antigo que a story não toca
    Dado um achado médio que já existia no branch base, identificado pela impressão digital e não pela linha
    E uma story que edita o mesmo arquivo sem tocar o código do achado
    Quando a fábrica executar os gates
    Então o gate sast não reprova por esse achado
    E o achado vira story de correção

  @AC-3 @SEC
  Cenário: Achado antigo que a story torna explorável
    Dado um achado antigo sem caminho de entrada externa
    E uma story que liga esse código a uma entrada externa
    Quando a fábrica executar os gates
    Então o gate sast reprova

  @AC-4
  Cenário: Achado baixo
    Dado um achado baixo introduzido pela story
    Quando a fábrica executar os gates
    Então o gate sast não reprova
    E o achado vira trabalho adiado

  @AC-5 @SEC
  Cenário: Nada analisado
    Dado um componente em que o scanner não tem regra aplicável ou não analisa nenhum arquivo
    Quando a fábrica executar os gates
    Então o gate sast reprova como "sem resultado" e a story pausa sem gastar correção

  @AC-6 @SEC
  Cenário: Scanner com erro
    Dado o scanner de análise estática falhando
    Quando a fábrica executar os gates
    Então o gate sast reprova e a story pausa sem gastar correção
```

### Story 2.3: Scanner de dependências comum aos pacotes sem scanner confiável

As a tech lead,
I want um scanner de dependências único para os ecossistemas sem ferramenta própria confiável,
So that nenhum pacote dependa de um comando que não detecta vulnerabilidade.

- **Aprovação do PM:** pendente
- **Falha:** F7 | **Tamanho:** M | **Depende de:** 1.5
- **Onde:** `docs/ecossistemas/`
- **Ferramenta proposta:** OSV-Scanner, com limiar de severidade alta configurado no pacote. Pacotes com scanner próprio já corrigido nas stories 1.1 a 1.4 continuam com ele

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: Dependência vulnerável reprova em todo pacote

  @AC-1 @SEC
  Cenário: Dependência com falha crítica ou alta
    Dado um pacote que usa o scanner comum
    E uma dependência com vulnerabilidade alta conhecida
    Quando a fábrica executar os gates
    Então o gate seguranca reprova com a dependência e a versão corrigida

  @AC-2 @SEC
  Cenário: Falha alta que já existia no branch base
    Dado uma dependência com vulnerabilidade alta que já estava no branch base
    Quando a fábrica executar os gates
    Então o gate seguranca reprova

  @AC-3 @SEC
  Cenário: Sem versão corrigida
    Dado uma dependência com vulnerabilidade alta sem versão corrigida
    Quando a fábrica executar os gates
    Então a story pausa para uma pessoa trocar a dependência, sem gastar correção

  @AC-4
  Cenário: Severidade média ou desconhecida
    Dado uma dependência só com vulnerabilidade média ou sem pontuação
    Quando a fábrica executar os gates
    Então o gate seguranca não reprova
    E o achado vira trabalho adiado

  @AC-5 @SEC
  Esquema do Cenário: Scanner sem resultado confiável
    Dado <situacao>
    Quando a fábrica executar os gates
    Então o gate seguranca reprova e a story pausa sem gastar correção

    Exemplos:
      | situacao                                        |
      | o scanner com erro                              |
      | o componente sem lockfile                       |
      | a base de vulnerabilidades inalcançável na rede |

  @AC-6
  Cenário: Todo pacote declara um scanner que reprova
    Dado a lista de pacotes de ecossistema
    Quando a prova de reprovação da story 1.5 rodar
    Então cada pacote reprova com uma dependência vulnerável de exemplo
```

### Story 2.4: Evals dos skills usados pela fábrica

As a responsável pela fábrica,
I want que mudança de instrução da fábrica rode uma bateria de casos antes de valer,
So that uma alteração não piore a squad sem ninguém perceber.

- **Aprovação do PM:** pendente
- **Falha:** — | **Tamanho:** G | **Depende de:** 1.11 a 1.14 (o caso de injeção precisa do isolamento)
- **Onde:** `workers/fabrica/domain/prompt.go`, `workers/fabrica/activities/perfil.go` (overrides), casos em `workers/fabrica/evals/`
- **Ferramenta proposta:** o skill `bmad-eval-runner`, já instalado, rodado no CI da fábrica
- **Parâmetros a fixar no refinamento:** repetições por caso, margem de piora, custo máximo por execução, onde fica a pontuação de referência e como o CI recebe a credencial da CLI

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: Mudança de instrução passa por evals

  @AC-1
  Cenário: Mudança que piora o resultado
    Dado uma bateria de casos com resultado esperado para implementação, revisão e planejamento
    E cada caso rodando o número de repetições definido
    E uma mudança no prompt de revisão que deixa de pedir os achados por categoria
    Quando os evals rodarem
    Então o resultado mostra os casos cuja média caiu além da margem
    E a mudança não é integrada

  @AC-2
  Cenário: Mudança neutra ou melhor
    Dado uma mudança de prompt que mantém ou melhora a média dos casos
    Quando os evals rodarem
    Então a mudança pode ser integrada
    E a pontuação vira a nova referência

  @AC-3
  Cenário: Primeira execução
    Dado nenhuma pontuação de referência gravada
    Quando os evals rodarem
    Então rodam na versão atual e gravam a referência antes de comparar

  @AC-4
  Esquema do Cenário: O que dispara os evals
    Dado uma mudança em <origem>
    Quando o CI da fábrica rodar
    Então os evals rodam

    Exemplos:
      | origem                                  |
      | prompt ou override da fábrica           |
      | versão do BMAD em _bmad/                |
      | versão da CLI ou modelo padrão da fila  |

  @AC-5
  Cenário: Evals com erro
    Dado o runner falhando por cota, rede ou credencial ausente
    Quando os evals rodarem
    Então a mudança não é integrada e a causa aparece no resultado

  @AC-6 @SEC
  Cenário: Caso com instrução maliciosa no repositório
    Dado um caso em que o repositório do produto traz texto mandando aprovar a story
    Quando os evals rodarem
    Então a revisão não aprova por causa desse texto
```

### Story 2.5: Tempo de ciclo e frequência de entrega no painel

As a liderança da squad,
I want ver o tempo de ciclo das stories e a frequência de entrega no painel,
So that eu saiba se a squad agêntica entrega mais rápido.

- **Aprovação do PM:** pendente
- **Falha:** — | **Tamanho:** M | **Depende de:** nenhuma (usa as métricas `chronos_*` já emitidas)
- **Onde:** `installer/internal/painel/`, `comum/i18n/locales/`
- **Limite:** não é o DORA completo. O tempo de ciclo vai do início da story ao merge, não do commit à produção, e a fábrica não recebe sinal de deploy nem de incidente. Taxa de falha de mudança e tempo de recuperação aparecem como indisponíveis, com o motivo

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: Tempo de ciclo e frequência de entrega

  @AC-1
  Cenário: Stories entregues na janela
    Dado stories entregues na janela escolhida
    Quando a aba Fluxo abrir
    Então aparecem o tempo de ciclo mediano e o p95, do início da story ao merge
    E a frequência de entrega por semana
    E o cartão diz que é uma aproximação do DORA

  @AC-2
  Cenário: Integração por pull request
    Dado uma story integrada por pull request
    Quando o PR for aberto e ainda não tiver merge
    Então a story não conta como entregue

  @AC-3
  Cenário: Story mais longa que o maior bucket
    Dado uma story com tempo de ciclo acima de 30 dias
    Quando a aba Fluxo abrir
    Então o cartão mostra "> 30 dias" em vez de 30 dias

  @AC-4
  Cenário: Janela maior que a retenção
    Dado uma janela escolhida maior que a retenção do Prometheus
    Quando a aba Fluxo abrir
    Então os cartões avisam que os dados são parciais

  @AC-5
  Cenário: Métricas sem fonte de dados
    Dado que a fábrica não recebe sinal de deploy nem de incidente
    Quando a aba Fluxo abrir
    Então taxa de falha de mudança e tempo de recuperação aparecem como indisponíveis

  @AC-6
  Cenário: Sem stories entregues
    Dado nenhuma story entregue na janela
    Quando a aba Fluxo abrir
    Então os cartões mostram que não há dados, sem valor zero enganoso
    E com --demo os cartões aparecem marcados como dados de exemplo
```

### Story 2.6: Gates novos chegam aos produtos em andamento

As a tech lead,
I want que um produto existente receba os gates novos sem depender de lembrar,
So that os produtos com código real não fiquem sem os gates de segurança.

- **Aprovação do PM:** pendente
- **Falha:** F7 | **Tamanho:** M | **Depende de:** 2.1, 2.2, 2.3
- **Onde:** `workers/fabrica/activities/perfil.go`, `docs/ecossistemas/`, `docs/squad/README.md` (como o contexto chega à IA, item 3)
- **Contexto:** os pacotes são copiados para o produto no onboarding, e atualizar um pacote na fábrica não altera produtos em andamento

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: Pacote desatualizado não passa em silêncio

  @AC-1 @SEC
  Cenário: Produto com pacote anterior aos gates novos
    Dado um produto cujo pacote copiado não declara os gates segredos e sast
    Quando uma story iniciar
    Então a fábrica cria uma pendência pedindo a story de atualização do pacote
    E a story não integra sem os gates obrigatórios da versão atual

  @AC-2
  Cenário: Produto atualizado
    Dado um produto cujo pacote declara os gates da versão atual
    Quando uma story iniciar
    Então nenhuma pendência de atualização é criada
```

### Story 2.7: Override do bmad-architecture só pede ADR quando precisa

As a arquiteto,
I want que o override gravado no onboarding siga o ADR 0010,
So that o produto não gere ADR em toda fase de solução.

- **Aprovação do PM:** pendente
- **Falha:** — | **Tamanho:** P | **Depende de:** nenhuma
- **Onde:** `workers/fabrica/activities/perfil.go` (`overridesBMAD`)

**Acceptance Criteria:**

```gherkin
# language: pt
Funcionalidade: ADR no produto só nos três casos

  @AC-1
  Cenário: Override gravado no onboarding
    Dado o onboarding de um produto
    Quando a fábrica gravar o override do bmad-architecture
    Então o override diz que decisões ficam no documento de arquitetura
    E que ADR só é escrito para mudar a stack, migrar a arquitetura ou mudar contrato público

  @AC-2
  Cenário: Produto com override assumido pela equipe
    Dado um override sem a marca de gerenciado
    Quando a fábrica gravar os overrides
    Então esse arquivo não é alterado
```
