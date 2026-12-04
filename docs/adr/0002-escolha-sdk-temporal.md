# ADR 0002 — Escolha do SDK Temporal

- **Status:** Aceito
- **Data:** 2026-11-14 (proposto em 2026-10-23)

## Contexto

O projeto foi estruturado de forma agnóstica de linguagem. Os SDKs suportados são Go, Java, TypeScript e Python, e o Temporal permite workers de linguagens diferentes no mesmo namespace.

Desde a proposta, três decisões mudaram o cenário:

- **ADR 0003:** as activities da fábrica executam CLIs de IA como processos externos, com heartbeat e timeouts longos. O SDK não precisa de integração com nenhum ecossistema específico.
- **ADR 0004:** a activity `DetectarEcossistema` repete a detecção de pacotes de ecossistema.
- **ADR 0005:** o instalador `chronos` foi escrito em Go, e a detecção já está implementada e testada em `comum/ecossistema`.

## Opções

| Critério | Go | Java / Spring | TypeScript | Python |
|---|---|---|---|---|
| Maturidade do SDK | Alta (SDK de referência) | Alta | Alta | Alta |
| Determinismo | Disciplina manual | Disciplina manual | Sandbox isola o workflow | Sandbox isola o workflow |
| Footprint do worker | Baixo (binário único) | Alto (JVM) | Médio | Médio |
| Reuso na fábrica | Instalador, detecção, i18n e perfil já em Go | Nenhum | Nenhum | Nenhum |
| Empacotamento por ambiente (Linux, macOS para iOS) | Compilação cruzada | JVM por ambiente | Node por ambiente | Python por ambiente |

## Decisão

**Go (`go.temporal.io/sdk`) é o SDK de todos os workers da fábrica.**

- **Workers:** cada um fica em `workers/<nome>/`, com o layout da seção 5 do `docs/temporal/guia-temporal.md`.
- **Código compartilhado com o instalador:** detecção de ecossistema, validação de perfil e catálogos de mensagem. Sai de `installer/internal/` para um módulo comum quando o primeiro worker precisar dele, para não haver duas implementações.
- **Determinismo:** como Go não tem sandbox, ele é garantido por quatro práticas obrigatórias:
  - só as APIs do SDK para tempo, aleatoriedade, concorrência e timers (`workflow.Now`, `workflow.SideEffect`, `workflow.Go`, `workflow.NewTimer`);
  - o analisador estático `workflowcheck` (`go.temporal.io/sdk/contrib/tools/workflowcheck`) no CI e no gate `lint` dos workers;
  - teste de replay (`worker.NewWorkflowReplayer`) com histórico exportado a cada mudança de workflow;
  - teste unitário com `testsuite.WorkflowTestSuite` e activities mockadas.
- **Contratos entre linguagens:** nomes de workflows, activities, signals e search attributes continuam valendo, mesmo com um SDK só. Um worker em outra linguagem no futuro exige ADR específico.

## Consequências

- A fábrica inteira (instalador e workers) usa uma toolchain só: Go 1.22+.
- A detecção do ADR 0004 vira activity sem reescrita.
- Os workers são binários únicos, simples de empacotar em imagens por ambiente (`ia-claude`, `ia-codex`, `ia-gemini` e, quando houver, `ia-claude-macos`).
- Revisões de código de workflow precisam checar o determinismo com rigor. O `bmad-code-review` e o `bmad-build` já recebem essa regra pelos overrides em `_bmad/custom/`.
- Os produtos construídos pela fábrica seguem livres em qualquer ecossistema (ADR 0004). Esta decisão vale só para os workers da fábrica.
