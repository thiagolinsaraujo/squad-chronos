// Package domain reúne os contratos e as regras puras da fábrica (sem SDK do Temporal e sem I/O).
//
// Os nomes deste arquivo são contrato (ADR 0006): mudá-los quebra execuções em andamento e clientes
// que falam com a fábrica pela API do Temporal. Os payloads trafegam em JSON com os nomes das tags.
package domain

// Task queues.
const (
	// FilaOrquestracao atende só workflows: não precisa de credenciais nem de toolchains.
	FilaOrquestracao = "chronos-orquestracao"
	FilaClaude       = "ia-claude"
	FilaCodex        = "ia-codex"
	FilaGemini       = "ia-gemini"
	// FilaOps atende a operação da fábrica (ADR 0011): precisa do Docker e do Telegram, nunca de CLI de IA.
	FilaOps = "chronos-ops"
)

// Workflow types.
const (
	WorkflowStory        = "StoryWorkflow"
	WorkflowSprint       = "SprintWorkflow"
	WorkflowOnboarding   = "OnboardingProjetoWorkflow"
	WorkflowPlanejamento = "PlanejamentoWorkflow"
	WorkflowAnaliseIssue = "AnaliseIssueWorkflow"
	WorkflowOperacao     = "OperacaoWorkflow"
)

// Activities.
const (
	AtividadeCarregarPerfil         = "CarregarPerfil"
	AtividadeDetectarEcossistema    = "DetectarEcossistema"
	AtividadeGravarPerfil           = "GravarPerfil"
	AtividadePrepararWorktree       = "PrepararWorktree"
	AtividadeExecutarSkill          = "ExecutarSkill"
	AtividadePublicarRamo           = "PublicarRamo"
	AtividadeExecutarVerificacoes   = "ExecutarVerificacoes"
	AtividadeAtualizarComBase       = "AtualizarComBase"
	AtividadeIntegrarWorktree       = "IntegrarWorktree"
	AtividadeRemoverWorktree        = "RemoverWorktree"
	AtividadeSelecionarProximaStory = "SelecionarProximaStory"
	AtividadeAtualizarStatusStory   = "AtualizarStatusStory"
	AtividadeReabrirStory           = "ReabrirStory"
	AtividadeRegistrarAdiados       = "RegistrarAdiados"
	AtividadeGerarGrafo             = "GerarGrafo"
	AtividadeLerIssue               = "LerIssue"
	AtividadeRedigirAnaliseIssue    = "RedigirAnaliseIssue"
	AtividadeComentarIssue          = "ComentarIssue"
	AtividadePrepararAtaque         = "PrepararAtaque"
	AtividadeVarrerAlvos            = "VarrerAlvos"
	AtividadeDispararRequisicoes    = "DispararRequisicoes"
	AtividadeDerrubarAmbiente       = "DerrubarAmbiente"

	// Fila chronos-ops.
	AtividadeNotificarPendencias  = "NotificarPendencias"
	AtividadeFazerBackup          = "FazerBackup"
	AtividadeColetarLogs          = "ColetarLogs"
	AtividadeRegistrarDiagnostico = "RegistrarDiagnostico"
	AtividadeAvisar               = "Avisar"
)

// Signals e queries.
const (
	SinalDecidir           = "decidir"
	SinalAlterarRoteamento = "alterarRoteamento"
	ConsultaEstado         = "estado"
)

// Search attributes do contrato de acompanhamento (ADR 0005).
const (
	AtributoSquad      = "Squad"
	AtributoPais       = "Pais"
	AtributoProjeto    = "Projeto"
	AtributoComponente = "Componente"
	AtributoStory      = "Story"
	AtributoEtapa      = "Etapa"
)

// Valores de Etapa (ADR 0005).
const (
	EtapaOnboarding       = "onboarding"
	EtapaAnalise          = "analise"
	EtapaPlanejamento     = "planejamento"
	EtapaSolucao          = "solucao"
	EtapaImplementacao    = "implementacao"
	EtapaVerificacao      = "verificacao"
	EtapaRevisao          = "revisao"
	EtapaAguardandoHumano = "aguardando-humano"
	EtapaIntegracao       = "integracao"
	EtapaConcluida        = "concluida"
	EtapaDevolvida        = "devolvida"
	EtapaFalhou           = "falhou"
	// EtapaOperacao só aparece na query `estado` do OperacaoWorkflow: ele não é entrega e não publica o
	// search attribute Etapa, para não ficar parado no quadro nem distorcer as métricas de fluxo (ADR 0011).
	EtapaOperacao = "operacao"
)

