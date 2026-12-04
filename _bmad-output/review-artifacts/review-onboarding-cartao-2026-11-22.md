# Review: features e histórias do onboarding-cartao

- **Data:** 2026-11-22
- **Conteúdo:** `_bmad-output/planning-artifacts/epics.md` do onboarding-cartao, lido com o refinamento, o documento técnico e o README
- **Régua:** ADRs 0008 e 0009
- **Lentes:** adversarial (46), casos de borda (46) e estrutura (4). Rodadas em sequência pelo mesmo agente, sem subagentes: não é revisão independente.
- **Não aplicadas:** verification-gap (não há código) e prose (não é revisão de texto)
- **JSON:** [`review-onboarding-cartao-2026-11-22.json`](review-onboarding-cartao-2026-11-22.json)
- **Limite:** o contrato da Pismo não foi consultado de novo. Achados sobre ele partem do que os documentos do produto registram.

## Resultado

**Nenhuma das 26 histórias está pronta pelo ADR 0008.** São 127 cenários, com zero blocos Gherkin, zero ids `@AC`, zero `@SEC`, nenhuma classificação de risco e nenhuma aprovação.

Risco proposto: 17 altas, 7 médias e 2 baixas.

| Tema | Achados |
|---|---|
| Autenticação, autorização e enumeração de CPF | A01, A02, A03, A12 |
| Conta duplicada ou perdida | A05, A06, B20, B23, B26, B29, B30 |
| Fraude de limite | A04 |
| Evento forjado | A07, B31 |
| Dados pessoais | A14, A15, A16, A17, A18 |
| A fábrica não consegue executar o produto | A31, A32, A33, A34, A35, A36, A37 |
| Refinamento dos ADRs não atendido | A24 a A30, A38, A39 |

Os temas se cruzam de propósito: o mesmo problema visto por duas lentes é sinal, não duplicata.

### Decisões do PM

1. Como o canal se autentica, e um canal pode ver proposta de outro? (A01 a A03)
2. Renda declarada basta? Há carência após recusa? (A04)
3. De onde vem o programa? (A21)
4. O que é FAILED: prende o CPF, é reprocessado, por quem e até quando é guardado? (A13, A14, B35)
5. Qual o orçamento de p95, erros e vazão? (A24)
6. A Feature 4 fica nesta entrega e quem executa apply e destroy? (A36)

### Histórias que faltam

| História | Antes de | Achados |
|---|---|---|
| Autenticação do canal | 1.6 | A01 |
| Autorização por dono da proposta | 1.7 | A02, A03 |
| Limites de abuso por canal | 1.6 | A19 |
| Reconciliação de resultado desconhecido | 2.4 | A05, A06 |
| Origem confiável dos eventos | 3.2 | A07 |
| Reprocessamento de pendência | depois da 3.4 | A13 |

### Prontidão por história

Proposta para o refinamento: o PM aprova o Gherkin e o tech lead o design. Mutação vale para médio e alto. Todas precisam também de bloco Gherkin com ids.

