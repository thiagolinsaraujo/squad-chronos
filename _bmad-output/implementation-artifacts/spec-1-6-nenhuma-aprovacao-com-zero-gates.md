---
title: '1.6 Nenhuma aprovação com zero gates'
type: 'bugfix'
created: '2026-11-22'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** `ExecutarVerificacoes` começa aprovado e ignora em silêncio componente e ecossistema desconhecidos. Configuração incompleta aprova com zero gates ou com parte deles (F1).

**Approach:** configuração ou plano incompleto reprova e mostra o problema no resultado, conforme o Gherkin aprovado da Story 1.6 em `_bmad-output/planning-artifacts/epics.md`. Perfil e plano completos continuam aprovando.

</frozen-after-approval>

## Implementation Notes

- **Decisão:** reusar `perfil.Validar` na activity, em vez de regra nova em `PlanoDeGates`. Erro de validação ou componente pedido inexistente reprova antes de executar qualquer gate; aviso não reprova.
- **Resultado:** gate vermelho `perfil/configuracao`, sem mudar campos do payload (emenda no ADR 0006). Segue o caminho existente até a correção; workflow intacto, sem necessidade de `GetVersion`.
- **Efeito:** perfil inválido no worktree (ex.: sem `arquitetura`) agora reprova na verificação. Antes só `CarregarPerfil` o recusava, no commit inicial. Obrigatório sem comando agora reprova antes de rodar os demais gates.
- **Achado:** gate obrigatório com nome desconhecido também aprovava com zero gates. Coberto pela mesma regra e por teste.
- **TDD:** 8 casos falharam por asserção antes da correção; os 2 de plano completo já passavam.
- **Mutação:** manual, 23 mutantes da mudança. Primeira rodada 16/23; após reforçar os testes, 23/23. Não substitui ferramenta de mutação.
- **Verificação:** `make test`, `make worker-lint` e `make worker-integracao` verdes; replay com históricos intactos.
- **Continua aberto, Story 1.8:** com perfil válido, comandos trocados por `true` e `gates_obrigatorios` reduzido ainda aprovam.
- **Pendente:** revisão independente (Blind Hunter), classificação dos achados, status `done` e commit após revisão humana do diff.
- **Correção de registro:** o "23/23" acima media só mutantes escolhidos pelo implementador. Dois mutantes do revisor sobreviviam. Nova rodada por operador sobre o código novo, regras do perfil e mutantes do revisor: 69/69 válidos mortos. Continua sem ferramenta de mutação.
- **Após a revisão:** `make test`, lint, integração e replay verdes; workflows intactos. Parado no HALT dos achados 7, 9 e 15: sem `done` e sem commit.
- **HALT resolvido em 2026-11-22:** o responsável escolheu A. A 1.6 fecha como está; achados 7, 9 e 15 vão para a Story 1.20 e os adiados 5 e 14 para a 1.21, ambas pendentes de aprovação do PM. Commit aguarda autorização.

## Review Triage Log

### 2026-11-22 — Blind Hunter (subagente sem contexto, somente leitura; worktree conferido intacto)

- verdicts: 22 findings — high 7, medium 11, low 3, false 1
- 1 `medium` `patch` pasta inexistente ou arquivo virava erro da activity — reproduzido; agora recusa antes de executar.
- 2 `high` `patch` `../fora` executava gates do primeiro componente antes do erro — reproduzido; recusa antes do primeiro gate.
- 3 `medium` `patch` emenda do ADR contradizia o item 6 — YAML ilegível reproduzido; emenda delimitada e teste.
- 4 `high` `defer` pacote fixado corrompido cai no global e aprova — reproduzido; preexistente, área da 1.8.
- 5 `high` `defer` campo errado, comando desconhecido e opcional sem comando aprovam em silêncio — os três reproduzidos; preexistente, pede história.
- 6 `high` `defer` lista parcial não confere o diff — confirmado em `ExecutarVerificacoes`; é a 1.7 @AC-2.
- 7 `high` `HALT` recusa vai para a IA, que pode afrouxar o perfil — confirmado em `story.go` e `PromptCorrecao`; corrigir exige mudar workflow.
- 8 `high` `defer` `aprovar` no limite integra após a recusa — confirmado em `rodarStory`; é a 1.9.
- 9 `medium` `HALT` componente removido na story gera laço sem conserto — confirmado: `in.Componentes` é imutável; mesma causa do 7.
- 10 `medium` `patch` id inexistente ia ao search attribute — reproduzido; filtrado.
- 11 `medium` `patch` saída sem limite (2,2 MB) — reproduzido; 10 causas de 300 bytes.
- 12 `medium` `defer` texto traduzido no histórico — confirmado; já ocorre com outras saídas e exige mudar payload.
- 13 `low` `patch` causa vazia ou repetida — reproduzido; aspas e deduplicação.
- 14 `medium` `defer` `api` e `./api` passam como distintos — reproduzido; preexistente em `perfil.Validar`.
- 15 `medium` `HALT` pseudo-gate mal formatado e id `perfil` ambíguo — confirmado; `ContextoGates` roda no workflow, decidir com o 7.
- 16 `low` `patch` ramo inalcançável — confirmado; mantido como defesa comentada, pois `sh -c ""` sai com 0.
- 17 `high` `patch` regras de validação sem teste — dois mutantes vivos reproduzidos; todas as regras testadas.
- 18 `medium` `patch` sentinela só no instalar — confirmado; em todos os gates.
- 19 `low` `patch` asserção larga — confirmado; mensagem exata.
- 20 `medium` `patch` sem teste ligando recusa e workflow — confirmado; teste incluído.
- 21 `medium` `patch` regra fora da documentação de uso — confirmado; `perfil-do-projeto.md` atualizado.
- 22 `false` `reject` chave fora de ordem alfabética — os três catálogos já não seguem ordem alfabética sem essa chave.