// Ações do signal `decidir`.
const (
	AcaoAprovar  = "aprovar"  // segue adiante com o que existe
	AcaoRetomar  = "retomar"  // tenta de novo; Comentario vira instrução para a IA
	AcaoDevolver = "devolver" // encerra e devolve o trabalho ao backlog
)

// Tipos de erro de aplicação que não adianta repetir.
const (
	ErroEntradaInvalida = "EntradaInvalida"
	ErroPerfilAusente   = "PerfilAusente"
	ErroPerfilInvalido  = "PerfilInvalido"
	ErroConflito        = "ConflitoDeIntegracao"
	ErroCLIAusente      = "CLIAusente"
	ErroRepositorio     = "RepositorioInvalido"
	ErroAmbienteAtaque  = "AmbienteDeAtaque"
	ErroSemTelegram     = "TelegramNaoConfigurado"
)

// Skills BMAD que a fábrica executa.
const (
	SkillBuildAuto  = "bmad-build-auto"
	SkillCodeReview = "bmad-code-review"
)

// Modos de integração.
const (
	IntegracaoAuto  = ""      // PR se houver remoto `origin` e a CLI `gh`; senão merge local
	IntegracaoMerge = "merge" // fast-forward local do branch base
	IntegracaoPR    = "pr"    // push do ramo e pull request
)

// Contexto identifica o produto e a squad; vira search attributes em todo workflow.
type Contexto struct {
	Squad   string `json:"squad"`
	Pais    string `json:"pais"`
	Projeto string `json:"projeto"`
	// Repositorio é um caminho local (na máquina do worker) ou uma URL Git que o worker clona.
	Repositorio string `json:"repositorio"`
}

// Roteamento diz qual fila (CLI) executa cada tipo de passo. Pode mudar em execução via signal.
type Roteamento struct {
	Planejamento  string `json:"planejamento,omitempty"`
	Implementacao string `json:"implementacao,omitempty"`
	Revisao       string `json:"revisao,omitempty"`
	// PermitirMesmaCLI desliga a segregação de funções (revisão por CLI diferente da implementação).
	PermitirMesmaCLI bool `json:"permitirMesmaCli,omitempty"`
}

// Decisao é o payload do signal `decidir`.
type Decisao struct {
	Acao       string `json:"acao"`
	Comentario string `json:"comentario,omitempty"`
	Autor      string `json:"autor,omitempty"`
	// Conteudo substitui a proposta em análise (ex.: o projeto.yaml editado no onboarding).
	Conteudo string `json:"conteudo,omitempty"`
}

// Pendencia descreve o que o workflow espera de uma pessoa.
type Pendencia struct {
	Motivo   string   `json:"motivo"`
	Detalhe  string   `json:"detalhe,omitempty"`
	Opcoes   []string `json:"opcoes"`
	Proposta string   `json:"proposta,omitempty"`
}

// Evento é uma linha do histórico resumido devolvido pela query `estado`.
type Evento struct {
	Quando  string `json:"quando"`
	Etapa   string `json:"etapa"`
	Resumo  string `json:"resumo"`
	Detalhe string `json:"detalhe,omitempty"`
}

// Estado é a resposta da query `estado`.
type Estado struct {
	Etapa      string     `json:"etapa"`
	Iteracao   int        `json:"iteracao,omitempty"`
	Limite     int        `json:"limite,omitempty"`
	Ramo       string     `json:"ramo,omitempty"`
	Worktree   string     `json:"worktree,omitempty"`
	Roteamento Roteamento `json:"roteamento"`
	Pendencia  *Pendencia `json:"pendencia,omitempty"`
	Historico  []Evento   `json:"historico,omitempty"`
}

// --- StoryWorkflow ---

