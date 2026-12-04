# Revisão criteriosa: sessão de 2026-12-02 e 2026-12-03

- **Escopo:** branch `metricas/painel`, de `97bcb0a` a `0167de9`. Inclui a story 1.6, a reorganização dos ADRs (ADR 0010), as métricas do painel 1/6 a 6/6, o Epic 2 e o README da squad. A apresentação publicada (13 slides) também foi revisada.
- **Código** (diff de 200 KB): lentes adversarial, edge-case-hunter e verification-gap.
- **Documentação** (diff de 107 KB, mais o deck): lentes adversarial, edge-case-hunter, structure e prose. A prose rodou sobre os achados da structure.
- **Formato:** uma linha por achado, sem ranking (regra do `bmad-review`). Verifiquei no código os achados marcados com **[verificado]**. **[falso]** e **[impreciso]** marcam afirmações que não se confirmaram.

## Sinais cruzados (mais de uma lente apontou)

| Tema | Lentes |
|---|---|
| `medirIA` descarta o resultado reaproveitado e subconta execuções e custo reais | adversarial, edge-case e verification-gap (código) |
| O divisor de `q_iteracoes` inclui story cancelada (devolvida) sem iterações no numerador | as três lentes de código |
| O padrão `127.0.0.1:8236` não é coletado no Linux; o comentário do compose diz o contrário | as três lentes de código, mais a adversarial de docs |
| O consumo das tentativas que falham (`FalhaDaCLI`) se perde | adversarial (código e docs) |
| Cauda única de stdout+stderr: o JSON de consumo pode sair da cauda ou ser trocado | adversarial e edge-case (código e docs) |
| `chronos_espera_humana` tem três definições diferentes entre ADR, código e documentação | adversarial e edge-case de docs, prose |
| O push do ramo acontece antes dos gates, e a promessa da story 2.1 não se cumpre | adversarial e edge-case de docs |
| O ADR 0010 diz "nenhuma decisão mudou", mas o ADR 0008 ganhou regras novas | adversarial e edge-case de docs |
| Contrato e política saíram do ADR para documentos que "mudam sem ADR" | adversarial e edge-case de docs |
| O selo das abas só atualiza com a aba aberta | adversarial de código (já estava em deferred-work) |
| Lacunas do Epic 2 (2.2 contra seguranca.md, 2.3 sem ACs de erro, 2.4 não determinístico, dependências do Epic 1) | adversarial e edge-case de docs |
| Divergências do deck (Murat, John, Etapa do passo 7, efeito externo) | adversarial de docs, edge-case de docs, structure |

## Código

### adversarial
1. **[verificado]** `metricas.go:110` / `skill.go:36`: o resultado reaproveitado vem de uma tentativa que rodou a CLI e não voltou ao workflow, e `medirIA` o descarta. Correção: guardar consumo e duração no arquivo de resultado e contar normalmente. Consequência: as execuções mais caras somem de custo, tokens e execuções.
2. `skill.go` (`FalhaDaCLI`): o consumo das tentativas que falham é descartado. Correção: levar `LerConsumo` nos details do `ApplicationError`. Consequência: custo invisível em loops de retentativa.
3. **[verificado]** `painel/prometheus.go:289` `q_iteracoes`: o divisor conta stories canceladas, e o numerador não. Correção: um contador dedicado, ou medir iterações também no cancelamento. Consequência: média subestimada.
4. **[verificado]** `q_gates_falhos` usa `status!="ok"` e conta os gates `pulado` depois de uma falha. Correção: `status="falhou"`. Consequência: uma falha vira N, e o alerta acende sem motivo.
5. `main.go:161`: se outro worker ocupa a 8236, o worker de orquestração (o único que emite `chronos_*`) roda sem métricas, e `w_workers` continua 1. Correção: falhar no início com `--orquestracao`, ou usar portas por papel. Consequência: abas vazias sem erro; com `--demo`, aparecem exemplos.
6. **[verificado]** Compose, linha 107 e padrão `127.0.0.1`: no Linux, `host-gateway` é o IP da bridge e o alvo fica down. Correção: corrigir o comentário, sugerir o IP da bridge no install ou guia, e conferir no `doctor`.
7. `sprint.go` (continue-as-new): a transição fica falsa e o lead time cobre só o último segmento. Já estava em deferred-work.
8. `metricas.go` (comentário do topo): uma workflow task que falha depois de emitir é reexecutada fora do replay, e a métrica conta em dobro. Correção: documentar como "pelo menos uma vez".
9. `rotulosFabrica`: `componente` e `gate` vêm de um YAML que a IA pode editar, sem normalização, com cardinalidade sem limite e identificando o produto. Correção: aplicar a regra de `ModeloDeRotulo` e um teto de séries.
10. `contrato.go:459`: o componente sintético `perfil` colide com um componente real de mesmo nome, e a recusa de configuração conta como gate falho e primeira passada vermelha. Correção: um id reservado e status próprio.
11. Séries da fábrica com eventos raros e janela `{taxa}` curta: `histogram_quantile` e as razões dão vazio ou NaN. Correção: janela maior ou contagem por passo.
12. `painel.js:815`: o selo só é calculado na aba ativa e congela. Correção: um pedido leve dos stats de alerta.
13. `Registro.obter`: um conflito de tipo descarta a família em silêncio. Correção: contar o descarte e testar que os nomes são únicos.
14. `consumo.go`: a cauda mistura stdout e stderr, e a última ocorrência da chave vence. Correção: separar o stdout e somar o Codex em streaming.

