# Pipeline da story

Detalhe operacional do refinamento com BDD e do pipeline de qualidade. As decisões e as opções avaliadas estão no [ADR 0008](../adr/0008-refinamento-bdd-e-pipeline-de-qualidade.md); a segurança em cada passo, em [seguranca.md](seguranca.md) e no [ADR 0009](../adr/0009-seguranca-no-desenvolvimento.md).

## 1. O PM aprova o Gherkin no refinamento

1. O refinamento fica entre a criação das stories e o desenvolvimento, em um `RefinamentoWorkflow` (`refinamento-<projeto>-<story>`).
2. A IA redige os cenários em um bloco `gherkin` **dentro da história**: na seção da story em `epics.md` ou no campo `gherkin` do `stories.yaml`. Cada cenário tem id estável (`@AC-1`) e cobre caminho feliz, erros e limites.
3. A fábrica abre um PR com a história. O **PM humano** aprova, pede alterações ou fecha o PR para devolver a história. A persona John pode redigir, mas nunca aprova.
4. A aprovação só vale se:
   - vier de uma conta listada como PM no perfil do branch base;
   - essa conta for diferente da credencial do worker, que abre o PR;
   - for do último commit do PR, com o PR mergeado em branch protegido.

   A fábrica consulta o provedor Git e registra história, hash do bloco, conta, commit e data. O comando `decidir` não aprova Gherkin.
5. Story sem aprovação válida não inicia, tanto no `sprint` quanto no `story`. Na sprint ela vira pendência, sem ser pulada, porque as stories seguem em ordem.
6. Story técnica que cria capacidade nova, inclusive em projeto novo, conta como mudança de comportamento: começa com teste vermelho. Story técnica sem mudança de comportamento tem ao menos um cenário de regressão aprovado do mesmo modo. O teste desse cenário deve passar antes e depois da mudança, sem exigência de vermelho.
7. Mudar o Gherkin invalida a aprovação. Se a necessidade surgir no desenvolvimento, a story volta ao refinamento. A IA não adapta o cenário ao código.

## 2. Pipeline da story

| # | Passo | `Etapa` | Passa quando | Aplica-se a |
|---|---|---|---|---|
| 1 | Refinamento e risco | `refinamento` (nova) | PM aprovou o Gherkin e o risco está definido | Toda story |
| 2 | Design, contrato e ameaças | `refinamento` | Tech lead aprovou | Risco alto ou mudança de contrato |
| 3 | Testes de aceitação | `testes-aceitacao` (nova) | Cada cenário tem teste sem skip: falha por asserção ou, em story técnica sem mudança de comportamento, passa como regressão | Toda story |
| 4 | TDD e implementação | `implementacao` | Testes verdes e código refatorado | Toda story |
| 5 | Qualidade e segurança | `verificacao` | Gates obrigatórios verdes, zero achado de segurança bloqueante e risco recalculado pelo diff | Toda story |
| 6 | Teste mutante | `verificacao` | Todo mutante do código alterado está morto ou pendente como suspeito de equivalência (seção 4) | Risco médio e alto |
| 7 | Revisão independente | `revisao` | Sem achado `patch` ou `decision-needed` aberto, zero achado de segurança bloqueante e suspeitas de equivalência decididas | Toda story |
| 8 | Performance | `verificacao` | p95, erros e vazão dentro do orçamento | Caminho crítico |
| 8A | Ataque automatizado | `verificacao` | Nenhum achado bloqueante confirmado (ADR 0009) | Superfície exposta alterada ou risco alto |
| 9 | Integração | `integracao` | Gates verdes no commit final, zero mutante pendente, zero achado de segurança bloqueante e cada cenário ligado a teste executado | Toda story |

Entrega progressiva (canário e rollback) fica fora do ADR 0008, pois depende de ambiente de deploy.

## 3. Regras

- **Segregação:** quem escreve os testes de aceitação não implementa, e quem implementa não revisa. Cada papel é uma execução separada.
- **Vermelho válido:** falha por asserção. Erro de ambiente, de compilação ou teste pulado não conta. O `bmad-testarch-atdd` gera testes com `test.skip()` e precisa de override ou substituto.
- **Testes protegidos:** testes de aceitação e seus fixtures têm hash registrado e não mudam na implementação.
- **Teste de aceitação errado:** quem implementa pode contestar, nunca editar. O teste volta ao agente que o escreveu, que mantém ou corrige à luz do Gherkin aprovado. A correção precisa de aceite do revisor independente, passa de novo pelo passo 3, recebe hash novo e conta no limite de gates. Se o erro estiver no Gherkin, a story volta ao PM.
- **Teste executado:** gate de teste reprova, mesmo com código de saída 0, quando nenhum teste é executado, todos são pulados ou a contagem é ilegível.
- **Risco:** caminhos críticos do perfil definem o piso. O refinamento estima o risco e a fábrica o recalcula pelo diff a cada passagem no passo 5. Ele só sobe:
  - se virar médio ou alto, o passo 6 passa a valer;
  - se virar alto ou o diff revelar mudança de contrato, a story pausa para o tech lead aprovar design e ameaças (passo 2) antes de seguir;
  - se o diff tocar caminho crítico, o passo 8 passa a valer;
  - se virar alto ou o diff tocar superfície exposta, o passo 8A passa a valer;
  - se o diff revelar superfície exposta ou dado sensível sem cenário `@SEC`, a story volta ao refinamento.
- **Revisão:** cobre aderência ao Gherkin, design, segurança, observabilidade e checklist do pacote.
- **Qualquer commit** invalida os gates anteriores. Correção de código também invalida a revisão.
- **Stack:** novos gates `testar_aceitacao`, `mutacao` e `desempenho`, além dos de segurança do ADR 0009, com comandos no pacote (ADR 0004). O workflow não conhece ferramenta.

## 4. Teste mutante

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

## 5. Limites de correção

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

## 6. Pré-requisitos de confiança

| Falha | Correção |
|---|---|
| F1 | Ler perfil e pacotes de um SHA base fixado no início da execução |
| F2 | Retirar `aprovar` como atalho. Exceção exige pendência própria, identidade verificada e justificativa, e não existe para achado de segurança bloqueante |
| F3 | Reexecutar os gates no commit final |
| F4 | Verificar a identidade de quem aprova fora do alcance do worker de IA |
| F5 | Resultado em área exclusiva de cada execução, inacessível às demais |
| F6 | Ambiente por lista de permissões e sandbox sem acesso ao Temporal nem a credenciais de aprovação |
| F7 | Corrigir os comandos e testar que reprovam com vulnerabilidade e com erro do scanner |

## 7. Adoção

| Onda | Entrega |
|---|---|
| 1 | Pré-requisitos F1 a F7 |
| 2 | Refinamento com cenários de abuso, testes de aceitação e TDD |
| 3 | Segurança, cálculo de risco, teste mutante, limites por tipo e ligação entre cenário e teste |
| 4 | Design por risco, performance e ataque automatizado |

