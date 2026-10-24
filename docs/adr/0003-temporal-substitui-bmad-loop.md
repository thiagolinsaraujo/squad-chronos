# ADR 0003 — Temporal substitui o bmad-loop na orquestração do desenvolvimento

- **Status:** Aceito
- **Data:** 2026-10-23

## Contexto

O BMAD traz o módulo **bmad-loop**, que orquestra o ciclo dev → review → escalonamento por story. Queremos também escolher qual IA-CLI (Claude Code, Codex, Gemini) executa cada tarefa, ter histórico durável das execuções, retentativas controladas e pausas para aprovação humana. Esses requisitos coincidem com o que o Temporal oferece (ADR 0001).

## Decisão

O **Temporal é o orquestrador do fluxo de desenvolvimento**. O bmad-loop não será configurado (`bmad-loop-setup` não deve ser executado).

- Cada tarefa do fluxo é uma **activity** que executa uma IA-CLI em modo não interativo, rodando um skill BMAD:
  - implementação de story → `bmad-build-auto` (uma iteração não assistida; grava o status final no frontmatter da story e em `## Auto Run Result`);
  - revisão → `bmad-code-review`;
  - demais etapas (arquitetura, stories, sprint) → skills correspondentes.
- **Roteamento por task queue, um worker por CLI:**

  | Task queue | CLI | Comando base |
  |---|---|---|
  | `ia-claude` | Claude Code | `claude -p "<prompt>" --output-format json` |
  | `ia-codex` | Codex | `codex exec "<prompt>" --json` |
  | `ia-gemini` | Gemini CLI | `gemini -p "<prompt>"` |

  O workflow decide a fila de cada passo a partir de uma tabela de roteamento (entrada do workflow ou configuração), que pode ser alterada em execução via signal.
- **Isolamento:** cada activity trabalha num **git worktree/branch** próprio, criado por uma activity de preparação e integrado (merge/PR) por outra.
- **Resultado:** a activity lê o status gravado pelo skill BMAD (frontmatter da story) e o devolve ao workflow; a saída JSON da CLI é usada como complemento.
- **Humano no circuito:** escalonamentos que o bmad-loop resolveria com `bmad-loop-resolve` viram pausas do workflow aguardando **signal/update** de aprovação.

## Consequências

- Precisamos construir o que o bmad-loop já entregava: seleção da próxima story, ciclo dev ↔ review, triagem de trabalho adiado e escalonamento.
- Activities de IA não são idempotentes: retentativas limitadas (`maximumAttempts` baixo), heartbeat enquanto o processo roda e `StartToCloseTimeout` longo (dezenas de minutos).
- Credenciais de cada CLI ficam apenas no worker da respectiva fila.
- **Risco a validar:** o `bmad-build-auto` exige subagentes (sem eles, encerra com status `blocked`). Confirmar suporte em Codex e Gemini antes de roteá-los para implementação; até lá, implementação vai para `ia-claude`.
- O módulo bmad-loop foi desinstalado do projeto.
