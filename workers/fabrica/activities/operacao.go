package activities

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"

	"squad-chronos/comum/i18n"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// LeitorPendencias lista o que espera uma pessoa (adapters.Visibilidade em produção).
type LeitorPendencias interface {
	Pendencias(ctx context.Context) ([]domain.PendenciaAberta, error)
}

// Operacao atende a fila chronos-ops: Telegram, backup e logs do ambiente local. Não roda IA.
type Operacao struct {
	Home       string // CHRONOS_HOME da instalação
	Pendencias LeitorPendencias
	// BaseTelegram troca o endereço da API nos testes.
	BaseTelegram string
}

// Registrar publica as activities da operação com os nomes do contrato (ADR 0011).
func (o *Operacao) Registrar(w Registro) {
	for nome, fn := range map[string]any{
		domain.AtividadeNotificarPendencias:  o.NotificarPendencias,
		domain.AtividadeFazerBackup:          o.FazerBackup,
		domain.AtividadeColetarLogs:          o.ColetarLogs,
		domain.AtividadeRegistrarDiagnostico: o.RegistrarDiagnostico,
		domain.AtividadeAvisar:               o.Avisar,
	} {
		w.RegisterActivityWithOptions(fn, activity.RegisterOptions{Name: nome})
	}
}

func (o *Operacao) telegram() (adapters.Telegram, error) {
	t, err := adapters.LerTelegram(o.Home)
	if errors.Is(err, adapters.ErroSemTelegram) {
		return t, definitivo(domain.ErroSemTelegram, err)
	}
	t.Base = o.BaseTelegram
	return t, err
}

// NotificarPendencias avisa uma vez cada pausa nova. A entrega é "pelo menos uma vez": se o worker cair
// entre o envio e a resposta, o aviso se repete.
func (o *Operacao) NotificarPendencias(ctx context.Context, in domain.EntradaNotificar) (domain.SaidaNotificar, error) {
	t, err := o.telegram()
	if err != nil {
		return domain.SaidaNotificar{}, err
	}
	ps, err := o.Pendencias.Pendencias(ctx)
	if err != nil {
		return domain.SaidaNotificar{}, err
	}
	var out domain.SaidaNotificar
	for _, p := range ps {
		if slices.Contains(in.Notificadas, p.Chave()) {
			out.Notificadas = append(out.Notificadas, p.Chave())
			continue
		}
		if p.Desde == "" { // a query falhou agora: se esta execução já foi avisada, não repete
			if i := slices.IndexFunc(in.Notificadas, func(c string) bool { return strings.HasPrefix(c, p.Chave()) }); i >= 0 {
				out.Notificadas = append(out.Notificadas, in.Notificadas[i])
				continue
			}
		}
		if err := t.Enviar(ctx, textoPendencia(p)); err != nil {
			out.Falha = err.Error()
			continue
		}
		out.Enviadas++
		out.Notificadas = append(out.Notificadas, p.Chave())
	}
	return out, nil
}

// Avisar manda ao Telegram a mensagem de um código do catálogo.
func (o *Operacao) Avisar(ctx context.Context, in domain.EntradaAviso) error {
	t, err := o.telegram()
	if err != nil {
		return err
	}
	return t.Enviar(ctx, i18n.T("fabrica.ops.aviso", i18n.T(in.Codigo))+"\nchronos fabrica estado "+domain.IDWorkflowOperacao)
}

func textoPendencia(p domain.PendenciaAberta) string {
	motivo := i18n.T("fabrica.ops.sem_motivo")
	if p.Motivo != "" {
		motivo = i18n.T(p.Motivo)
	}
	linhas := []string{i18n.T("fabrica.ops.pendencia"), i18n.T("fabrica.ops.pendencia_projeto", p.Projeto)}
	if p.Story != "" {
		linhas = append(linhas, i18n.T("fabrica.ops.pendencia_story", p.Story))
	}
	linhas = append(linhas, motivo, "", "chronos fabrica estado "+p.WorkflowID)
	if len(p.Opcoes) > 0 {
		linhas = append(linhas, "chronos fabrica decidir "+p.WorkflowID+" "+strings.Join(p.Opcoes, "|"))
	}
	return strings.Join(linhas, "\n")
}