| Story | História | Risco | Design (2) | Ataque (8A) | Abuso a cobrir com @SEC | Ajuste |
|---|---|---|---|---|---|---|
| 1.1 | Esqueleto do serviço com gates verdes | Baixo | - | - | - | Perfil sai para o onboarding; exigir teste executado |
| 1.2 | Serviço entregue no cluster por GitOps | Alto | Sim | Sim | Push não autorizado; UI sem credencial | Dividir em três; resolver pacote e sandbox |
| 1.3 | Serviços AWS disponíveis para os pods | Alto | Sim | Sim | Pod alheio lê segredo; CA trocada | Isolar o emulador |
| 1.4 | Simulador da Pismo com token e application | Médio | Sim | Sim | Token forjado; controle de cenário exposto | Conferir contrato; perfil antes da story |
| 1.5 | Cliente da Pismo com token renovado | Alto | Sim | Sim | Segredo em log; redirecionamento com token | Não repetir escrita incerta |
| 1.6 | Criar proposta em rascunho | Alto | Sim | Sim | Canal forjado; campo interno; corpo gigante | Dividir em três; definir programa |
| 1.7 | Não duplicar proposta | Alto | Sim | Sim | Enumeração de CPF; replay entre canais | Escopo da chave; criação em andamento |
| 1.8 | Consultar proposta | Alto | Sim | Sim | Leitura entre canais | Definir máscara e nome |
| 1.9 | Completar o rascunho | Alto | Sim | Sim | Alteração entre canais; troca de contato | Semântica de null e de falha parcial |
| 1.10 | Desistir da proposta | Alto | Sim | Sim | Cancelamento entre canais | Corrida com envio |
| 2.1 | Simulador da Pismo recebe o envio | Médio | Sim | Sim | Cenário acionado sem permissão | Resposta de reenvio já processado |
| 2.2 | Escolher o vencimento da fatura | Médio | Sim | Sim | Vencimento de outro programa | Revalidar no envio |
| 2.3 | Enviar a proposta e receber a decisão | Alto | Sim | Sim | Renda inflada; tentativa repetida; limite injetado | Dividir em três; dinheiro exato |
| 2.4 | Envio que resiste a falhas da Pismo | Alto | Sim | Sim | Replay; corpo trocado após timeout | Redesenhar reconciliação |
| 2.5 | Criar e enviar em uma chamada | Alto | Sim | Sim | Envio sobre proposta de outro canal | Correlação antes do application_id |
| 3.1 | Simulador da Pismo publica os eventos | Médio | Sim | Sim | Publicação não autorizada | Conferir envelope |
| 3.2 | Proposta vira conta | Alto | Sim | Sim | Evento forjado | Validar origem e correlação |
| 3.3 | Eventos repetidos, desconhecidos ou fora de ordem | Alto | Sim | Sim | Replay; conta divergente | Não descartar evento adiantado |
| 3.4 | Proposta sem resposta vira pendência | Alto | Sim | Sim | Canal lista pendência alheia | Criar reprocessamento |
| 3.5 | Rascunho abandonado expira | Médio | - | - | Expiração de envio em curso | Definir base do prazo |
| 3.6 | Propostas não convertidas são apagadas | Alto | Sim | Sim | Dado residual em item ligado | Retenção de todos os estados |
| 3.7 | Acompanhar a jornada por métricas | Médio | - | Sim | Métrica pública; injeção em log | Porta interna |
| 3.8 | Jornada verificada de ponta a ponta | Baixo | - | - | Suíte aponta para alvo externo | Dividir em duas; fatia e2e antes |
| 4.1 | Rede do cluster por Terraform, contra o emulador | Médio | - | - | Credencial real usada por engano | Decidir quem aplica |
| 4.2 | Papéis de IAM do cluster e dos nós | Alto | Sim | Sim | Permissão excessiva; assume role aberto | Critério executável de política |
| 4.3 | Cluster EKS e grupo de nós | Alto | Sim | Sim | Endpoint público; apply em conta real | Decidir quem aplica e destrói |

## Adversarial

**A01. O canal não é autenticado: X-Channel é um cabeçalho que qualquer um preenche**
- Onde: `epics.md:313-347, epics.md:380-404`
- Correção: Story de autenticação do canal (OAuth2 client credentials ou mTLS) antes da 1.6; canal vem da credencial
- Consequência: Qualquer chamador age como qualquer canal

**A02. Nenhuma operação por id confere o dono da proposta**
- Onde: `epics.md:380-404, epics.md:406-434, epics.md:436-460`
- Correção: Autorização por canal em GET, PATCH, DELETE e envio, com @SEC entre dois canais
- Consequência: Um canal lê, altera ou cancela proposta de outro (BOLA)

**A03. CPF com proposta ativa devolve a proposta existente, com id e nome, a qualquer canal**
- Onde: `epics.md:349-378, epics.md:587-611`
- Correção: Devolver só ao canal dono; aos demais, resposta que não revele dados nem existência
- Consequência: Com um CPF, descobre-se quem é cliente e obtém-se o id para alterar contato

**A04. A renda declarada pelo canal define o limite e não há controle de nova tentativa**
- Onde: `epics.md:518-555`
- Correção: PM define prova de renda ou teto por canal, carência após recusa e limite de tentativas
- Consequência: Declarar R$ 10.000 rende o teto; a recusa é contornada repetindo com renda maior

**A05. POST e envio não idempotentes são repetidos em timeout e 5xx**
- Onde: `epics.md:278-311, epics.md:557-585`
- Correção: Não repetir automaticamente escrita de resultado desconhecido; reconciliar antes
- Consequência: Duas applications e possivelmente duas contas, contra o objetivo do produto

