# Epic 1 Context: Fábrica confiável

<!-- Compiled from planning artifacts. Edit freely. Regenerate with compile-epic-context if planning docs change. -->

## Goal

Fazer "verde" significar "verificado". A IA que implementa, um perfil incompleto ou um scanner quebrado não podem produzir aprovação. É pré-requisito das ondas de BDD, mutação e segurança. Não há PRD nem arquitetura em planning-artifacts: as decisões vêm dos ADRs 0006, 0008 e 0009.

## Stories

- Story 1.1: Gate .NET que falha fechado
- Story 1.2: Limite de severidade em Gradle e Android
- Story 1.3: Auditoria completa em Node e frontend
- Story 1.4: Scanner real em Flutter, React Native e Expo
- Story 1.5: Prova de reprovação em todos os pacotes
- Story 1.6: Nenhuma aprovação com zero gates
- Story 1.7: Todo arquivo alterado é verificado
- Story 1.8: Regras dos gates lidas de um SHA fixo
- Story 1.9: Aprovar não pula gate nem revisão
- Story 1.10: Integrar o commit exato que foi verificado
- Story 1.11: Ambiente mínimo para cada processo
- Story 1.12: Git do worker não executa código do produto
- Story 1.13: Sandbox para IA e gates
- Story 1.14: Base que a IA não consegue mover
- Story 1.15: Resultado exclusivo de cada execução
- Story 1.16: Revisor com instruções confiáveis
- Story 1.17: Decisão com identidade verificada
- Story 1.18: Teste adversarial da onda

## Requirements & Constraints

- A IA não altera comandos, escopo nem base do que a verifica.
- Nenhuma decisão humana pula gate ou revisão; achado de segurança bloqueante não tem exceção.
- Só é integrado o commit exato que passou nos gates.
- Vereditos e decisões não são forjáveis; código não confiável não alcança segredos nem o Temporal.
- Scanner com erro, ausente ou sem resultado reprova.
- Cada cenário de ataque tem teste que falha antes da correção.
- O Gherkin aprovado não muda: alteração exige nova aprovação do PM.
- A onda não é implementada pela própria fábrica; cada diff tem revisão humana.

## Technical Decisions

- Workers em Go: workflows determinísticos, efeitos só em activities idempotentes.
- Funções de domínio são puras, sem I/O e sem iterar mapas.
- Mudança de workflow exige GetVersion e replay.
- Nomes e payloads do contrato só mudam com emenda ao ADR 0006.
- Texto de usuário vive nos três catálogos de idioma; o estado dos workflows guarda códigos.
- Nenhum workflow decide por linguagem: comandos vêm do perfil e do pacote.
- Isolamento por container efêmero com clone próprio; identidade de decisão pelo provedor Git.

## Cross-Story Dependencies

- O plano fechado de gates (1.6) precede escopo real (1.7) e regras por SHA fixo (1.8).
- Commit final (1.10) depende de 1.7 a 1.9.
- Isolamento (1.13) precede base confiável, resultado exclusivo, revisor confiável e identidade.
- O teste adversarial (1.18) encerra a onda.
