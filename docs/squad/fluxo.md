# Fluxograma da squad

Fluxo completo decidido nos ADRs [0006](../adr/0006-arquitetura-da-fabrica.md), [0008](../adr/0008-refinamento-bdd-e-pipeline-de-qualidade.md) e [0009](../adr/0009-seguranca-no-desenvolvimento.md), com o detalhe em [`pipeline-da-story.md`](pipeline-da-story.md) e [`seguranca.md`](seguranca.md). **Nem tudo está implementado:** a borda de cada caixa mostra a situação em 2026-12-03, com o passo 8A atualizado em 2026-12-30.

| Borda | Situação |
|---|---|
| Verde, contínua | Implementado |
| Amarela, grossa | Existe em parte ou com falha aberta (F1 a F7) |
| Cinza, tracejada | Decidido, ainda não implementado |
| Azul, arredondada | Decisão ou ação de uma pessoa |

```mermaid
flowchart TD
    INI([Ideia ou repositório existente]) --> O1

    subgraph F0["Fase 0 · Onboarding"]
        O1[Detectar stack e propor perfil]:::ok --> O2(Tech lead confirma o perfil):::pessoa
        O2 -->|perfil inválido| O2
        O2 -->|aprova| O3[Gravar perfil, pacotes e overrides]:::ok
    end

    O2 -->|devolve| FIMD([Devolvido]):::pessoa
    O3 --> P1

    subgraph F13["Fases 1 a 3 · Planejamento"]
        P1[Mary: product brief]:::ok --> H1(Product owner aprova):::pessoa
        H1 -->|ajustar| P1
        H1 -->|aprova| P2[John: PRD]:::ok --> H2(Product owner aprova):::pessoa
        H2 -->|ajustar| P2
        H2 -->|com interface| P3[Sally: UX]:::ok --> H3(Design aprova):::pessoa
        H3 -->|ajustar| P3
        H2 -->|sem interface| P4
        H3 -->|aprova| P4[Winston: arquitetura]:::ok --> H4(Arquiteto aprova):::pessoa
        H4 -->|ajustar| P4
        H4 -->|aprova| P5[John: features e histórias]:::ok --> H5(Arquiteto aprova):::pessoa
        H5 -->|ajustar| P5
        H5 -->|aprova| P6[Sprint planning]:::ok
    end

    P6 --> R1

    subgraph REF["Refinamento · por história"]
        R1["1 · Gherkin com @AC e @SEC<br/>risco e superfície exposta"]:::novo --> R2[PR da história]:::novo
        R2 --> R3(PM aprova o Gherkin no PR):::pessoa
        R3 -->|pede alteração| R1
        R3 -->|aprova e faz merge| R4{"Risco alto ou<br/>muda contrato?"}:::novo
        R4 -->|sim| R5["2 · Design, contrato<br/>STRIDE e LINDDUN"]:::novo
        R5 --> R6(Tech lead aprova o design):::pessoa
        R6 -->|ajustar| R5
        R6 -->|muda cenário| R1
        R4 -->|não| R7[História pronta]:::novo
        R6 -->|aprova| R7
    end

    R3 -->|fecha o PR| BACK([Backlog]):::pessoa
    R7 --> S1

    subgraph SPR["Sprint"]
        S1[Selecionar próxima história na ordem]:::ok --> S2{"Aprovação válida<br/>e hash igual?"}:::novo
        S2 -->|sim| S3[Criar área isolada e fixar SHA base]:::parcial
    end

    S2 -->|não| R1
    S3 --> T1

    subgraph DEV["Desenvolvimento · por história"]
        T1["3 · Agente A escreve<br/>testes de aceitação e de segurança"]:::novo --> T2{"Vermelho por asserção?<br/>Técnica sem mudança: regressão verde?"}:::novo
        T2 -->|não| T1
        T2 -->|sim| T3[Proteger testes por hash]:::novo
        T3 --> I1["4 · Amelia: TDD e implementação<br/>ASVS 5.0"]:::parcial

        I1 --> V1["5 · Build, lint, testes, arquitetura<br/>segredos, SAST, dependências, IaC, imagem"]:::parcial
        V1 --> V2{Gates verdes?}:::parcial
        V2 -->|sim| V3["Recalcular risco pelo diff<br/>só sobe"]:::novo
        V3 --> V4{"Virou alto ou<br/>mudou contrato?"}:::novo
        V4 -->|sim| V5(Tech lead aprova design e ameaças):::pessoa
        V4 -->|não| M0{"Risco médio<br/>ou alto?"}:::novo
        V5 --> M0

        M0 -->|sim| M1["6 · Teste mutante<br/>código alterado"]:::novo
        M1 --> M2{"Todos mortos ou<br/>suspeitos de equivalência?"}:::novo
        M0 -->|não| C1
        M2 -->|sim| C1["7 · Revisão independente<br/>código, segurança e equivalentes"]:::parcial
        C1 --> C2{"Sem achado bloqueante<br/>e sem mutante pendente?"}:::parcial
        C2 -->|sim| D0{Caminho crítico?}:::novo

        D0 -->|sim| D1["8 · Performance<br/>p95, erros, vazão e abuso"]:::novo
        D1 --> D2{Dentro do orçamento?}:::novo
        D0 -->|não| A0
        D2 -->|sim| A0{"Superfície exposta<br/>ou risco alto?"}:::novo
        A0 -->|sim| A1["8A · DAST, fuzz e agente atacante<br/>ambiente efêmero"]:::parcial
        A1 --> A2{Sem achado confirmado?}:::novo
        A0 -->|não| N1
        A2 -->|sim| N1["9 · Atualizar com a base"]:::ok
        N1 --> N2{Base ou código mudou?}:::parcial
        N2 -->|não| N3["Gates no commit final<br/>cenário ligado a teste executado"]:::novo
        N3 --> N4{"Tudo verde e<br/>zero pendência?"}:::novo

        K1["Classificar a falha<br/>gates 2 · mutação 3 · revisão 2<br/>performance 2 · segurança 2 · total 8"]:::novo
        K1 --> K2{Tem correção disponível?}:::parcial
        K2 -->|sim| K3{"Vulnerabilidade<br/>de código?"}:::novo
        K3 -->|sim| K4[Outro agente escreve teste de regressão]:::novo
    end

    V2 -->|não| K1
    M2 -->|não| K1
    C2 -->|não| K1
    D2 -->|não| K1
    A2 -->|não| K1
    N4 -->|não| K1
    N2 -->|sim, refaz| V1
    K3 -->|não| I1
    K4 --> I1

    V3 -.->|superfície ou dado sensível sem @SEC| R1
    I1 -.->|Gherkin precisa mudar| R1
    I1 -.->|contesta teste: autor avalia e revisor aceita| T1

    K2 -->|não| W1
    X1["Exceções: IA bloqueada, scanner com erro,<br/>timeout de mutante, decisão da revisão, conflito"]:::parcial
    X1 --> W1(Pessoa decide, sem pular gate):::pessoa
    W1 -->|retomar com orientação| RET[Retoma na etapa que parou<br/>limite esgotado volta à 4]:::parcial
    W1 -->|devolver| BACK
    RET -.-> I1

    N4 -->|sim| E1[Integrar o commit exato por PR ou merge]:::parcial
    E1 --> E2{"Checkpoint ou<br/>trabalho adiado?"}:::ok
    E2 -->|sim| E3(Pessoa faz a triagem):::pessoa
    E2 -->|não| E4{Há outra história?}:::ok
    E3 -->|segue| E4
    E3 -->|vira história| R1
    E4 -->|sim| S1
    E4 -->|não| FIM([Sprint concluída]):::ok
    FIM -.->|fora da fábrica| EXT([Deploy e pentest da empresa]):::pessoa

    classDef ok stroke:#1a7f37,stroke-width:2px
    classDef parcial stroke:#bf8700,stroke-width:4px
    classDef novo stroke:#6e7781,stroke-width:2px,stroke-dasharray:6 4
    classDef pessoa stroke:#0969da,stroke-width:2px
```

## Como ler

- **Toda correção volta à etapa 4** e refaz as verificações dali em diante.
- **Toda mudança de Gherkin volta ao PM.**
- **As exceções podem sair de qualquer etapa.** Estão numa caixa só para não cruzar o diagrama inteiro.
- **`aguardando-humano`** é a `Etapa` de toda pausa da fábrica. O PR do PM acontece em `refinamento`.
- **Hoje a fábrica roda** onboarding, planejamento com aprovações e o ciclo implementação → gates → revisão → integração, com um limite único de iterações (`politicas.limite_iteracoes` no perfil). O push do ramo acontece antes dos gates; a story 2.1 pede o gate de segredos antes dele.
