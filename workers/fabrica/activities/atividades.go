// Package activities implementa os efeitos colaterais da fábrica: Git, CLIs de IA, gates e arquivos do produto.
//
// Todas as activities são idempotentes: caminhos e nomes de ramo são determinísticos, e repetir
// uma chamada encontra o trabalho já feito em vez de refazê-lo.
package activities

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// Atividades guarda a configuração de um worker de fila `ia-<cli>`.
type Atividades struct {
	// CLI é a CLI de IA desta fila: claude, codex ou gemini.
	CLI string
	Git adapters.Git
	// DirPacotes tem os pacotes de ecossistema da fábrica (CHRONOS_HOME/ecossistemas).
	DirPacotes string
}

// Registro é o que um worker (ou o ambiente de teste do SDK) oferece para publicar activities.
type Registro interface {
	RegisterActivityWithOptions(a interface{}, options activity.RegisterOptions)
}

// Registrar publica as activities com os nomes do contrato (ADR 0006).
func (a *Atividades) Registrar(w Registro) {
	for nome, fn := range map[string]any{
		domain.AtividadeCarregarPerfil:         a.CarregarPerfil,
		domain.AtividadeDetectarEcossistema:    a.DetectarEcossistema,
		domain.AtividadeGravarPerfil:           a.GravarPerfil,
		domain.AtividadePrepararWorktree:       a.PrepararWorktree,
		domain.AtividadeExecutarSkill:          a.ExecutarSkill,
		domain.AtividadePublicarRamo:           a.PublicarRamo,
		domain.AtividadeExecutarVerificacoes:   a.ExecutarVerificacoes,
		domain.AtividadeAtualizarComBase:       a.AtualizarComBase,
		domain.AtividadeIntegrarWorktree:       a.IntegrarWorktree,
		domain.AtividadeRemoverWorktree:        a.RemoverWorktree,
		domain.AtividadeSelecionarProximaStory: a.SelecionarProximaStory,
		domain.AtividadeAtualizarStatusStory:   a.AtualizarStatusStory,
		domain.AtividadeReabrirStory:           a.ReabrirStory,
		domain.AtividadeRegistrarAdiados:       a.RegistrarAdiados,
		domain.AtividadeGerarGrafo:             a.GerarGrafo,
		domain.AtividadeLerIssue:               a.LerIssue,
		domain.AtividadeRedigirAnaliseIssue:    a.RedigirAnaliseIssue,
		domain.AtividadeComentarIssue:          a.ComentarIssue,
		domain.AtividadePrepararAtaque:         a.PrepararAtaque,
		domain.AtividadeVarrerAlvos:            a.VarrerAlvos,
		domain.AtividadeDispararRequisicoes:    a.DispararRequisicoes,
		domain.AtividadeDerrubarAmbiente:       a.DerrubarAmbiente,
	} {
		w.RegisterActivityWithOptions(fn, activity.RegisterOptions{Name: nome})
	}
}

// definitivo marca um erro que não adianta repetir.
func definitivo(tipo string, err error) error {
	return temporal.NewNonRetryableApplicationError(err.Error(), tipo, err)
}

// pulso envia heartbeat se a chamada vier de uma activity (nos testes diretos não há contexto de activity).
func pulso(ctx context.Context, detalhes ...any) {
	if activity.IsActivity(ctx) {
		activity.RecordHeartbeat(ctx, detalhes...)
	}
}

// pacotesDoProduto lê os pacotes fixados no produto (.chronos/ecossistemas) ou, se não houver, os da fábrica.
func (a *Atividades) pacotesDoProduto(raiz string) ([]ecossistema.Pacote, error) {
	if ps, err := ecossistema.Carregar(perfil.DirPacotes(raiz)); err == nil && len(ps) > 0 {
		return ps, nil
	}
	ps, err := ecossistema.Carregar(a.DirPacotes)
	if err != nil {
		return nil, err
	}
	if len(ps) == 0 {
		return nil, errors.New("nenhum pacote de ecossistema em " + a.DirPacotes)
	}
	return ps, nil
}

// dentro resolve um caminho relativo ao worktree e recusa o que escapar dele.
func dentro(raiz, relativo string) (string, error) {
	abs := filepath.Join(raiz, filepath.FromSlash(relativo))
	rel, err := filepath.Rel(raiz, abs)
	if err != nil || rel == ".." || len(rel) > 2 && rel[:3] == ".."+string(filepath.Separator) || filepath.IsAbs(relativo) {
		return "", errors.New("caminho fora do worktree: " + relativo)
	}
	return abs, nil
}

func existe(caminho string) bool {
	_, err := os.Stat(caminho)
	return err == nil
}
