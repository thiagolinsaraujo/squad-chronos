# ADR 0008 — Refinamento com BDD e pipeline de qualidade da story

- **Status:** Aceito
- **Data:** 2026-11-22
- **Emenda:** ADR 0005 (valores de `Etapa`) e ADR 0006 (workflows, activities e ciclo da story)
- **Emendado por:** [ADR 0009](0009-seguranca-no-desenvolvimento.md) (segurança no desenvolvimento)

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

### 1. O PM aprova o Gherkin no refinamento

1. O refinamento fica entre a criação das stories e o desenvolvimento, em um `RefinamentoWorkflow` (`refinamento-<projeto>-<story>`).
2. A IA redige os cenários em um bloco `gherkin` **dentro da história**: na seção da story em `epics.md` ou no campo `gherkin` do `stories.yaml`. Cada cenário tem id estável (`@AC-1`) e cobre caminho feliz, erros e limites.
3. A fábrica abre um PR com a história. O **PM humano** aprova, pede alterações ou fecha o PR para devolver a história. A persona John pode redigir, mas nunca aprova.
4. A aprovação só vale se:
   - vier de uma conta listada como PM no perfil do branch base;
   - essa conta for diferente da credencial do worker, que abre o PR;
   - for do último commit do PR, com o PR mergeado em branch protegido.

   A fábrica consulta o provedor Git e registra história, hash do bloco, conta, commit e data. O comando `decidir` não aprova Gherkin.
5. Story sem aprovação válida não inicia, tanto no `sprint` quanto no `story`. Na sprint ela vira pendência, sem ser pulada, porque as stories seguem em ordem.
6. Story técnica, sem mudança de comportamento, tem ao menos um cenário de regressão aprovado do mesmo modo. O teste desse cenário deve passar antes e depois da mudança, sem exigência de vermelho.
7. Mudar o Gherkin invalida a aprovação. Se a necessidade surgir no desenvolvimento, a story volta ao refinamento. A IA não adapta o cenário ao código.

### 2. Pipeline da story

| # | Passo | `Etapa` | Passa quando | Aplica-se a |
|---|---|---|---|---|
| 1 | Refinamento e risco | `refinamento` (nova) | PM aprovou o Gherkin e o risco está definido | Toda story |
| 2 | Design, contrato e ameaças | `refinamento` | Tech lead aprovou | Risco alto ou mudança de contrato |
| 3 | Testes de aceitação | `testes-aceitacao` (nova) | Cada cenário tem teste sem skip: falha por asserção ou, em story técnica, passa como regressão | Toda story |
| 4 | TDD e implementação | `implementacao` | Testes verdes e código refatorado | Toda story |
| 5 | Qualidade e segurança | `verificacao` | Gates obrigatórios verdes, zero achado de segurança bloqueante e risco recalculado pelo diff | Toda story |
| 6 | Teste mutante | `verificacao` | Todo mutante do código alterado está morto ou pendente como suspeito de equivalência (seção 4) | Risco médio e alto |
| 7 | Revisão independente | `revisao` | Sem achado `patch` ou `decision-needed` aberto, zero achado de segurança bloqueante e suspeitas de equivalência decididas | Toda story |
| 8 | Performance | `verificacao` | p95, erros e vazão dentro do orçamento | Caminho crítico |
| 8A | Ataque automatizado | `verificacao` | Nenhum achado bloqueante confirmado (ADR 0009) | Superfície exposta alterada ou risco alto |
| 9 | Integração | `integracao` | Gates verdes no commit final, zero mutante pendente, zero achado de segurança bloqueante e cada cenário ligado a teste executado | Toda story |

Entrega progressiva (canário e rollback) fica fora deste ADR, pois depende de ambiente de deploy.

### 3. Regras

- **Segregação:** quem escreve os testes de aceitação não implementa, e quem implementa não revisa. Cada papel é uma execução separada.
- **Vermelho válido:** falha por asserção. Erro de ambiente, de compilação ou teste pulado não conta. O `bmad-testarch-atdd` gera testes com `test.skip()` e precisa de override ou substituto.
- **Testes protegidos:** testes de aceitação e seus fixtures têm hash registrado e não mudam na implementação.
- **Risco:** caminhos críticos do perfil definem o piso. O refinamento estima o risco e a fábrica o recalcula pelo diff a cada passagem no passo 5. Ele só sobe:
  - se virar médio ou alto, o passo 6 passa a valer;
  - se virar alto ou o diff revelar mudança de contrato, a story pausa para o tech lead aprovar design e ameaças (passo 2) antes de seguir;
  - se o diff tocar caminho crítico, o passo 8 passa a valer;
  - se virar alto ou o diff tocar superfície exposta, o passo 8A passa a valer;
  - se o diff revelar superfície exposta ou dado sensível sem cenário `@SEC`, a story volta ao refinamento.