// compose monta a chamada do docker compose da instalação, como o `chronos up`.
func (o *Operacao) compose(args ...string) ([]string, error) {
	arq, env := filepath.Join(o.Home, "infra", "temporal", "docker-compose.yml"), filepath.Join(o.Home, ".env")
	if !existe(arq) || !existe(env) {
		return nil, definitivo(domain.ErroEntradaInvalida, errors.New("não há instalação local em "+o.Home))
	}
	if !adapters.Existe("docker") {
		return nil, definitivo(domain.ErroCLIAusente, errors.New("docker não encontrado neste worker"))
	}
	return append([]string{"compose", "-f", arq, "--env-file", env}, args...), nil
}

const (
	prefixoBackup = "chronos-"
	sufixoBackup  = ".sql.gz"
	// fimDoDump é a última linha útil do pg_dumpall: sem ela, a cópia está pela metade.
	fimDoDump = "PostgreSQL database cluster dump complete"
)

// DirBackups devolve a pasta dos backups.
func DirBackups(home string) string { return filepath.Join(home, "backups") }

// FazerBackup copia os bancos do Temporal local (histórico e visibilidade) e mantém só os mais novos.
// O arquivo só ganha o nome final depois de conferido, então um backup listado está completo.
func (o *Operacao) FazerBackup(ctx context.Context, in domain.EntradaBackup) (domain.SaidaBackup, error) {
	args, err := o.compose("exec", "-T", "postgresql", "pg_dumpall", "-U", "temporal")
	if err != nil {
		return domain.SaidaBackup{}, err
	}
	dir := DirBackups(o.Home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return domain.SaidaBackup{}, err
	}
	tmp, err := os.CreateTemp(dir, ".parcial-*") // criado com 0600
	if err != nil {
		return domain.SaidaBackup{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	gz, fim := gzip.NewWriter(tmp), &finalDoFluxo{}
	saida, err := adapters.Rodar(ctx, adapters.Execucao{
		Dir: o.Home, Nome: "docker", Args: args, Stdout: io.MultiWriter(gz, fim),
		Pulso: func(d time.Duration) { pulso(ctx, int(d.Seconds())) },
	})
	if err != nil {
		return domain.SaidaBackup{}, err
	}
	if saida.Codigo != 0 {
		return domain.SaidaBackup{}, fmt.Errorf("pg_dumpall terminou com código %d: %s", saida.Codigo, domain.Cauda(saida.Saida, 1000))
	}
	if !bytes.Contains(fim.b, []byte(fimDoDump)) {
		return domain.SaidaBackup{}, errors.New("backup incompleto: o pg_dumpall não chegou ao fim")
	}
	if err := errors.Join(gz.Close(), tmp.Sync()); err != nil {
		return domain.SaidaBackup{}, err
	}
	info, err := tmp.Stat()
	if err != nil {
		return domain.SaidaBackup{}, err
	}
	destino := filepath.Join(dir, prefixoBackup+time.Now().UTC().Format("20060102T150405Z")+sufixoBackup)
	if err := errors.Join(tmp.Close(), os.Rename(tmp.Name(), destino)); err != nil {
		return domain.SaidaBackup{}, err
	}
	out := domain.SaidaBackup{Arquivo: destino, Bytes: info.Size()}
	// O nome tem a data em ordem alfabética. Só entram arquivos criados por esta activity.
	todos, _ := filepath.Glob(filepath.Join(dir, prefixoBackup+"*"+sufixoBackup))
	sort.Strings(todos)
	for _, velho := range todos[:max(0, len(todos)-max(1, in.Manter))] {
		if os.Remove(velho) == nil {
			out.Removidos++
		}
	}
	return out, nil
}

// finalDoFluxo guarda o fim do que foi escrito.
type finalDoFluxo struct{ b []byte }

func (f *finalDoFluxo) Write(p []byte) (int, error) {
	f.b = append(f.b, p...)
	if n := len(f.b); n > 4096 {
		f.b = append([]byte(nil), f.b[n-4096:]...)
	}
	return len(p), nil
}

// ArquivoLogWorker é onde o worker com a operação ligada também grava o próprio log.
func ArquivoLogWorker(home string) string { return filepath.Join(home, "logs", "chronos-worker.log") }

// ColetarLogs agrupa erros e avisos do ambiente local e do worker no período, com segredos mascarados.
func (o *Operacao) ColetarLogs(ctx context.Context, in domain.EntradaLogs) (domain.ResumoLogs, error) {
	args, err := o.compose("logs", "--no-color", "--since", strconv.Itoa(max(1, in.Horas))+"h")
	if err != nil {
		return domain.ResumoLogs{}, err
	}
	var ag domain.Agrupador
	servicos := &porLinha{fn: func(l string) {
		fonte, resto, ok := strings.Cut(l, "|") // `temporal-1  | mensagem`
		if !ok {
			fonte, resto = "compose", l
		}
		ag.Linha(strings.TrimSpace(fonte), resto)
	}}
	saida, err := adapters.Rodar(ctx, adapters.Execucao{
		Dir: o.Home, Nome: "docker", Args: args, Stdout: servicos,
		Pulso: func(d time.Duration) { pulso(ctx, int(d.Seconds())) },
	})
	if err != nil {
		return domain.ResumoLogs{}, err
	}
	if saida.Codigo != 0 {
		return domain.ResumoLogs{}, fmt.Errorf("docker compose logs terminou com código %d: %s", saida.Codigo, domain.Cauda(saida.Saida, 1000))
	}
	servicos.fim()

	desde := time.Now().Add(-time.Duration(max(1, in.Horas)) * time.Hour)
	dentroDoPeriodo := false
	worker := &porLinha{fn: func(l string) {
		// slog em texto: `time=2026-12-30T10:00:00.000-03:00 level=...`. Linha sem data segue a anterior.
		if v, ok := strings.CutPrefix(l, "time="); ok {
			if quando, err := time.Parse(time.RFC3339, strings.SplitN(v, " ", 2)[0]); err == nil {
				dentroDoPeriodo = quando.After(desde)
			}
		}
		if dentroDoPeriodo {
			ag.Linha("chronos-worker", l)
		}
	}}
	if f, err := os.Open(ArquivoLogWorker(o.Home)); err == nil {
		_, err = io.Copy(worker, f)
		f.Close()
		if err != nil {
			return domain.ResumoLogs{}, err
		}
		worker.fim()
	}
	r := ag.Resumo()
	r.Idioma = i18n.NomeParaBMAD(i18n.Atual())
	return r, nil
}

// porLinha entrega o fluxo linha a linha, sem guardar o log inteiro em memória.
type porLinha struct {
	fn    func(string)
	resto []byte
}

func (p *porLinha) Write(b []byte) (int, error) {
	p.resto = append(p.resto, b...)
	for {
		i := bytes.IndexByte(p.resto, '\n')
		if i < 0 {
			if len(p.resto) > 1<<20 { // linha absurda: entrega o que tem
				p.fim()
			}
			return len(b), nil
		}
		p.fn(strings.TrimSuffix(string(p.resto[:i]), "\r"))
		p.resto = p.resto[i+1:]
	}
}

func (p *porLinha) fim() {
	if len(p.resto) > 0 {
		p.fn(string(p.resto))
		p.resto = nil
	}
}

// RegistrarDiagnostico grava o relatório em CHRONOS_HOME/logs e, havendo erros, avisa no Telegram.
// O aviso leva só contagens e o caminho: o conteúdo dos logs não sai da máquina por aqui.
func (o *Operacao) RegistrarDiagnostico(ctx context.Context, in domain.EntradaDiagnostico) (domain.SaidaArquivo, error) {
	r := in.Resumo
	var b strings.Builder
	b.WriteString("# " + i18n.T("fabrica.ops.relatorio") + "\n\n" + i18n.T("fabrica.ops.contagem", r.Erros, r.Avisos, r.Linhas) + "\n")
	if in.Diagnostico != "" {
		b.WriteString("\n## " + i18n.T("fabrica.ops.diagnostico") + "\n\n" + domain.MascararSegredos(in.Diagnostico) + "\n")
	}
	if len(r.Grupos) > 0 {
		b.WriteString("\n## " + i18n.T("fabrica.ops.grupos") + "\n\n")
		for _, g := range r.Grupos {
			b.WriteString("- " + i18n.T("fabrica.ops.nivel."+g.Nivel) + " ×" + strconv.Itoa(g.Vezes) + " [" + g.Fonte + "] `" + strings.ReplaceAll(g.Exemplo, "`", "'") + "`\n")
		}
	}
	destino := filepath.Join(o.Home, "logs", "analise-"+time.Now().UTC().Format("20060102")+".md")
	if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
		return domain.SaidaArquivo{}, err
	}
	if err := os.WriteFile(destino, []byte(b.String()), 0o600); err != nil {
		return domain.SaidaArquivo{}, err
	}
	out := domain.SaidaArquivo{Alterado: true, Arquivo: destino}
	if r.Erros == 0 {
		return out, nil
	}
	// Sem Telegram, o relatório em disco já é o resultado.
	if t, err := o.telegram(); err == nil {
		if err := t.Enviar(ctx, i18n.T("fabrica.ops.aviso_logs", r.Erros, r.Avisos, destino)); err != nil {
			return out, err
		}
	}
	return out, nil
}