// EntradaStory é a entrada do StoryWorkflow.
type EntradaStory struct {
	Contexto
	// Story é o id da story (stories.yaml) ou a chave do sprint-status.yaml.
	Story  string `json:"story"`
	Titulo string `json:"titulo,omitempty"`
	// PastaSpec ativa o despacho pasta+id do bmad-build-auto (pasta com SPEC.md e stories.yaml).
	PastaSpec string `json:"pastaSpec,omitempty"`
	// ArquivoSpec aponta um spec de story já existente.
	ArquivoSpec string `json:"arquivoSpec,omitempty"`
	// ArquivoSprint é o sprint-status.yaml a atualizar quando a story concluir.
	ArquivoSprint string `json:"arquivoSprint,omitempty"`
	// Componentes limita os gates; vazio deixa a fábrica descobrir pelos arquivos alterados.
	Componentes []string `json:"componentes,omitempty"`
	// Instrucoes é texto livre repassado à implementação (invoke_dev_with).
	Instrucoes      string     `json:"instrucoes,omitempty"`
	Roteamento      Roteamento `json:"roteamento"`
	LimiteIteracoes int        `json:"limiteIteracoes,omitempty"`
	Integracao      string     `json:"integracao,omitempty"`
	// OrcamentoUSD é o teto de custo da story em USD; zero é sem teto. Atingido o teto, a story pausa
	// antes da próxima execução de IA. Só soma o custo das CLIs que o informam (não Codex e Gemini).
	OrcamentoUSD float64 `json:"orcamentoUsd,omitempty"`
}

// ResultadoStory é o retorno do StoryWorkflow.
type ResultadoStory struct {
	Story     string       `json:"story"`
	Etapa     string       `json:"etapa"`
	Ramo      string       `json:"ramo,omitempty"`
	Commit    string       `json:"commit,omitempty"`
	URLPR     string       `json:"urlPr,omitempty"`
	Iteracoes int          `json:"iteracoes"`
	Motivo    string       `json:"motivo,omitempty"`
	Adiados   []ItemAdiado `json:"adiados,omitempty"`
}

// --- SprintWorkflow ---

// EntradaSprint é a entrada do SprintWorkflow.
type EntradaSprint struct {
	Contexto
	PastaSpec       string     `json:"pastaSpec,omitempty"`
	ArquivoSprint   string     `json:"arquivoSprint,omitempty"`
	Roteamento      Roteamento `json:"roteamento"`
	LimiteIteracoes int        `json:"limiteIteracoes,omitempty"`
	Integracao      string     `json:"integracao,omitempty"`
	// OrcamentoUSD é o teto de custo repassado a cada story (ver EntradaStory); zero é sem teto.
	OrcamentoUSD float64 `json:"orcamentoUsd,omitempty"`
	// MaximoStories limita quantas stories esta execução despacha; 0 é sem limite.
	MaximoStories int `json:"maximoStories,omitempty"`
	// Progresso é o estado carregado por continue-as-new.
	Progresso ProgressoSprint `json:"progresso,omitempty"`
}

// ProgressoSprint acumula o que já foi feito.
type ProgressoSprint struct {
	Concluidas []string     `json:"concluidas,omitempty"`
	Devolvidas []string     `json:"devolvidas,omitempty"`
	Adiados    []ItemAdiado `json:"adiados,omitempty"`
}

// ResultadoSprint é o retorno do SprintWorkflow.
type ResultadoSprint struct {
	Etapa string `json:"etapa"`
	ProgressoSprint
	Motivo string `json:"motivo,omitempty"`
}

// --- OnboardingProjetoWorkflow ---

// EntradaOnboarding é a entrada do OnboardingProjetoWorkflow.
type EntradaOnboarding struct {
	Contexto
	Roteamento Roteamento `json:"roteamento"`
	Integracao string     `json:"integracao,omitempty"`
}

// ResultadoOnboarding é o retorno do OnboardingProjetoWorkflow.
type ResultadoOnboarding struct {
	Etapa    string   `json:"etapa"`
	Arquivos []string `json:"arquivos,omitempty"`
	Commit   string   `json:"commit,omitempty"`
	URLPR    string   `json:"urlPr,omitempty"`
	Motivo   string   `json:"motivo,omitempty"`
}

// --- PlanejamentoWorkflow ---

// PassoPlanejamento é um skill das fases 1 a 3, com aprovação humana ao final.
type PassoPlanejamento struct {
	Etapa string `json:"etapa"`
	Skill string `json:"skill"`
	// SemAprovacao segue para o próximo passo sem pausar.
	SemAprovacao bool `json:"semAprovacao,omitempty"`
}

// EntradaPlanejamento é a entrada do PlanejamentoWorkflow.
type EntradaPlanejamento struct {
	Contexto
	// Briefing é a ideia ou o material de partida (texto ou caminhos de arquivos no repositório).
	Briefing string `json:"briefing"`
	// Passos substitui a sequência padrão (PassosPadrao).
	Passos     []PassoPlanejamento `json:"passos,omitempty"`
	ComUX      bool                `json:"comUx,omitempty"`
	Roteamento Roteamento          `json:"roteamento"`
	Integracao string              `json:"integracao,omitempty"`
}

