# ADR 0011 — Análise de issues, contexto em grafo, gate de ataque e operação

- **Status:** Aceito
- **Data:** 2026-12-30
- **Emenda:** ADR 0006 (nomes de contrato) e ADR 0009 (semântica do gate `ataque`)

## Contexto

Quatro capacidades faltavam à fábrica: estimar issues, dar à IA o mapa de dependências do código, atacar o que a story expôs (passo 8A do ADR 0009, até aqui só no papel) e cuidar da própria instalação. Todas criam nomes de contrato, e duas tocam a política de segurança.

## Opções consideradas

| Tema | Opção | Avaliação |
|---|---|---|
| Issues | Comentar direto, a cada issue nova | Rejeitada: texto de terceiros viraria publicação sem revisão, e exigiria webhook |
| Issues | **Por comando, com aprovação antes de comentar** | Escolhida |
| Grafo | Banco de grafos ou parser por linguagem | Rejeitada por ora: serviço novo, ou workflow que conhece linguagem |
| Grafo | **Imports lidos por expressão regular do pacote** | Escolhida: aproximado, mas suportar uma stack continua sendo editar um pacote |
| Ataque | Agente com acesso a shell e rede | Rejeitada: a resposta do alvo poderia comandar o agente |
| Ataque | **Agente somente leitura propõe; a fábrica dispara e confirma** | Escolhida |
| Operação | cron e scripts na máquina | Rejeitada: sem histórico, sem retentativa e fora do Temporal |
| Operação | **Workflow de longa duração com fila própria** | Escolhida |

## Decisão

1. **Workflows novos:** `AnaliseIssueWorkflow` (`issue-<projeto>-<n>`) e `OperacaoWorkflow` (`operacao`, um por namespace).
2. **Fila nova:** `chronos-ops`, com Docker e sem CLI de IA.
3. **Activities novas**
   - nas filas de IA: `GerarGrafo`, `LerIssue`, `RedigirAnaliseIssue`, `ComentarIssue`, `PrepararAtaque`, `VarrerAlvos`, `DispararRequisicoes` e `DerrubarAmbiente`;
   - em `chronos-ops`: `FazerBackup`, `ColetarLogs` e `RegistrarDiagnostico`.
4. **`ExecutarSkill` ganha `soLeitura`:** sem escrita, para prompts com conteúdo de terceiros. Só Claude e Codex; o Gemini é recusado.
5. **Gate `ataque`:** roda entre a revisão e a integração, na CLI da revisão, quando a story altera uma superfície do bloco `ataque` do perfil. Perfil, pacotes e comandos vêm do commit base. Alvos só em loopback.
   - Achado do agente só bloqueia depois que a fábrica o reproduz. Achado da varredura bloqueia direto. Sem reprodução, vira trabalho adiado.
   - `aprovar` nunca pula o ataque nem vale com vulnerabilidade confirmada aberta.
   - Ataque que não termina pausa, sem gastar correção.
6. **`StoryWorkflow` muda** sob `GetVersion("contexto-grafo")` e `GetVersion("gate-ataque")`.
7. **`OperacaoWorkflow` não publica `Etapa`.** É a exceção à regra dos search attributes: não é uma entrega e ficaria para sempre no quadro. A etapa `operacao` existe só na query `estado`.
8. **O painel mostra o que espera uma pessoa e o resultado da operação**, lidos da query `estado`. Ele não decide: a decisão continua na CLI (falha F4), e o painel só atende em endereço local.
   - Mudança de 2026-12-30: a primeira versão avisava no Telegram, com as activities `NotificarPendencias` e `Avisar`. O responsável pelo projeto as retirou antes do primeiro uso, e os nomes não devem ser reaproveitados.

## Consequências

- O ataque chega antes das correções F1 a F7, que o ADR 0008 previa primeiro. Enquanto elas estiverem abertas, ele reduz risco, mas não é garantia: quem implementa ainda roda na mesma máquina.
- O comando `subir` é o do commit base, mas os arquivos que ele usa (o compose, por exemplo) são os da story.
- A fábrica limita os destinos das requisições do agente. A rede do ambiente e a do comando de varredura ficam por conta do produto.
- Produto sem o bloco `ataque` segue como antes. Nenhum pacote traz ferramenta de DAST: a escolha e a versão ficam para outra decisão.
- O backup cobre o banco do Temporal local, na mesma máquina. Não substitui o plano de produção do ADR 0007.