**A06. 409 vira SUBMITTED sem application_id e sem provar que a conta é desta proposta**
- Onde: `epics.md:557-585, arquitetura-tecnica.md:217`
- Correção: Estado de reconciliação e correlação confiável; 409 de origem desconhecida não é sucesso
- Consequência: O evento não acha a proposta, que vira FAILED com a conta aberta

**A07. O evento não tem autenticidade nem conferência de programa, documento e conta**
- Onde: `epics.md:648-677, epics.md:679-707`
- Correção: Política da fila por SourceArn, validação de esquema e de correlação, @SEC de evento forjado
- Consequência: Quem publica na fila vincula uma conta qualquer a uma proposta

**A08. Emulador com --auth off, acessível a todos os pods, guarda segredos e a chave KMS**
- Onde: `epics.md:207-237, arquitetura-tecnica.md:229`
- Correção: NetworkPolicy, identidade por carga e registro do desvio em relação ao real
- Consequência: Qualquer pod lê a credencial da Pismo e decifra dados pessoais

**A09. O certificado do emulador é baixado sem origem confiável**
- Onde: `epics.md:207-237, arquitetura-tecnica.md:264`
- Correção: Distribuir a CA por canal confiável e testar certificado trocado
- Consequência: A validação de TLS aceita o certificado de um intermediário

**A10. GitOps automático com prune, sem credencial nem autorização definida no Git e no Argo CD**
- Onde: `epics.md:176-205, arquitetura-tecnica.md:249`
- Correção: Credenciais geradas, push restrito e só commit com gates verdes chega ao espelho
- Consequência: Um push implanta ou apaga cargas sem passar pela fábrica

**A11. POST /__sim/scenarios não tem proteção**
- Onde: `epics.md:239-276, epics.md:466-494`
- Correção: Habilitar só em teste, em porta separada e fora do overlay base
- Consequência: O controle de falhas vira superfície de ataque

**A12. A lista de FAILED é global, qualquer canal a consulta**
- Onde: `epics.md:709-737`
- Correção: Papel de operador separado e filtro por dono
- Consequência: Vaza a carteira de pendências de todos os canais

**A13. Reprocessamento manual está no refinamento e não tem FR nem story**
- Onde: `epics.md:709-737, refinamento-onboarding.md:103`
- Correção: Story de operação de pendência, com papel, auditoria e idempotência
- Consequência: FAILED é beco sem saída

**A14. FAILED e DRAFT com falha de expiração nunca são apagados e ACCOUNT_CREATED não tem prazo**
- Onde: `epics.md:769-793`
- Correção: PM e privacidade definem retenção para todos os estados
- Consequência: Dado pessoal guardado sem prazo, contra a LGPD

**A15. Não há requisito de direitos do titular, base legal nem auditoria de acesso a dado pessoal**
- Onde: `general`
- Correção: Definir o que cabe ao serviço e criar stories de exclusão, correção e auditoria
- Consequência: O produto trata CPF e renda sem responder a pedido do titular

**A16. A idempotência guarda resposta e hash do corpo sem exigir cifra nem HMAC**
- Onde: `epics.md:313-347, epics.md:349-378, arquitetura-tecnica.md:204`
- Correção: Cifrar a resposta, usar HMAC no hash e apagar junto com a proposta
- Consequência: CPF e dados pessoais ficam recuperáveis fora do item protegido

**A17. O nome volta em claro e as regras de máscara não estão definidas**
- Onde: `epics.md:380-404`
- Correção: Máscara por campo com exemplos; nome só se o PM justificar
- Consequência: Exposição desnecessária e testes sem resultado esperado

**A18. O motivo devolvido pela Pismo vai ao canal e a FAILED como texto livre**
- Onde: `epics.md:557-585`
- Correção: Mapear para códigos próprios por lista de permissões
- Consequência: Dado pessoal ou detalhe interno da Pismo vaza

**A19. Não há rate limit, tamanho máximo de corpo nem quota**
- Onde: `epics.md:313-347, epics.md:406-434, epics.md:709-737`
- Correção: NFR de abuso por canal e cenários @SEC com 429 e 413
- Consequência: Enumeração de CPF e esgotamento de recurso

**A20. /metrics sai na mesma porta publicada da API**
- Onde: `epics.md:795-820`
- Correção: Porta interna separada, com cenário de acesso negado
- Consequência: Volume e falhas do negócio ficam públicos

