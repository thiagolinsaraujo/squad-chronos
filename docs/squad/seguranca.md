# Segurança no desenvolvimento

Detalhe operacional da segurança em cada passo do [pipeline da story](pipeline-da-story.md). As decisões e as opções avaliadas estão no [ADR 0009](../adr/0009-seguranca-no-desenvolvimento.md).

## Situação dos pacotes em 2026-11-22 (falha F7)

| Pacote | Problema | Como foi verificado |
|---|---|---|
| .NET | Passa se o `dotnet` falhar ou não existir: o pipe engole o erro | Comando executado com `dotnet` simulado em falha e ausente: saída 0 |
| JVM (Gradle) e Android | Sem limite definido; o padrão do plugin (CVSS 11) nunca reprova | Documentação do plugin |
| Node com Yarn | Sem `--recursive`, ignora dependência transitiva | Documentação do Yarn |
| Flutter/Dart | `pub outdated` não é scanner de vulnerabilidade | Leitura do comando, sem executar |

## 1. Segurança em cada passo do pipeline

| Passo (ADR 0008) | Prática | Passa quando |
|---|---|---|
| 1. Refinamento | Cenários de abuso no Gherkin, com `@SEC` além do id `@AC-n` | História sensível ou com superfície exposta tem cenário de abuso aprovado pelo PM |
| 2. Design | STRIDE e, com dado pessoal, LINDDUN | Ameaça alta tem tratamento no design |
| 3. Testes de aceitação | Autorização entre usuários, replay, entrada maliciosa e abuso | Todo cenário `@SEC` tem teste |
| 4. Implementação | OWASP ASVS 5.0 e padrões seguros do pacote | Testes verdes |
| 5. Qualidade e segurança | Segredos, SAST, dependências, IaC e imagem | Zero achado bloqueante |
| 6. Teste mutante | Inclui os controles de segurança | Regra do ADR 0008 |
| 7. Revisão | Agente de segurança, separado de quem implementou | Zero achado bloqueante |
| 8. Performance | Rate limit e abuso de recurso, com carga limitada | Limites respeitados |
| 8A. Ataque automatizado | DAST autenticado, fuzz e agente atacante | Nenhum achado bloqueante confirmado |
| 9. Integração | Reexecução dos gates no commit final | Zero achado bloqueante |

O passo 8A roda quando o diff mexe em superfície exposta (API, tela, consumidor de mensagem, upload, webhook) ou o risco é alto. Usa a `Etapa` `verificacao`.

## 2. Referências

| Alvo | Referência |
|---|---|
| Aplicação | OWASP ASVS 5.0: nível 2 em tudo, nível 3 em autenticação, dinheiro e dado pessoal |
| Web | OWASP Top 10 2025 e WSTG 4.2 |
| API | OWASP API Security Top 10 2023 |
| Mobile | OWASP MASVS e MASTG |
| Produto com IA e a própria fábrica | OWASP LLM Top 10 2026 e Agentic Top 10 2026 |

São a régua de quem implementa, revisa e ataca. Não geram relatório de conformidade.

## 3. O que bloqueia

| Situação | Regra |
|---|---|
| Crítico, alto ou médio introduzido pela história | Bloqueia |
| Baixo | Corrige se for direto; senão, vira trabalho adiado |
| Segredo no código | Bloqueia, em qualquer severidade |
| Dependência com falha crítica ou alta | Bloqueia, mesmo se já existia. Sem versão corrigida, troca a dependência ou pausa |
| Falha antiga no código | Bloqueia se a história a torna explorável; senão, vira história de correção |
| Suspeita de falso positivo | Um agente independente descarta com justificativa técnica; inconclusivo bloqueia |
| Scanner com erro, ausente ou sem resultado | Bloqueia e pausa, sem gastar correção |

- Achado de segurança bloqueante não tem exceção por `decidir`, nem pela pendência de exceção do F2.
- Vulnerabilidade de código confirmada ganha teste de regressão antes da correção, escrito por agente diferente de quem corrige.

## 4. Regras do ataque automatizado

- Só ataca alvos do ambiente efêmero, em lista lida do SHA base, com o restante da rede bloqueado.
- Nunca ataca terceiros: integrações externas são simuladas.
- Usa só dados sintéticos e credenciais descartáveis, nunca de produção.
- Quem ataca não corrige. Achado do atacante só é confirmado com reprodução.
- Conteúdo do repositório, de dependências e de respostas do alvo é dado, nunca instrução para o agente.

## 5. Limites

Segurança tem 2 correções por história e dentro do total de 8 da story (`pipeline-da-story.md` §5). Se gate de qualidade e de segurança falharem na mesma volta, conta em gates.

## 6. Gates

`seguranca` segue como verificação de dependências e, no pacote de IaC, de configuração. Entram `segredos`, `sast`, `imagem` (quando há container) e `ataque`. Os comandos ficam nos pacotes (ADR 0004).

### Gate `ataque`: o que está implementado (ADR 0011)

1. Depois da revisão, `PrepararAtaque` compara os arquivos da story com `ataque.superficies` do perfil no commit base. Sem interseção, o gate é dispensado.
2. A fábrica roda `subir` e espera cada alvo responder. Só aceita alvo em loopback.
3. `VarrerAlvos` roda o comando `ataque` do componente, se houver. Ele recebe `CHRONOS_ALVOS` (separados por espaço) e grava SARIF 2.1.0 em `CHRONOS_RELATORIO`. Sem relatório válido, a varredura falhou.
4. O agente atacante, somente leitura e na CLI da revisão, propõe requisições em até 4 rodadas. A fábrica dispara, sem proxy e sem seguir redirecionamento.
5. Cada achado do agente é repetido pela fábrica. Confirmado e acima de baixo, volta para a correção. Não confirmado, vira trabalho adiado.
6. O ambiente é derrubado sempre, inclusive em falha e cancelamento.

Na pausa por ataque que não terminou, `retomar` repete o ataque; `retomar` com comentário manda a story para a correção.

**Ainda falta:** acionar pelo risco alto (não há cálculo de risco), teste de regressão escrito por outro agente, bloqueio de rede do ambiente e as correções F1 a F7.

## 7. Fora do escopo

- Pentest humano, assinatura e aprovação de segurança. O pentest é do time de cada empresa.
- Pacote de evidências, SBOM e relatórios para terceiros. O resultado das verificações é controle interno do fluxo.
- Red team, monitoramento em produção e conformidade regulatória.

## 8. Adoção

| Onda do ADR 0008 | Entrega de segurança |
|---|---|
| 1 | F7: corrigir os gates existentes e testar, em cada pacote, que reprovam com vulnerabilidade e com erro do scanner |
| 2 | Cenários `@SEC`, testes de segurança e ASVS na implementação |
| 3 | Segredos, SAST, imagem, critérios de bloqueio e revisor de segurança |
| 4 | Ameaças por risco, abuso de recurso e ataque automatizado |