### edge-case-hunter
1. **[verificado]** Linux: o worker só escuta em loopback, e o alvo fica `up=0` (mesmo tema do adversarial 6).
2. `metricas/prometheus.go:59-77`: a série nasce já com o primeiro incremento, e `increase()`/`rate()` descartam esse primeiro evento. Correção: pré-criar com 0, ou expor 0 antes. Consequência: subcontagem forte em métricas de eventos raros.
3. `q_iteracoes` com cancelamento (mesmo tema do adversarial 3).
4. Reaproveitado sem consumo (mesmo tema do adversarial 1).
5. Workflow task reexecutada: contagem dupla (mesmo tema do adversarial 8).
6. `painel.js:71` `traduzirRotulo`: um rótulo igual a uma chave do protótipo (`constructor`) mostra uma função. Correção: `Object.hasOwn`.
7. `painel.js:29`: a unidade `s` mostra "172.800 s" para dias. Correção: formatar em h e d e usar marcas redondas.
8. **[verificado]** `atividades.go:86` `dentro()` é só léxico, então um link simbólico para fora do worktree passa. A story 1.6 diz que recusa caminho fora do worktree. Correção: `filepath.EvalSymlinks` e comparação de prefixo.

### verification-gap
1. O contrato entre o worker (nomes `chronos_*`, valores de rótulo) e o PromQL do painel não tem teste: são módulos separados e as strings são repetidas à mão. Correção: um teste no painel que leia `domain/metricas.go` e `contrato.go`.
2. Nenhum teste prova que o registro servido em `/metrics` é o mesmo passado ao `client.Dial`. Já estava em deferred-work.
3. Não há teste de cancelamento durante `aguardar` (`medirEspera` no ramo `ctx.Err`).
4. Não há teste de cancelamento durante `ExecutarSkill` (`medirIA`). Já estava em deferred-work.
5. Divisor de `q_iteracoes` contra cancelamento (mesmo tema do adversarial 3).
6. Coleta no Linux (mesmo tema do adversarial 6).
7. O resultado reaproveitado deveria contar, e `TestMetricasResultadoReaproveitadoNaoConta` fixa o comportamento errado (mesmo tema do adversarial 1).

## Documentação e apresentação