**A21. Nenhum FR diz de onde vem program_id, embora a unicidade dependa dele**
- Onde: `epics.md:313-347, epics.md:23`
- Correção: PM decide: configuração ou programas autorizados por canal
- Consequência: Unicidade e autorização por programa não são implementáveis

**A22. Dinheiro sem tipo, moeda, escala nem arredondamento**
- Onde: `epics.md:518-555, arquitetura-tecnica.md:105`
- Correção: Centavos inteiros ou decimal exato, com cenários de fronteira
- Consequência: Limite concedido errado por ponto flutuante

**A23. Token e envelope de evento do simulador não foram conferidos no contrato da Pismo**
- Onde: `epics.md:239-276, arquitetura-tecnica.md:357`
- Correção: Conferir campo a campo e versionar o contrato
- Consequência: Todos os testes passam contra uma Pismo que não existe

**A24. Não há orçamento de performance**
- Onde: `epics.md:71`
- Correção: PM define p95, erros e vazão por rota e para o worker
- Consequência: O gate de performance não tem critério de aprovação

**A25. Nenhuma história tem risco, caminho crítico ou superfície exposta**
- Onde: `epics.md:125-143`
- Correção: Classificar por story, com piso no perfil
- Consequência: Não se decide design, mutação, 8A nem aprovação do tech lead

**A26. Os 127 cenários são Markdown, sem bloco gherkin nem id @AC-n**
- Onde: `general`
- Correção: Converter com id estável por story
- Consequência: Não há hash a aprovar nem ligação entre cenário e teste

**A27. Nenhum cenário é marcado @SEC e quase não há caso de abuso**
- Onde: `general`
- Correção: Cenários de abuso em toda story sensível ou exposta
- Consequência: As histórias sensíveis não passam no refinamento

**A28. status draft, sem PM, sem aprovação por história, sem commit e sem remoto**
- Onde: `epics.md:1-3`
- Correção: Primeiro commit, remoto com branch protegido, conta do worker e PR por história
- Consequência: Nenhuma story pode iniciar

**A29. NFR10 lista cinco gates: faltam instalar, arquitetura, integração, aceitação e os de segurança**
- Onde: `epics.md:72`
- Correção: Referenciar os ADRs 0008 e 0009 e fixar os obrigatórios no perfil
- Consequência: Teste de adapter e de arquitetura pode falhar sem bloquear

**A30. Nenhuma story prevê teste mutante e o pacote Go não tem ferramenta nem comando de mutação**
- Onde: `general`
- Correção: Escolher e validar a ferramenta no pacote antes das stories de risco médio e alto
- Consequência: Os 100% não são verificáveis no componente principal

**A31. go test e terraform test saem com 0 sem teste nenhum (reproduzido)**
- Onde: `epics.md:149-174, epics.md:852-884`
- Correção: Gate exige testes executados maior que zero, em relatório legível por máquina
- Consequência: Esqueleto e IaC ficam verdes sem teste

**A32. A story cria o perfil que precisa existir para ela ser despachada (reproduzido: PerfilAusente)**
- Onde: `epics.md:149-174`
- Correção: Fazer onboarding com perfil manual dos quatro componentes antes da 1.1
- Consequência: A fábrica falha antes da primeira story

**A33. O onboarding não abre worktree sem commit nem aceita o perfil vazio que sugere (reproduzido)**
- Onde: `epics.md:149-174, README.md:20`
- Correção: Commit inicial e perfil enviado com --arquivo; documentar greenfield
- Consequência: O primeiro comando do README não conclui

**A34. O componente deploy não tem ecossistema: Kustomize é recusado (reproduzido)**
- Onde: `epics.md:176-205, epics.md:207-237`
- Correção: Criar o pacote de ecossistema de manifestos Kubernetes na fábrica
- Consequência: Stories com deploy ficam sem gate válido

**A35. Stories criam componente no perfil durante a própria execução**
- Onde: `epics.md:239-276, epics.md:852-884`
- Correção: Declarar todos os componentes no onboarding; com a 1.8 da fábrica valem as regras do SHA base
- Consequência: O componente novo não é verificado pelos próprios gates

**A36. O aceite exige apply e destroy, que a fábrica proíbe à IA**
- Onde: `epics.md:852-884, epics.md:908-941`
- Correção: PM e tech lead decidem: execução humana ou exceção restrita ao emulador em sandbox
- Consequência: A Feature 4 trava ou viola a regra de efeito externo

