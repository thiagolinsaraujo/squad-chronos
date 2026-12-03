# ADR 0010 — ADRs enxutos, só para decisões difíceis de reverter

- **Status:** Aceito
- **Data:** 2026-12-02

## Contexto

Os ADRs 0006, 0008 e 0009 chegaram, respectivamente, a 121, 164 e 113 linhas porque misturavam decisão com desenho, plano de adoção e backlog. Nos produtos, a squad gerava ADRs em toda fase de solução, mesmo em produto pequeno. Isso deixava o processo verboso e enchia o contexto dos agentes, que carregam `docs/adr/*.md` como fato persistente. Retirar os ADRs, porém, apagaria o "porquê" que impede um agente sem memória de desfazer uma decisão.

## Opções consideradas

| Opção | Avaliação |
|---|---|
| Retirar os ADRs | Perde a rastreabilidade citada no código e nas instruções dos agentes |
| Manter como está | Verboso, e o contexto dos agentes cresce a cada ADR |
| **ADR curto e só para o que é difícil de reverter** | **Escolhida** |

## Decisão

1. **Exige ADR:** contrato (nomes, payloads e semântica de workflows, activities, signals, queries, task queues e search attributes), stack, orquestrador, política de segurança ou de qualidade e mudança de estilo de arquitetura.
2. **Não exige ADR:** decisão reversível sem custo. Vai para uma linha em [`docs/decisoes.md`](../decisoes.md).
3. **Um ADR cabe em uma página** (referência: 60 linhas, sem contar tabelas de nomes de contrato) e só tem contexto, opções, decisão e consequências. Contrato (nomes, payloads, semântica) e política (o que bloqueia, limites, condições de aprovação) ficam no ADR, mesmo que repetidos no documento de desenho. O desenho vai para `docs/fabrica/` ou `docs/squad/`, e o plano vai para épicos e stories.
4. **Nos produtos,** a fase de solução entrega o documento de arquitetura e o `.chronos/projeto.yaml`. ADR no produto só para mudar a stack, migrar a arquitetura ou mudar um contrato público.
5. **Os ADRs existentes mantêm número e status.** Os ADRs 0006, 0008 e 0009 foram enxugados sem mudar decisão. O mesmo commit levou a revisão de 2026-11-22 do ADR 0008 (story técnica nova começa vermelha, teste de aceitação errado, teste executado), registrada no item 3 dele.

## Consequências

- O desenho da fábrica fica em `docs/fabrica/arquitetura.md`, e o detalhe do pipeline em `docs/squad/pipeline-da-story.md` e `docs/squad/seguranca.md`. Esses documentos mudam junto com o código, sem ADR, desde que não mudem contrato nem política.
- Emendas continuam valendo, mas curtas, apontando para o documento de desenho.
- O override do `bmad-architecture` que o onboarding grava nos produtos ainda não diz quando escrever ADR (ele não pede ADR, mas também não restringe). O ajuste é a story 2.7.