### adversarial
1. **[verificado]** Story 2.1: `PublicarRamo` (story.go:173) faz push antes dos gates (linha 211), então o segredo chega ao remoto mesmo com o gate vermelho. Correção: mudar o "So that", ou incluir a mudança de workflow (gate antes do push, varredura de todos os commits).
2. Deck, slides de pilares e gates: apresentam "verde = verificado" sem citar que F1 a F7 continuam abertas. Correção: uma linha de limites.
3. O slide de próximos passos omite o Epic 1, que é pré-requisito do Epic 2.
4. Slide de gates, "Efeito externo nunca roda sozinho": o push e o PR rodam sozinhos, e as CLIs rodam em modo yolo com a F6 aberta.
5. O ADR 0010 diz "sem mudar decisão", mas o ADR 0008 ganhou regras (story técnica nova começa vermelha, teste de aceitação errado, teste executado). Eram edições pendentes do usuário, commitadas junto. Correção: registrar como emenda e corrigir o item 5 do ADR 0010.
6. ADRs 0006 (67 linhas) e 0008 (71 linhas) acima da referência de 60 linhas.
7. Payloads e semântica de `decidir`, `alterarRoteamento` e `estado` saíram do ADR 0006, contra o item 1 do ADR 0010.
8. `chronos_espera_humana`: três definições diferentes.
9. O item 3 do ADR 0009 perdeu regras de bloqueio (scanner ausente, dependência já existente, falha antiga explorável, falso positivo, F2).
10. Story 2.2 AC-2 ("trabalho adiado") contra seguranca.md ("história de correção"); falta AC para achado antigo que a story torna explorável.
11. Story 2.3 sem ACs para scanner com erro, vulnerabilidade já existente no branch base e dependência sem versão corrigida.
12. Stories 2.1 a 2.3: os gates não chegam aos produtos existentes, porque os pacotes são copiados no onboarding.
13. Story 2.5: o "lead time" da story não é o lead time de mudança do DORA; faltam a retenção do Prometheus e o reinício do worker.
14. Story 2.4: sem repetições, tolerância, orçamento nem credencial do CI; o AC-3 depende da F6.
15. O Epic 2 declara depender da F1, mas as stories não listam essas dependências.
16. `status: partially-approved` não é um status reconhecido; as stories 2.x estão fora do mapa de FRs.
17. `fluxo.md`: a introdução contradiz o diagrama, e a data da situação está desatualizada.
18. Deck, passo 07 do slide de movimento: Etapa `implementacao`, mas o contrato define `testes-aceitacao`; falta o passo de refinamento.
19. Murat aparece na implementação atual, mas nenhum workflow o invoca.
20. John: "Só a plataforma" no deck, "Não" no README.
21. READMEs contraditórios sobre `0.0.0.0` e a bridge.
22. `pipeline-da-story.md` diz "deste ADR"; `seguranca.md` diz "sobe de 6 para 8"; falta regra de desempate no passo 5.
23. **[impreciso]** ADR 0010 e o override do `bmad-architecture`: o override **não** manda gerar ADR (conferido em `perfil.go`), ele só não restringe. A parte de que falta a story é verdadeira.

### edge-case-hunter
- **Stories 1.19 a 1.21** (edições pendentes do usuário, commitadas junto):
  - 1.19 não define a lista de gates "de teste", não trata componente legitimamente sem teste, trata contagem ilegível como falha do código (deveria ser erro de ferramenta) e não cobre monorepo com um módulo sem teste.
  - 1.20 não diz onde vale a correção do perfil diante do SHA fixo, não cobre perfil apagado pela IA nem recusa na reverificação da integração.
  - 1.21 não cobre chave YAML duplicada, caminhos aninhados, caixa diferente ou `../`, caminho planejado inexistente nem perfil antigo com campo desconhecido.
- **Story 2.1:** push antes do gate; segredo commitado e removido depois; segredo já existente no branch base; allowlist editável pela IA; `aprovar` diante de scanner com erro.
- **Story 2.2:** ecossistema sem regras Semgrep (zero arquivos analisados); achado antigo que muda de linha (usar impressão digital); achado antigo tornado explorável; divergência com seguranca.md; achado baixo ("corrige se for direto" não é decidível).
- **Story 2.3:** sem versão corrigida; severidade média ou desconhecida (o OSV reprova tudo por padrão); sem lockfile; rede bloqueada pela sandbox.
- **Story 2.4:** não determinismo; primeira execução sem pontuação anterior; runner com erro; mudança sem diff (versão do BMAD, da CLI ou do modelo).
- **Story 2.5:** integração por PR conta ao abrir, não no merge; p95 acima de 30 dias; janela maior que a retenção; `--demo` com DORA fictício.
- **Epic 2:** dependências inconsistentes entre o épico e as stories.
- **Contratos:** `espera_humana` ambígua; cancelamento e terminate pelo Temporal fora de `encerrar`; cauda de 16 KB no Codex; stderr misturado; sufixo `[1m]` sem `canonicalModel`; `CHRONOS_METRICAS` vazia ou ausente.
- **`fluxo.md`:** S2 manda story sem aprovação ao refinamento, mas a regra diz pendência; V5 não tem saída de rejeição; N2 pode entrar em laço de reverificação.
- **`pipeline-da-story.md` §5:** `retomar` com o total esgotado e nenhum tipo esgotado.
- **README e deck:** "todo efeito externo precisa de pessoa", mas push e PR não precisam.
- **Deck:** passo 7 com a Etapa errada.
- **Deleções** (o que saiu do ADR):
  - ADR 0008: as três condições de validade da aprovação (deleção, confiança média).
  - ADR 0009: regras de bloqueio (deleção, confiança média).
  - ADR 0008: os valores dos limites por tipo (deleção, confiança média).
  - ADR 0006: o caso "no subagents" (deleção, confiança baixa).