**A37. O aceite exige criar cluster e commit com push, incompatível com o sandbox sem socket do Docker**
- Onde: `epics.md:176-205, epics.md:207-237, epics.md:822-846`
- Correção: Separar o verificável no sandbox do aceite de ambiente em daemon isolado
- Consequência: As stories não fecham na fábrica definida

**A38. Cenários inspecionam documento ou estado da story, sem comportamento executável**
- Onde: `epics.md:149-174, epics.md:886-906, epics.md:908-941`
- Correção: Reescrever com resultado automatizável ou mover para definição de pronto
- Consequência: Não há teste de aceitação que falhe por asserção

**A39. História técnica greenfield não tem comportamento anterior para teste de regressão verde**
- Onde: `epics.md:149-174, epics.md:176-205, epics.md:207-237`
- Correção: Tratar capacidade nova como mudança de comportamento, com teste vermelho
- Consequência: A etapa 3 não tem como passar

**A40. Quatro stories acumulam entregas independentes**
- Onde: `epics.md:176-205, epics.md:313-347, epics.md:518-555, epics.md:822-846`
- Correção: Dividir: cluster/GitOps/imagens; contrato/criação/cifra; validação/crédito/envio; e2e/recuperação
- Consequência: Estouram o teto de correções e geram diff difícil de revisar

**A41. Stories entre componentes não testam os dois lados do contrato**
- Onde: `epics.md:313-347, epics.md:466-494, epics.md:617-646`
- Correção: Critério de produtor e consumidor, e bloco contratos no perfil
- Consequência: Simulador e serviço divergem com testes verdes

**A42. O OpenAPI só cobre POST, as outras rotas não exigem contrato**
- Onde: `epics.md:313-347`
- Correção: Cada story que cria rota atualiza o contrato e testa compatibilidade
- Consequência: AR5 é descumprido da 1.7 em diante

**A43. O teste ponta a ponta só chega na 24ª story**
- Onde: `epics.md:822-846`
- Correção: Fatia e2e mínima na 1.6, ampliada por feature
- Consequência: Erro de integração aparece no fim

**A44. A Feature 2 promete a decisão na hora, mas SUBMITTED ainda pode virar FAILED**
- Onde: `epics.md:131`
- Correção: Descrever como aceita para processamento
- Consequência: O canal comunica conta aprovada antes de existir

**A45. NFR3 pede quem decidiu, a story guarda a regra sem versão**
- Onde: `epics.md:518-555, epics.md:39`
- Correção: Guardar identificador e versão da regra e as entradas cifradas
- Consequência: A decisão de crédito não é auditável

**A46. O README diz que só existem dois documentos e manda rodar planejar, mas epics.md já existe**
- Onde: `README.md:14`
- Correção: Atualizar o README e entrar pelo refinamento
- Consequência: O planejamento pode sobrescrever a quebra atual


## Casos de borda

**B01. Processo cai após gravar e antes de criar na Pismo**
- Onde: `epics.md:313-347`
- Correção: Estado CREATING com reconciliação
- Consequência: DRAFT sem application_id prende o CPF

**B02. Segunda requisição chega com a criação em andamento**
- Onde: `epics.md:349-378`
- Correção: Aguardar ou responder 409 em processamento
- Consequência: Canal recebe proposta inutilizável

**B03. Mesma chave usada em outra operação ou proposta**
- Onde: `epics.md:349-378`
- Correção: Escopo por canal, rota, proposta e chave
- Consequência: Resposta de uma operação devolvida em outra

**B04. TTL do DynamoDB ainda não removeu item vencido**
- Onde: `epics.md:349-378`
- Correção: Comparar expiresAt na leitura
- Consequência: Chave não é reutilizável após 24 horas

**B05. CPF formatado, repetido ou com zeros à esquerda**
- Onde: `epics.md:313-347`
- Correção: Normalizar como texto e rejeitar sequências iguais
- Consequência: Duplicidade ou CPF inválido aceito

**B06. Nome vazio, só espaços ou Unicode no limite**
- Onde: `epics.md:313-347`
- Correção: Normalizar e definir limite em caracteres
- Consequência: 400 tardio da Pismo

**B07. Campo desconhecido como status, accountId ou company**
- Onde: `epics.md:313-347, epics.md:406-434`
- Correção: Esquema fechado com 422
- Consequência: Atribuição em massa de campos internos