// ResultadoPlanejamento é o retorno do PlanejamentoWorkflow.
type ResultadoPlanejamento struct {
	Etapa      string   `json:"etapa"`
	Concluidos []string `json:"concluidos,omitempty"`
	Commit     string   `json:"commit,omitempty"`
	URLPR      string   `json:"urlPr,omitempty"`
	Motivo     string   `json:"motivo,omitempty"`
}

// PassosPadrao devolve as fases 1 a 3 de docs/squad/README.md.
func PassosPadrao(comUX bool) []PassoPlanejamento {
	ps := []PassoPlanejamento{
		{Etapa: EtapaAnalise, Skill: "bmad-product-brief"},
		{Etapa: EtapaPlanejamento, Skill: "bmad-prd"},
	}
	if comUX {
		ps = append(ps, PassoPlanejamento{Etapa: EtapaPlanejamento, Skill: "bmad-ux"})
	}
	return append(ps,
		PassoPlanejamento{Etapa: EtapaSolucao, Skill: "bmad-architecture"},
		PassoPlanejamento{Etapa: EtapaSolucao, Skill: "bmad-create-epics-and-stories"},
		PassoPlanejamento{Etapa: EtapaSolucao, Skill: "bmad-sprint-planning", SemAprovacao: true},
	)
}

// --- Activities ---

// EntradaRepositorio é a entrada das activities que só precisam localizar o repositório.
type EntradaRepositorio struct {
	Repositorio string `json:"repositorio"`
	Projeto     string `json:"projeto"`
}

// ComponentePerfil é o que o workflow precisa saber de um componente (nada sobre linguagem).
type ComponentePerfil struct {
	ID       string `json:"id"`
	Caminho  string `json:"caminho"`
	Ambiente string `json:"ambiente,omitempty"`
}

// ResumoPerfil é a saída de CarregarPerfil.
type ResumoPerfil struct {
	Projeto         string             `json:"projeto"`
	Componentes     []ComponentePerfil `json:"componentes"`
	LimiteIteracoes int                `json:"limiteIteracoes"`
	BranchBase      string             `json:"branchBase"`
}

// Problema é um achado de validação do perfil.
type Problema struct {
	Erro     bool   `json:"erro"`
	Mensagem string `json:"mensagem"`
}

// SaidaDeteccao é a saída de DetectarEcossistema.
type SaidaDeteccao struct {
	// PerfilExistente indica que o repositório já tem .chronos/projeto.yaml; PerfilSugerido traz o conteúdo dele.
	PerfilExistente bool       `json:"perfilExistente"`
	PerfilSugerido  string     `json:"perfilSugerido"`
	Componentes     []string   `json:"componentes,omitempty"`
	Problemas       []Problema `json:"problemas,omitempty"`
	BranchBase      string     `json:"branchBase"`
}

// EntradaGravarPerfil é a entrada de GravarPerfil.
type EntradaGravarPerfil struct {
	Worktree string `json:"worktree"`
	Conteudo string `json:"conteudo"`
}

// SaidaGravarPerfil é a saída de GravarPerfil. Perfil inválido volta em Problemas, sem gravar nada.
type SaidaGravarPerfil struct {
	Gravado   bool       `json:"gravado"`
	Arquivos  []string   `json:"arquivos,omitempty"`
	Problemas []Problema `json:"problemas,omitempty"`
}

// EntradaWorktree é a entrada de PrepararWorktree.
type EntradaWorktree struct {
	Repositorio string `json:"repositorio"`
	Projeto     string `json:"projeto"`
	Ramo        string `json:"ramo"`
	BranchBase  string `json:"branchBase"`
}

// SaidaWorktree é a saída de PrepararWorktree.
type SaidaWorktree struct {
	Caminho    string `json:"caminho"`
	Ramo       string `json:"ramo"`
	BranchBase string `json:"branchBase"`
	// CommitBase é o ponto de onde o ramo partiu; os diffs da story são medidos a partir dele.
	CommitBase string `json:"commitBase"`
}

// EntradaSkill é a entrada de ExecutarSkill.
type EntradaSkill struct {
	Worktree string `json:"worktree"`
	Skill    string `json:"skill"`
	// Prompt é o texto completo enviado à CLI (montado pelo workflow com as funções de prompt.go).
	Prompt string `json:"prompt"`
	// SpecEsperado é um caminho ou glob, relativo ao worktree, do spec em que o skill grava o status.
	SpecEsperado string `json:"specEsperado,omitempty"`
	// SoLeitura roda a CLI sem escrita, sem comandos e sem rede, para prompts com conteúdo de terceiros
	// (issue, resposta de alvo, log). O resultado sai do texto final da CLI. Sem Worktree, a pasta é vazia.
	SoLeitura bool `json:"soLeitura,omitempty"`
}