- **Revisão:** cobre aderência ao Gherkin, design, segurança, observabilidade e checklist do pacote.
- **Qualquer commit** invalida os gates anteriores. Correção de código também invalida a revisão.
- **Stack:** novos gates `testar_aceitacao`, `mutacao` e `desempenho`, além dos de segurança do ADR 0009, com comandos no pacote (ADR 0004). O workflow não conhece ferramenta.

### 4. Teste mutante

**100% dos mutantes válidos mortos no código alterado, em stories de risco médio e alto.** Nenhum sobrevivente fica sem justificativa aprovada.

| Resultado | Tratamento |
|---|---|
| Morto | Passa |
| Sobrevivente ou sem cobertura | Bloqueia e volta para a escrita de teste |
| Timeout | Roda de novo; se continuar inconclusivo, pausa para uma pessoa retomar ou devolver |
| Suspeita de equivalente, com justificativa | Segue como pendência para a revisão (passo 7) |
| Código gerado | Fora do cálculo, por exclusão definida no perfil do SHA base |

- Na revisão, a suspeita só sai do cálculo com aceite do revisor independente e, em risco alto, também do tech lead. Suspeita recusada é sobrevivente: volta para a escrita de teste e conta no limite de mutação.
- A integração exige zero pendência, o que fecha os 100%.
- Quem implementa pode propor equivalência, mas não decide, não dispensa mutante nem altera exclusões.
- O revisor confere se os testes novos validam a regra de negócio, em vez de copiar a implementação.
- O gate bloqueia desde a adoção. A exceção é o pacote que declarar sua ferramenta como não validada: ali ele é informativo até a validação, não bloqueia os passos 6, 7 e 9, e o resultado da story mostra isso.

### 5. Limites de correção

A implementação inicial não conta. Cada volta ao passo 4 conta no tipo de falha que a causou e no total da story.

| Tipo de falha | Passos | Correções |
|---|---|---|
| Gates | 5 e 9, exceto achado de segurança | 2 |
| Mutação | 6, e suspeita recusada no 7 | 3 |
| Revisão | 7, exceto achado de segurança | 2 |
| Performance | 8 | 2 |
| Segurança | Achado de segurança em 5, 7, 8A ou 9 | 2 |
| **Total da story** | Todos | **8** |

- Vale o que acabar primeiro: o limite do tipo ou o total. Então a story pausa para uma pessoa.
- Se uma volta tiver mais de uma causa, conta uma vez, no tipo do primeiro passo que falhou.
- `retomar` concede uma correção do tipo esgotado e uma no total. Nenhuma decisão de limite dispensa gate (F2).
- Os valores são padrão e podem mudar no perfil, lido do SHA base. Substituem `politicas.limite_iteracoes` nos produtos que adotarem este pipeline.

### 6. Pré-requisitos de confiança

| Falha | Correção |
|---|---|
| F1 | Ler perfil e pacotes de um SHA base fixado no início da execução |
| F2 | Retirar `aprovar` como atalho. Exceção exige pendência própria, identidade verificada e justificativa, e não existe para achado de segurança bloqueante |
| F3 | Reexecutar os gates no commit final |
| F4 | Verificar a identidade de quem aprova fora do alcance do worker de IA |
| F5 | Resultado em área exclusiva de cada execução, inacessível às demais |
| F6 | Ambiente por lista de permissões e sandbox sem acesso ao Temporal nem a credenciais de aprovação |
| F7 | Corrigir os comandos e testar que reprovam com vulnerabilidade e com erro do scanner |

### 7. Adoção

| Onda | Entrega |
|---|---|
| 1 | Pré-requisitos F1 a F7 |
| 2 | Refinamento com cenários de abuso, testes de aceitação e TDD |
| 3 | Segurança, cálculo de risco, teste mutante, limites por tipo e ligação entre cenário e teste |
| 4 | Design por risco, performance e ataque automatizado |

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
- `docs/squad/README.md` precisa passar a ter o refinamento e o PM como aprovador.