**B08. PATCH com null, vazio ou lista vazia**
- Onde: `epics.md:406-434`
- Correção: Definir semântica de limpar e omitir
- Consequência: Dado apagado ou mantido por engano

**B09. Pismo aceita PATCH e a gravação local falha**
- Onde: `epics.md:406-434`
- Correção: Intenção persistida e reconciliação
- Consequência: Estados divergentes em silêncio

**B10. PATCH repetido com telefones**
- Onde: `epics.md:406-434`
- Correção: Confirmar semântica de coleção na Pismo
- Consequência: Telefones duplicados na conta

**B11. Cancelamento concorre com envio já iniciado**
- Onde: `epics.md:436-460`
- Correção: Trava de intenção antes da chamada externa
- Consequência: Conta criada para proposta cancelada

**B12. Pismo cancelou e a repetição recebe 400**
- Onde: `epics.md:436-460`
- Correção: Tratar já cancelada como sucesso verificado
- Consequência: Proposta nunca chega a CANCELLED

**B13. Pismo responde 429 ou 408**
- Onde: `epics.md:278-311`
- Correção: Repetir 429 com Retry-After e classificar 408
- Consequência: Falha definitiva por oscilação

**B14. Várias chamadas renovam o token juntas**
- Onde: `epics.md:278-311`
- Correção: Renovação única compartilhada
- Consequência: Rajada derruba o endpoint de token

**B15. Retentativas excedem o prazo da requisição do canal**
- Onde: `epics.md:278-311`
- Correção: Orçamento total de tempo
- Consequência: Canal repete enquanto o envio continua

**B16. Renda zero, negativa, fracionária ou gigantesca**
- Onde: `epics.md:518-555`
- Correção: Faixa e escala com exemplos de fronteira
- Consequência: Overflow ou limite inválido

**B17. Renda em 1499,99, 1500 e 10000**
- Onde: `epics.md:518-555`
- Correção: Esquema do Cenário com os três valores
- Consequência: Mutantes de fronteira sobrevivem

**B18. Nascido em 29/02, data futura ou virada UTC**
- Onde: `epics.md:518-555`
- Correção: Fuso de São Paulo e regra explícita
- Consequência: Menor aprovado ou adulto recusado

**B19. Recusa gravada e cancelamento na Pismo falha**
- Onde: `epics.md:518-555`
- Correção: Pendência de cancelamento idempotente
- Consequência: Rascunho ativo órfão na Pismo

**B20. Repetição recebe 400 porque o envio anterior funcionou**
- Onde: `epics.md:557-585`
- Correção: Reconciliar antes de FAILED
- Consequência: Conta criada marcada como falha

**B21. PATCH ocorre entre timeout e nova tentativa**
- Onde: `epics.md:557-585`
- Correção: Congelar corpo e decisão ao iniciar envio
- Consequência: Conta e registro local divergem

**B22. Envio repetido reenvia endereços que a Pismo acrescenta**
- Onde: `epics.md:557-585`
- Correção: Registrar e reconciliar endereços enviados
- Consequência: Dois endereços de correspondência

**B23. Timeout e o canal nunca repete**
- Onde: `epics.md:557-585`
- Correção: Prazo e rotina para envio iniciado
- Consequência: DRAFT preso com conta possivelmente aberta

**B24. 5xx persistente diferente de timeout**
- Onde: `epics.md:557-585`
- Correção: Definir resposta e estado após esgotar
- Consequência: Resultado indefinido para o canal

**B25. Chave repetida após a proposta sair de DRAFT**
- Onde: `epics.md:557-585`
- Correção: Avaliar idempotência antes do estado
- Consequência: 409 no lugar da resposta original

**B26. Envio direto dá timeout antes do application_id**
- Onde: `epics.md:587-611`
- Correção: Reconciliar por correlação persistida
- Consequência: Evento descartado e conta perdida

**B27. Envio direto com crédito recusado**
- Onde: `epics.md:587-611`
- Correção: Cenário sem chamada alguma à Pismo
- Consequência: Application criada para recusado

**B28. Vencimento do programa muda após a escolha**
- Onde: `epics.md:496-516`
- Correção: Revalidar no envio
- Consequência: 400 e FAILED evitável

**B29. Evento chega antes do mapeamento da application**
- Onde: `epics.md:679-707`
- Correção: Guardar e reprocessar antes de descartar
- Consequência: Conta real fica sem proposta

