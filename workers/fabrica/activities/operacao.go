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
	"sort"
	"strconv"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"

	"squad-chronos/comum/i18n"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// Operacao atende a fila chronos-ops: backup e logs do ambiente local. Não roda IA.
type Operacao struct {
	Home string // CHRONOS_HOME da instalação
}

// Registrar publica as activities da operação com os nomes do contrato (ADR 0011).
func (o *Operacao) Registrar(w Registro) {
	for nome, fn := range map[string]any{
		domain.AtividadeFazerBackup:          o.FazerBackup,
		domain.AtividadeColetarLogs:          o.ColetarLogs,
		domain.AtividadeRegistrarDiagnostico: o.RegistrarDiagnostico,
	} {
		w.RegisterActivityWithOptions(fn, activity.RegisterOptions{Name: nome})
	}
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

// RegistrarDiagnostico grava o relatório em CHRONOS_HOME/logs. O painel mostra a contagem e o caminho.
func (o *Operacao) RegistrarDiagnostico(_ context.Context, in domain.EntradaDiagnostico) (domain.SaidaArquivo, error) {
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
	return domain.SaidaArquivo{Alterado: true, Arquivo: destino}, nil
}