// Achado é um achado de revisão.
type Achado struct {
	Categoria string `json:"categoria"` // decision-needed | patch | defer
	Titulo    string `json:"titulo"`
	Detalhe   string `json:"detalhe,omitempty"`
	Local     string `json:"local,omitempty"`
}

// ItemAdiado é trabalho adiado por uma implementação ou revisão.
type ItemAdiado struct {
	Story      string `json:"story,omitempty"`
	Resumo     string `json:"resumo"`
	Evidencia  string `json:"evidencia,omitempty"`
	Local      string `json:"local,omitempty"`
	Severidade string `json:"severidade,omitempty"`
}

// Status normalizados de ResultadoSkill.
const (
	StatusConcluido = "concluido" // done / complete / approved
	StatusBloqueado = "bloqueado" // blocked
	StatusMudancas  = "mudancas"  // changes-requested
)

// ResultadoSkill é a saída de ExecutarSkill.
type ResultadoSkill struct {
	Status string `json:"status"`
	Resumo string `json:"resumo,omitempty"`
	// Motivo é a condição de bloqueio informada pelo skill.
	Motivo               string       `json:"motivo,omitempty"`
	ArquivoSpec          string       `json:"arquivoSpec,omitempty"`
	RecomendaNovaRevisao bool         `json:"recomendaNovaRevisao,omitempty"`
	Achados              []Achado     `json:"achados,omitempty"`
	Adiados              []ItemAdiado `json:"adiados,omitempty"`
	// Origem diz de onde o status veio: "arquivo-resultado", "spec" ou "saida".
	Origem          string `json:"origem,omitempty"`
	CLI             string `json:"cli"`
	CodigoSaida     int    `json:"codigoSaida"`
	DuracaoSegundos int    `json:"duracaoSegundos"`
	FimDaSaida      string `json:"fimDaSaida,omitempty"`
	// Consumo é o uso de tokens e custo lido da saída JSON da CLI, um item por modelo. Vazio quando
	// a saída não traz o consumo ou não pôde ser lida (nunca é erro).
	Consumo []ConsumoIA `json:"consumo,omitempty"`
	// Turnos é o número de turnos informado pela CLI, quando ela informa.
	Turnos int `json:"turnos,omitempty"`
	// Reaproveitado diz que o resultado veio do arquivo de uma tentativa anterior: a CLI não rodou agora.
	Reaproveitado bool `json:"reaproveitado,omitempty"`
	// Analise vem da análise de issue; Ataque, de uma rodada do agente atacante.
	Analise *AnaliseIssue `json:"analise,omitempty"`
	Ataque  *RodadaAtaque `json:"ataque,omitempty"`
}

// ConsumoIA é o consumo de um modelo numa execução de CLI de IA. Modelo já vem pronto para rótulo
// (ver ModeloDeRotulo).
type ConsumoIA struct {
	Modelo             string  `json:"modelo"`
	TokensEntrada      int64   `json:"tokensEntrada,omitempty"`
	TokensSaida        int64   `json:"tokensSaida,omitempty"`
	TokensCacheLeitura int64   `json:"tokensCacheLeitura,omitempty"`
	TokensCacheEscrita int64   `json:"tokensCacheEscrita,omitempty"`
	CustoUSD           float64 `json:"custoUsd,omitempty"`
}

// EntradaPublicar é a entrada de PublicarRamo.
type EntradaPublicar struct {
	Worktree string `json:"worktree"`
	Mensagem string `json:"mensagem"`
}

// SaidaPublicar é a saída de PublicarRamo.
type SaidaPublicar struct {
	Commit    string `json:"commit"`
	Criou     bool   `json:"criou"`     // havia mudanças sem commit
	Publicado bool   `json:"publicado"` // o ramo foi enviado ao remoto
}

// EntradaVerificacoes é a entrada de ExecutarVerificacoes.
type EntradaVerificacoes struct {
	Worktree    string   `json:"worktree"`
	Componentes []string `json:"componentes,omitempty"`
	// CommitBase permite descobrir os componentes afetados quando Componentes vem vazio.
	CommitBase string `json:"commitBase,omitempty"`
}