**B30. succeeded para CANCELLED, EXPIRED, DECLINED ou apagada**
- Onde: `epics.md:679-707`
- Correção: Pendência de divergência
- Consequência: Conta existente some do serviço

**B31. Segundo evento traz accountId diferente**
- Onde: `epics.md:679-707`
- Correção: Não sobrescrever e alertar
- Consequência: Vínculo de conta adulterado

**B32. Mesmo evento republicado com outro id**
- Onde: `epics.md:679-707`
- Correção: Deduplicar por application e tipo
- Consequência: Efeito duplicado

**B33. Banco fora durante três entregas**
- Onde: `epics.md:679-707`
- Correção: Backoff e reprocessamento da fila morta
- Consequência: Evento válido preso na DLQ

**B34. succeeded atrasado para FAILED por 400**
- Onde: `epics.md:709-737`
- Correção: Transição explícita por motivo
- Consequência: Resultado indefinido

**B35. FAILED recebe nova proposta do mesmo CPF**
- Onde: `epics.md:709-737`
- Correção: Definir se FAILED é ativa
- Consequência: CPF preso ou conta duplicada

**B36. Cursor inválido ou status diferente de FAILED**
- Onde: `epics.md:709-737`
- Correção: Validar com 422 e limitar página
- Consequência: Erro interno ou varredura da tabela

**B37. Rascunho com exatamente 30 dias ou editado ontem**
- Onde: `epics.md:739-767`
- Correção: Definir limite inclusivo e base do prazo
- Consequência: Expiração antecipada

**B38. Rascunho vencido com envio iniciado**
- Onde: `epics.md:739-767`
- Correção: Excluir da expiração e reconciliar
- Consequência: Conta viva em proposta expirada

**B39. Rascunho vencido sem application_id**
- Onde: `epics.md:739-767`
- Correção: Expirar localmente com registro de órfã
- Consequência: Rotina falha para sempre

**B40. TTL nativo demora mais de 24 horas**
- Onde: `epics.md:769-793`
- Correção: Exclusão ativa pela rotina
- Consequência: Prazo de retenção descumprido

**B41. Exclusão parcial dos itens ligados**
- Onde: `epics.md:769-793`
- Correção: Exclusão idempotente retomável
- Consequência: Índice órfão prende o CPF

**B42. Chave HMAC ou KMS é rotacionada**
- Onde: `epics.md:313-347, epics.md:769-793`
- Correção: Versionar chaves e plano de migração
- Consequência: Unicidade quebra ou dado fica ilegível

**B43. Todas as rotas exigem X-Channel, inclusive healthz**
- Onde: `epics.md:380-404`
- Correção: Isentar sondas explicitamente
- Consequência: Pods nunca ficam prontos

**B44. make images com árvore de trabalho suja**
- Onde: `epics.md:176-205`
- Correção: Recusar ou construir do commit
- Consequência: Tag não representa o código

**B45. Bootstrap falha ou emulador não fica pronto**
- Onde: `epics.md:207-237`
- Correção: Timeout e falha visível
- Consequência: Sincronização presa

**B46. make falha antes de encerrar o emulador**
- Onde: `epics.md:852-884, epics.md:908-941`
- Correção: Limpeza garantida na saída
- Consequência: Container e porta ficam presos

## Estrutura

Este documento existe para o PM aprovar e a fábrica implementar histórias, uma a uma. Modelo usado: Reference/Database, porque cada história é lida isoladamente.

| Pass | Original Text | Revised Text | Changes |
|---|---|---|---|
| structure | Cada história (§1.1 a §4.3) | MOVE risco, superfície, dependências e aprovação para um cabeçalho uniforme | O leitor isolado não sabe se pode começar (cerca de +300 palavras) |
| structure | §Mapa de cobertura (274 palavras) | CONDENSE em tabela FR → story | Hoje mapeia só até a feature e não prova cobertura por história (-180 palavras) |
| structure | §Lista de features e introdução de cada feature | MERGE: manter a descrição em um lugar | Texto idêntico repetido (-110 palavras) |
| structure | §Inventário de requisitos | PRESERVE | É a origem da rastreabilidade (0 palavras) |

Resumo: 4 recomendações. Corte de cerca de 290 palavras (4% de 6.524), compensado pelo cabeçalho por história. Não havia meta de tamanho.
