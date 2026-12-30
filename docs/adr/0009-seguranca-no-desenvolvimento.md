# ADR 0009 — Segurança no desenvolvimento

- **Status:** Aceito
- **Data:** 2026-11-22
- **Emenda:** ADR 0008 (pipeline, limites de correção, pré-requisitos e adoção)
- **Enxugado em 2026-12-02 (ADR 0010):** o detalhe operacional foi para [`docs/squad/seguranca.md`](../squad/seguranca.md)
- **Emenda proposta:** [ADR 0011](0011-issues-grafo-ataque-e-operacao.md) (semântica do gate `ataque`)

## Contexto

O objetivo é que o código saia da fábrica seguro, desenvolvido com as práticas de mercado. Hoje o gate `seguranca` verifica quase só dependências, e parte dos pacotes não protege (falha **F7**, detalhe em [`docs/squad/seguranca.md`](../squad/seguranca.md)). SAST explícito só existe em Ruby e IaC. Nenhum pacote tem teste dinâmico ou de ataque.

## Opções consideradas

| Opção | Avaliação |
|---|---|
| Só reforçar os scanners | Não pega falha de lógica, de autorização ou de execução |
| Pentest humano assinado dentro da fábrica | Rejeitada: as empresas têm time próprio de pentest |
| Segurança com pacote de evidências para terceiros | Rejeitada: o objetivo é o código seguro, não a documentação |
| **Segurança em cada passo, com ataque automatizado** | **Escolhida pelo responsável do projeto** |

## Decisão

O detalhe operacional (prática por passo, referências, bloqueios, regras do ataque, gates, escopo e adoção) está em [`docs/squad/seguranca.md`](../squad/seguranca.md). Este ADR fixa:

1. **Segurança em cada passo do pipeline do ADR 0008,** com cenários de abuso (`@SEC`) aprovados pelo PM, STRIDE e LINDDUN no design, e ataque automatizado (passo 8A) quando o diff toca superfície exposta ou o risco é alto.
2. **Régua:** OWASP ASVS 5.0 (nível 2 em tudo; nível 3 em autenticação, dinheiro e dado pessoal), Top 10, API Security Top 10, MASVS, LLM Top 10 e Agentic Top 10. Servem de régua e não geram relatório de conformidade.
3. **Bloqueia:**
   - achado crítico, alto ou médio introduzido pela story;
   - segredo no código, em qualquer severidade;
   - dependência com falha crítica ou alta, mesmo se já existia (sem versão corrigida, troca a dependência ou pausa);
   - falha antiga que a story torna explorável (senão, vira story de correção);
   - suspeita de falso positivo inconclusiva, depois de um agente independente analisar;
   - scanner com erro, ausente ou sem resultado (pausa sem gastar correção).

   Achado de segurança bloqueante não tem exceção por `decidir`, nem pela pendência de exceção do F2.
4. **O ataque** só alcança o ambiente efêmero, com dados sintéticos, nunca terceiros. Quem ataca não corrige.
5. **Limite:** 2 correções de segurança por história, dentro do total de 8 do ADR 0008.
6. **Gates novos:** `segredos`, `sast`, `imagem` e `ataque`, com comandos nos pacotes (ADR 0004).
7. **Fora do escopo:** pentest humano, pacote de evidências para terceiros, red team e conformidade regulatória.

## Consequências

- O tempo e o custo de IA por história aumentam, sobretudo com superfície exposta.
- O worker precisa de ambiente efêmero com rede restrita e de simuladores das integrações.
- O perfil precisa declarar superfícies expostas, alvos do ataque e como subir o ambiente.
- Os pacotes precisam de novos comandos e requisitos de worker. As ferramentas têm versão fixada, por serem também risco de cadeia de suprimentos.
- O passo 8A e o revisor de segurança mudam o `StoryWorkflow`: exigem `workflow.GetVersion` e teste de replay.
- O pipeline reduz o risco, mas não garante ausência de vulnerabilidade.