// Status de um gate.
const (
	GateOK     = "ok"
	GateFalhou = "falhou"
	GatePulado = "pulado"
)

// Identificação do resultado que recusa um plano de gates incompleto. Não é gate de pacote: não tem comando.
const (
	ComponenteDoPerfil = "perfil"
	GateConfiguracao   = "configuracao"
)

// ResultadoGate é o resultado de um gate em um componente.
type ResultadoGate struct {
	Componente  string `json:"componente"`
	Gate        string `json:"gate"`
	Comando     string `json:"comando"`
	Obrigatorio bool   `json:"obrigatorio"`
	Status      string `json:"status"`
	Saida       string `json:"saida,omitempty"`
	DuracaoMs   int64  `json:"duracaoMs"`
}

// SaidaVerificacoes é a saída de ExecutarVerificacoes.
type SaidaVerificacoes struct {
	Aprovado    bool            `json:"aprovado"`
	Componentes []string        `json:"componentes"`
	Gates       []ResultadoGate `json:"gates"`
}

// EntradaIntegracao é a entrada de AtualizarComBase, IntegrarWorktree e RemoverWorktree.
type EntradaIntegracao struct {
	Repositorio string `json:"repositorio"`
	Projeto     string `json:"projeto"`
	Worktree    string `json:"worktree"`
	Ramo        string `json:"ramo"`
	BranchBase  string `json:"branchBase"`
	Modo        string `json:"modo,omitempty"`
	Titulo      string `json:"titulo,omitempty"`
	Corpo       string `json:"corpo,omitempty"`
}

// SaidaAtualizacao é a saída de AtualizarComBase.
type SaidaAtualizacao struct {
	// Mudou indica que o branch base tinha commits novos, agora incorporados ao ramo.
	Mudou    bool   `json:"mudou"`
	Conflito bool   `json:"conflito"`
	Detalhe  string `json:"detalhe,omitempty"`
	Commit   string `json:"commit"`
}

// SaidaIntegracao é a saída de IntegrarWorktree.
type SaidaIntegracao struct {
	Modo   string `json:"modo"`
	Commit string `json:"commit"`
	URLPR  string `json:"urlPr,omitempty"`
}

// EntradaSelecao é a entrada de SelecionarProximaStory.
type EntradaSelecao struct {
	Repositorio   string   `json:"repositorio"`
	Projeto       string   `json:"projeto"`
	BranchBase    string   `json:"branchBase"`
	PastaSpec     string   `json:"pastaSpec,omitempty"`
	ArquivoSprint string   `json:"arquivoSprint,omitempty"`
	Ignorar       []string `json:"ignorar,omitempty"`
}

// StorySelecionada descreve a próxima story a despachar.
type StorySelecionada struct {
	ID               string `json:"id"`
	Titulo           string `json:"titulo,omitempty"`
	PastaSpec        string `json:"pastaSpec,omitempty"`
	ArquivoSpec      string `json:"arquivoSpec,omitempty"`
	ArquivoSprint    string `json:"arquivoSprint,omitempty"`
	Instrucoes       string `json:"instrucoes,omitempty"`
	PausarAoConcluir bool   `json:"pausarAoConcluir,omitempty"`
}

// SaidaSelecao é a saída de SelecionarProximaStory.
type SaidaSelecao struct {
	Encontrada bool             `json:"encontrada"`
	Story      StorySelecionada `json:"story"`
	Pendentes  int              `json:"pendentes"`
	// Bloqueadas lista stories com status `blocked`, que precisam de uma pessoa.
	Bloqueadas []string `json:"bloqueadas,omitempty"`
}

// EntradaStatusStory é a entrada de AtualizarStatusStory e ReabrirStory.
type EntradaStatusStory struct {
	Worktree      string `json:"worktree"`
	ArquivoSprint string `json:"arquivoSprint,omitempty"`
	ArquivoSpec   string `json:"arquivoSpec,omitempty"`
	Chave         string `json:"chave,omitempty"`
	Status        string `json:"status,omitempty"`
}

// EntradaAdiados é a entrada de RegistrarAdiados.
type EntradaAdiados struct {
	Worktree string       `json:"worktree"`
	Story    string       `json:"story"`
	Itens    []ItemAdiado `json:"itens"`
}

// SaidaArquivo é a saída das activities que só alteram um arquivo.
type SaidaArquivo struct {
	Alterado bool   `json:"alterado"`
	Arquivo  string `json:"arquivo,omitempty"`
}
