# ADR 0008 — Refinamento com BDD e pipeline de qualidade da story

- **Status:** Aceito
- **Data:** 2026-11-22
- **Emenda:** ADR 0005 (valores de `Etapa`) e ADR 0006 (workflows, activities e ciclo da story)
- **Revisado em 2026-11-22, após o review do onboarding-cartao:** história técnica greenfield, teste de aceitação errado e gate sem teste executado
- **Emendado por:** [ADR 0009](0009-seguranca-no-desenvolvimento.md) (segurança no desenvolvimento)
- **Enxugado em 2026-12-02 (ADR 0010):** o detalhe operacional foi para [`docs/squad/pipeline-da-story.md`](../squad/pipeline-da-story.md)

## Contexto

A story segue hoje implementação → verificação → revisão → integração (ADR 0006). Os critérios de aceite já nascem em Dado/Quando/Então nos skills BMAD, mas ninguém os aprova por história, nenhum teste precisa existir antes do código e nada mede a força dos testes.

A leitura do código em 2026-11-22 também encontrou falhas que tornariam qualquer etapa nova contornável. Nenhuma foi explorada em execução.

| # | Falha | Onde |
|---|---|---|
| F1 | Comandos e políticas dos gates vêm do worktree que a IA edita | `ExecutarVerificacoes`, `pacotesDoProduto` |
| F2 | `aprovar` no limite de iterações integra com gate vermelho e sem revisão | `rodarStory` |
| F3 | Commit feito durante a revisão não passa pelos gates | `rodarStory` |
| F4 | O autor da decisão é a variável `USER`, e a IA roda onde consegue enviar o signal `decidir` | `fabricaDecidir`, worker |
| F5 | O arquivo de resultado fica no worktree e é aceito se já existir, então um agente pode gravar o veredito de outro passo | `ExecutarSkill` |
| F6 | CLIs de IA e gates herdam todo o ambiente do worker, inclusive credenciais | `adapters.Rodar` |
| F7 | Gates de segurança passam sem proteger (ADR 0009) | `docs/ecossistemas/` |

## Opções consideradas

| Tema | Opção | Avaliação |
|---|---|---|
| Aprovação do BDD | Por story, durante o desenvolvimento | Para a fábrica a cada item |
| | Em lote, no planejamento da sprint | Rápida, mas separada da conversa sobre a história |
| | **Por história, no refinamento** | **Escolhida pelo responsável do projeto:** a story já chega aprovada ao desenvolvimento |
| Prova da aprovação | Comando `decidir` | Autor declarado, pode ser forjado (F4) |
| | **PR aprovado com a conta do PM** | **Escolhida:** identidade verificável no provedor Git |
| Story técnica | Sem Gherkin | Entraria no desenvolvimento sem aprovação |
| | **Cenário de regressão** | **Escolhida:** mesma regra de aprovação, sem exigir teste vermelho |
| Teste mutante | 70% no código alterado | Deixa passar até 30% dos mutantes |
| | 100% bruto | Trava em mutantes equivalentes |
| | **100% dos mutantes válidos no código alterado** | **Escolhida pelo responsável do projeto** |
| Local do Gherkin | Arquivos `.feature` como fonte | Separa o critério da história |
| | **Na própria história** | **Escolhida pelo responsável do projeto:** fonte única; `.feature`, se a stack usar, é derivado |
| TDD | Um passo do Temporal por ciclo | Caro e lento |
| | **Ciclo dentro da implementação** | A fábrica comprova o vermelho antes e o verde depois |

## Decisão

O detalhe operacional (passos, regras, teste mutante, limites, pré-requisitos e adoção) está em [`docs/squad/pipeline-da-story.md`](../squad/pipeline-da-story.md). Este ADR fixa:

1. **O PM humano aprova o Gherkin de cada story no refinamento,** num `RefinamentoWorkflow`, por PR. A aprovação só vale se vier de uma conta listada como PM no perfil do branch base, diferente da credencial do worker, e for do último commit do PR, mergeado em branch protegido. O comando `decidir` não aprova Gherkin. Story sem aprovação válida não inicia: na sprint, vira pendência, sem ser pulada.
2. **O Gherkin fica na própria story,** com ids estáveis (`@AC-n`). Mudar o Gherkin invalida a aprovação, e a IA não adapta o cenário ao código.
3. **Story técnica** que cria capacidade nova começa com teste vermelho. Story técnica sem mudança de comportamento tem um cenário de regressão, aprovado pelo PM como os demais. (Regra acrescentada na revisão de 2026-11-22, depois do review do onboarding-cartao, junto com as regras de teste de aceitação errado e de teste executado em `pipeline-da-story.md` §3.)
4. **Pipeline de nove passos,** do refinamento à integração. Design e ameaças, teste mutante, performance e ataque automatizado são acionados pelo risco, que a fábrica recalcula pelo diff e que só sobe.
5. **Segregação:** quem escreve os testes de aceitação não implementa, e quem implementa não revisa. Testes de aceitação têm hash e não mudam na implementação.
6. **Teste mutante:** 100% dos mutantes válidos mortos no código alterado, em risco médio e alto.
7. **Limites de correção** por tipo de falha (padrão: gates 2, mutação 3, revisão 2, performance 2, segurança 2) e no total da story (8 correções, por padrão). Os valores podem mudar no perfil do SHA base. Nenhuma decisão de limite dispensa gate.
8. **F1 a F7 são pré-requisito** e fecham na onda 1, antes das etapas novas.
9. **Gates novos** (`testar_aceitacao`, `mutacao`, `desempenho`) têm comandos no pacote (ADR 0004). O workflow não conhece ferramenta.

## Consequências

- O PM passa a ser necessário antes de toda story. O refinamento precisa andar à frente da sprint.
- Produto precisa de remoto com PR e branch protegido para usar o refinamento. Só com repositório local, a aprovação não é verificável e a story não inicia.
- O worker precisa de credencial própria. Com a mesma conta do PM, o provedor não aceita a aprovação do próprio PR.
- O custo de IA e o tempo por story aumentam. Mutação e performance seguem o risco para conter isso.
- `Etapa` ganha `refinamento` e `testes-aceitacao`, com ajuste no painel, no demo e nos três catálogos de idioma.
- O novo workflow e suas activities entram no contrato do ADR 0006 e nas constantes do instalador.
- Mudanças em `StoryWorkflow`, `SprintWorkflow` e `PlanejamentoWorkflow` exigem `workflow.GetVersion` e teste de replay.
- O perfil ganha contas de PM, caminhos críticos, exclusões de mutação e limites de correção por tipo.
- Produtos em andamento não mudam sozinhos: adotam os novos gates por uma story que atualiza perfil e pacotes.
- Os pacotes precisam informar testes executados e pulados em formato legível por máquina.
