package painel

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"time"
)

const (
	limitePendencias   = 50 // pendências com detalhe; o resto só entra na contagem
	consultasParalelas = 8
	eventoAguardando   = "fabrica.evento.aguardando"

	// ConsultaPendentes acha as execuções paradas à espera de uma pessoa.
	ConsultaPendentes = `Etapa = "aguardando-humano" AND ExecutionStatus = "Running"`
	consultaOperacao  = `WorkflowId = "` + IDOperacao + `" AND ExecutionStatus = "Running"`
)

// Pendencia é uma execução que espera a decisão de uma pessoa, com o que ela precisa para decidir.
type Pendencia struct {
	Execucao Execucao  `json:"execucao"`
	Motivo   string    `json:"motivo,omitempty"` // código fabrica.motivo.*
	Detalhe  string    `json:"detalhe,omitempty"`
	Proposta string    `json:"proposta,omitempty"`
	Opcoes   []string  `json:"opcoes,omitempty"`
	Desde    time.Time `json:"desde"`
	// SemResposta marca a pendência cujo estado o worker não devolveu: só se sabe que ela existe.
	SemResposta bool `json:"semResposta,omitempty"`
}

// ProgressoOperacao é o resultado do backup e da análise de logs (contrato do OperacaoWorkflow, ADR 0011).
type ProgressoOperacao struct {
	UltimoBackup  time.Time `json:"ultimoBackup"`
	ArquivoBackup string    `json:"arquivoBackup,omitempty"`
	FalhaBackup   string    `json:"falhaBackup,omitempty"`
	UltimosLogs   time.Time `json:"ultimosLogs"`
	Relatorio     string    `json:"relatorio,omitempty"`
	Erros         int       `json:"erros"`
	Avisos        int       `json:"avisos"`
	FalhaLogs     string    `json:"falhaLogs,omitempty"`
}

// EstadoOperacao diz se a operação está ligada; Progresso é nil se o worker não o devolveu.
type EstadoOperacao struct {
	Ligada    bool               `json:"ligada"`
	Progresso *ProgressoOperacao `json:"progresso,omitempty"`
}

// RespostaPendencias é o corpo de /api/pendencias.
type RespostaPendencias struct {
	Pendencias []Pendencia     `json:"pendencias"`
	Mais       int             `json:"mais,omitempty"` // pendências além do limite
	Operacao   *EstadoOperacao `json:"operacao,omitempty"`
	Erro       string          `json:"erro,omitempty"`
}

// estadoConsultado é a parte da query `estado` que o painel usa.
type estadoConsultado struct {
	Pendencia *struct {
		Motivo   string   `json:"motivo"`
		Detalhe  string   `json:"detalhe"`
		Proposta string   `json:"proposta"`
		Opcoes   []string `json:"opcoes"`
	} `json:"pendencia"`
	Historico []struct {
		Quando time.Time `json:"quando"`
		Resumo string    `json:"resumo"`
	} `json:"historico"`
	Operacao *ProgressoOperacao `json:"operacao"`
}

// detalhar pergunta à execução o que ela espera. Devolve false se ela já foi decidida desde a listagem.
func (c Cliente) detalhar(ctx context.Context, e Execucao) (Pendencia, bool) {
	p := Pendencia{Execucao: e, Desde: e.Inicio}
	var est estadoConsultado
	if err := c.Consultar(ctx, e.WorkflowID, ConsultaEstado, &est); err != nil {
		p.SemResposta = true
		return p, true
	}
	if est.Pendencia == nil {
		return p, false
	}
	p.Motivo, p.Detalhe, p.Proposta, p.Opcoes = est.Pendencia.Motivo, est.Pendencia.Detalhe, est.Pendencia.Proposta, est.Pendencia.Opcoes
	for _, h := range est.Historico {
		if h.Resumo == eventoAguardando {
			p.Desde = h.Quando
		}
	}
	return p, true
}

// Pendencias lista o que espera decisão, da mais antiga para a mais nova, e quantas ficaram além do limite.
func (c Cliente) Pendencias(ctx context.Context) ([]Pendencia, int, error) {
	es, err := c.Listar(ctx, ConsultaPendentes, 200)
	if err != nil {
		return nil, 0, err
	}
	reais := es[:0:0]
	for _, e := range es {
		if !e.Demo {
			reais = append(reais, e)
		}
	}
	sort.SliceStable(reais, func(i, j int) bool { return reais[i].Inicio.Before(reais[j].Inicio) })
	mais := max(0, len(reais)-limitePendencias)
	reais = reais[:len(reais)-mais]

	todas, esperam := make([]Pendencia, len(reais)), make([]bool, len(reais))
	vagas := make(chan struct{}, consultasParalelas)
	var wg sync.WaitGroup
	for i, e := range reais {
		wg.Add(1)
		go func() {
			defer wg.Done()
			vagas <- struct{}{}
			defer func() { <-vagas }()
			todas[i], esperam[i] = c.detalhar(ctx, e)
		}()
	}
	wg.Wait()
	out := []Pendencia{}
	for i, p := range todas {
		if esperam[i] {
			out = append(out, p)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Desde.Before(out[j].Desde) })
	return out, mais, nil
}

// Operacao lê o estado do OperacaoWorkflow, se houver um em andamento.
func (c Cliente) Operacao(ctx context.Context) (*EstadoOperacao, error) {
	es, err := c.Listar(ctx, consultaOperacao, 1)
	if err != nil {
		return nil, err
	}
	if len(es) == 0 {
		return &EstadoOperacao{}, nil
	}
	var est estadoConsultado
	if err := c.Consultar(ctx, IDOperacao, ConsultaEstado, &est); err != nil {
		return &EstadoOperacao{Ligada: true}, nil
	}
	return &EstadoOperacao{Ligada: true, Progresso: est.Operacao}, nil
}

// pendencias responde em até 7 s: sem worker, as consultas não voltam e os itens saem sem o detalhe.
func (s *Servidor) pendencias(w http.ResponseWriter, r *http.Request) {
	ctx, cancelar := context.WithTimeout(r.Context(), 7*time.Second)
	defer cancelar()
	resp := RespostaPendencias{Pendencias: []Pendencia{}}
	var errO error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		resp.Operacao, errO = s.Cliente.Operacao(ctx)
	}()
	ps, mais, errP := s.Cliente.Pendencias(ctx)
	wg.Wait()
	if errP == nil {
		resp.Pendencias, resp.Mais = ps, mais
	}
	for _, err := range []error{errP, errO} {
		if err != nil {
			resp.Erro = err.Error()
			break
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(resp)
}