- **Afirmações:**
  - ADR 0010: "nenhuma decisão mudou" (afirmação, confiança média).
  - `fluxo.md`: "limite único de 2 iterações", quando o limite é configurável no perfil (afirmação, confiança baixa).

### structure (26 recomendações)
- **ADR 0006:** condensar as duas emendas de 2026-12-02 e cortar a 2ª frase do último item de Consequências; a seção "Opções" falta (QUESTION).
- **README da squad:**
  - o ponteiro da lista de métricas deveria ir para o ADR 0006;
  - "Gates planejados" deveria ficar junto de "Gates de qualidade";
  - "Roteamento" deveria vir antes de "Próximos passos";
  - Observabilidade talvez pertença a outro documento (QUESTION);
  - **PRESERVE** a seção "O que é uma squad agêntica".
- **arquitetura.md:**
  - promover "Métricas da fábrica" a H2 e tirar as datas dos títulos;
  - transformar o consumo por CLI numa tabela;
  - condensar a lista de rótulos;
  - mover "Plano de gates incompleto" para depois do ciclo da story.
- **ADR 0008:** levar a tabela F1 a F7 para `pipeline-da-story.md` §6 e cortar o último item de Consequências, que já foi feito.
- **decisoes.md:** cortar a linha de 2026-12-02, já coberta pelo ADR 0010.
- **seguranca.md:** mover "Situação dos pacotes" para Adoção, juntar as duas tabelas de Adoção numa só, corrigir "deste ADR" e "sobe de 6 para 8".
- **Deck:**
  - colocar o fluxo antes do movimento;
  - levar o núcleo para perto de próximos passos;
  - colocar "o que não é" depois dos pilares;
  - encurtar o título da definição;
  - cortar a frase do ADR 0010 das notas do fluxo;
  - refinamento como coluna (QUESTION);
  - **PRESERVE** o slide de movimento.

### prose (32 correções, mais 4 menores)
- **Referências e contradições:**
  - `arquitetura.md`: "item 6 do ciclo" aponta para o item errado;
  - `espera_humana` contraditória;
  - `0.0.0.0` (host ou container);
  - "o segundo, na porta ocupada";
  - "ADR 0009, seção 3", que não existe mais.
- **Terminologia:**
  - "story" e "história" alternadas no mesmo documento;
  - três formulações para o gatilho de ADR;
  - "review" e "revisão";
  - "decisões menores" (deveria ser "reversíveis");
  - "Responsável do projeto" (deveria ser "pelo");
  - "pontos" (jargão).
- **Frases sem sujeito ou objeto:**
  - ADR 0008, itens 3 e 7;
  - ADR 0009, itens 2 e 3;
  - ADR 0010, Consequências;
  - `arquitetura.md`, "mudam";
  - notas de definição e de "o que não é";
  - notas de gates em minúscula.
- **Clareza:**
  - causalidade invertida na Observabilidade do README;
  - "mostra exemplos ... sem dados";
  - "comprova o passo 3";
  - "teste executado" com o verbo distante;
  - "componentes não afetados";
  - "papéis ... com papel";
  - "lá";
  - "enxutos" (deveria ser "enxugados");
  - "respectivamente".
- **Deck:**
  - concordância de "que pode" nas notas do núcleo;
  - "decide quando o limite acaba";
  - "próximo slide";
  - "Arquiteto" (IA ou pessoa);
  - pontuação dos negritos no ADR 0006.
