package activities

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"

	"squad-chronos/comum/i18n"
	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

func tipoDoErro(err error) string {
	var app *temporal.ApplicationError
	if errors.As(err, &app) {
		return app.Type()
	}
	return ""
}

// commitar faz o que PublicarRamo faz entre a implementação e os gates.
func commitar(t *testing.T, dir string) {
	t.Helper()
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", "story")
}

func TestGerarGrafo(t *testing.T) {
	a, repo := ambiente(t, true)
	wt := worktree(t, a, repo, "chronos/story-1")
	escrever(t, wt.Caminho, "api/loja/loja.go", "package loja\n")
	escrever(t, wt.Caminho, "api/main.go", "package main\n\nimport (\n\t\"fmt\"\n\t\"loja/api/loja\"\n)\n")
	if err := os.Symlink("/etc/hosts", filepath.Join(wt.Caminho, "api", "fora.go")); err != nil {
		t.Fatal(err)
	}
	commitar(t, wt.Caminho)
	g, err := a.GerarGrafo(context.Background(), domain.EntradaGrafo{Worktree: wt.Caminho, CommitBase: wt.CommitBase})
	if err != nil || g.Ligacoes != 1 || !strings.Contains(g.Texto, "api/main.go <- nothing; imports api/loja") {
		t.Errorf("g = %+v, err = %v", g, err)
	}
	if !existe(filepath.Join(wt.Caminho, domain.ArquivoGrafo)) {
		t.Error("o grafo inteiro deveria estar no worktree")
	}
}

func TestRedigirAnaliseIssue(t *testing.T) {
	i18n.Definir("pt-BR")
	dir := t.TempDir()
	escrever(t, dir, "api/x.go", "x")
	a := &Atividades{}
	out, err := a.RedigirAnaliseIssue(context.Background(), domain.EntradaRedigirAnalise{Worktree: dir, Analise: domain.AnaliseIssue{
		Pontos: 5, Confianca: "media", Justificativa: "fala com @alguem <img>",
		Arquivos: []domain.ArquivoAfetado{{Caminho: "api/x.go"}, {Caminho: "api/novo.go"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Texto, "@alguem") || strings.Contains(out.Texto, "<img>") {
		t.Errorf("menção ou HTML passou: %s", out.Texto)
	}
	if !out.Analise.Arquivos[0].Existe || out.Analise.Arquivos[1].Existe || !strings.Contains(out.Texto, "`api/novo.go` (não existe hoje)") {
		t.Errorf("texto = %s", out.Texto)
	}
}

func TestExecutarSoLeitura(t *testing.T) {
	a := &Atividades{CLI: "claude"}
	cliFalsa(t, `cat > /dev/null; printf '{"type":"result","result":"{\\"status\\":\\"done\\",\\"attack\\":{\\"requests\\":[]}}"}'`)
	r, err := a.ExecutarSkill(context.Background(), domain.EntradaSkill{Skill: domain.SkillAtaque, Prompt: "p", SoLeitura: true})
	if err != nil || r.Status != domain.StatusConcluido || r.Ataque == nil {
		t.Errorf("r = %+v, err = %v", r, err)
	}
	cliFalsa(t, `cat > /dev/null; printf '{"type":"result","result":"não sei"}'`)
	if r, err = a.ExecutarSkill(context.Background(), domain.EntradaSkill{Prompt: "p", SoLeitura: true}); err != nil || r.Status != domain.StatusBloqueado {
		t.Errorf("resposta sem JSON: r = %+v, err = %v", r, err)
	}
}

// repoComAtaque acrescenta o bloco `ataque` ao perfil, com um servidor HTTP real como alvo.
func repoComAtaque(t *testing.T, varredura string) (*Atividades, domain.SaidaWorktree, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	a, repo := ambiente(t, true)
	marca := filepath.Join(t.TempDir(), "ambiente")
	p := strings.Replace(perfilTeste, "      seguranca: \"true\"\n", "      seguranca: \"true\"\n      ataque: "+varredura+"\n", 1) +
		"ataque:\n  superficies: [api/rotas]\n  subir: touch " + marca + "\n  derrubar: rm -f " + marca + "\n  alvos: [\"" + srv.URL + "\"]\n"
	escrever(t, repo, ".chronos/projeto.yaml", p)
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "ataque")
	return a, worktree(t, a, repo, "chronos/story-1"), marca
}

func TestAtaqueSoComSuperficieAlterada(t *testing.T) {
	ctx := context.Background()
	a, wt, marca := repoComAtaque(t, `"true"`)
	in := domain.EntradaAtaque{Worktree: wt.Caminho, CommitBase: wt.CommitBase}
	escrever(t, wt.Caminho, "api/rotas-internas.go", "package api\n")
	commitar(t, wt.Caminho)
	if s, err := a.PrepararAtaque(ctx, in); err != nil || s.Aplicavel || existe(marca) {
		t.Fatalf("fora da superfície: %+v, %v", s, err)
	}
	escrever(t, wt.Caminho, "api/rotas/pedidos.go", "package rotas\n")
	// O perfil do ramo não vale: quem implementa não troca o alvo nem desliga o gate.
	escrever(t, wt.Caminho, ".chronos/projeto.yaml", perfilTeste)
	commitar(t, wt.Caminho)
	s, err := a.PrepararAtaque(ctx, in)
	if err != nil || !s.Aplicavel || !existe(marca) || len(s.Arquivos) != 1 || len(s.Componentes) != 1 {
		t.Fatalf("s = %+v, err = %v", s, err)
	}
	if err := a.DerrubarAmbiente(ctx, in); err != nil || existe(marca) {
		t.Errorf("ambiente ainda no ar: %v", err)
	}
}

func TestSemBlocoAtaqueNaoSeAplica(t *testing.T) {
	a, repo := ambiente(t, true)
	wt := worktree(t, a, repo, "chronos/story-1")
	escrever(t, wt.Caminho, "api/x.go", "package api\n")
	if s, err := a.PrepararAtaque(context.Background(), domain.EntradaAtaque{Worktree: wt.Caminho, CommitBase: wt.CommitBase}); err != nil || s.Aplicavel {
		t.Errorf("s = %+v, err = %v", s, err)
	}
}

func TestVarrerAlvos(t *testing.T) {
	sarif := `{"version":"2.1.0","runs":[{"results":[%s]}]}`
	achado := `{"ruleId":"x","level":"error"}`
	for nome, c := range map[string]struct {
		cmd   string
		quer  int
		falha bool
	}{
		"com achado e código 1": {`printf '` + strings.Replace(sarif, "%s", achado, 1) + `' > "$CHRONOS_RELATORIO"; exit 1`, 1, false},
		"limpa":                 {`test -n "$CHRONOS_ALVOS" && printf '` + strings.Replace(sarif, "%s", "", 1) + `' > "$CHRONOS_RELATORIO"`, 0, false},
		"sem relatório":         {`true`, 0, true},
		"erro sem achados":      {`printf '` + strings.Replace(sarif, "%s", "", 1) + `' > "$CHRONOS_RELATORIO"; exit 2`, 0, true},
	} {
		t.Run(nome, func(t *testing.T) {
			y, _ := json.Marshal(c.cmd)
			a, wt, _ := repoComAtaque(t, string(y))
			out, err := a.VarrerAlvos(context.Background(), domain.EntradaAtaque{Worktree: wt.Caminho, CommitBase: wt.CommitBase, Componentes: []string{"api"}})
			if len(out.Achados) != c.quer || (err != nil) != c.falha {
				t.Fatalf("out = %+v, err = %v", out, err)
			}
			if c.falha && tipoDoErro(err) != domain.ErroAmbienteAtaque {
				t.Errorf("tipo = %q", tipoDoErro(err))
			}
		})
	}
}

// operacaoFalsa tem uma instalação de mentira, `docker` falso e um Telegram local.
func operacaoFalsa(t *testing.T, docker string) (*Operacao, *[]string) {
	t.Helper()
	i18n.Definir("pt-BR")
	home, bin := t.TempDir(), t.TempDir()
	escrever(t, home, "infra/temporal/docker-compose.yml", "")
	escrever(t, home, ".env", "")
	escrever(t, home, "ops.env", "TELEGRAM_BOT_TOKEN=t\nTELEGRAM_CHAT_ID=1\n")
	escrever(t, bin, "docker", "#!/bin/sh\n"+docker+"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	mensagens := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&m)
		*mensagens = append(*mensagens, m.Text)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	return &Operacao{Home: home, BaseTelegram: srv.URL}, mensagens
}

type pendenciasFixas []domain.PendenciaAberta

func (p pendenciasFixas) Pendencias(context.Context) ([]domain.PendenciaAberta, error) { return p, nil }

func TestNotificarUmaVezPorPausa(t *testing.T) {
	ctx := context.Background()
	o, msgs := operacaoFalsa(t, "")
	p := domain.PendenciaAberta{WorkflowID: "story-loja-1", RunID: "r", Projeto: "loja", Story: "1", Motivo: domain.MotivoLimite,
		Opcoes: []string{"retomar", "devolver"}, Desde: "10h"}
	o.Pendencias = pendenciasFixas{p}
	out, err := o.NotificarPendencias(ctx, domain.EntradaNotificar{})
	if err != nil || out.Enviadas != 1 || !strings.Contains((*msgs)[0], "chronos fabrica decidir story-loja-1 retomar|devolver") {
		t.Fatalf("out = %+v, err = %v, msgs = %v", out, err, *msgs)
	}
	out, _ = o.NotificarPendencias(ctx, domain.EntradaNotificar{Notificadas: out.Notificadas})
	p.Desde = "11h" // a mesma story pausou de novo
	o.Pendencias = pendenciasFixas{p}
	out2, _ := o.NotificarPendencias(ctx, domain.EntradaNotificar{Notificadas: out.Notificadas})
	if out.Enviadas != 0 || out2.Enviadas != 1 || len(*msgs) != 2 {
		t.Errorf("out = %+v, out2 = %+v, msgs = %d", out, out2, len(*msgs))
	}
	_ = os.Remove(adapters.ArquivoOps(o.Home))
	if _, err := o.NotificarPendencias(ctx, domain.EntradaNotificar{}); tipoDoErro(err) != domain.ErroSemTelegram {
		t.Errorf("err = %v", err)
	}
}

func TestBackupCompletoERetencao(t *testing.T) {
	ctx := context.Background()
	o, _ := operacaoFalsa(t, `echo "aviso" >&2; echo "CREATE ROLE x;"; echo "-- `+fimDoDump+`"`)
	escrever(t, DirBackups(o.Home), "chronos-20200101T000000Z.sql.gz", "velho")
	escrever(t, DirBackups(o.Home), "meu-arquivo.sql.gz", "não é da fábrica")
	out, err := o.FazerBackup(ctx, domain.EntradaBackup{Manter: 1})
	if err != nil || out.Removidos != 1 {
		t.Fatalf("out = %+v, err = %v", out, err)
	}
	f, err := os.Open(out.Arquivo)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(gz)
	if err != nil || !strings.HasPrefix(string(b), "CREATE ROLE") || strings.Contains(string(b), "aviso") {
		t.Errorf("conteúdo = %q, err = %v", b, err)
	}
	if info, _ := f.Stat(); info.Mode().Perm() != 0o600 {
		t.Errorf("permissão = %v", info.Mode())
	}
	if !existe(filepath.Join(DirBackups(o.Home), "meu-arquivo.sql.gz")) {
		t.Error("a retenção apagou um arquivo que não é dela")
	}
}

func TestBackupIncompletoNaoFicaNemApagaOAnterior(t *testing.T) {
	o, _ := operacaoFalsa(t, `echo "CREATE ROLE x;"`)
	escrever(t, DirBackups(o.Home), "chronos-20200101T000000Z.sql.gz", "bom")
	if _, err := o.FazerBackup(context.Background(), domain.EntradaBackup{Manter: 1}); err == nil {
		t.Fatal("um dump pela metade não é backup")
	}
	es, _ := os.ReadDir(DirBackups(o.Home))
	if len(es) != 1 || es[0].Name() != "chronos-20200101T000000Z.sql.gz" {
		t.Errorf("sobrou: %v", es)
	}
}

func TestLogsERelatorio(t *testing.T) {
	ctx := context.Background()
	o, msgs := operacaoFalsa(t, `echo 'temporal-1  | {"level":"error","msg":"sem banco","password":"hunter2"}'; echo 'temporal-1  | {"level":"info"}'`)
	escrever(t, o.Home, "logs/chronos-worker.log", "time=2020-01-01T00:00:00.000Z level=ERROR msg=velho\ntime=2999-01-01T00:00:00.000Z level=WARN msg=novo\n")
	r, err := o.ColetarLogs(ctx, domain.EntradaLogs{Horas: 24})
	if err != nil || r.Erros != 1 || r.Avisos != 1 || r.Idioma == "" {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	out, err := o.RegistrarDiagnostico(ctx, domain.EntradaDiagnostico{Resumo: r, Diagnostico: "banco fora"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out.Arquivo)
	if !strings.Contains(string(b), "banco fora") || !strings.Contains(string(b), "sem banco") || strings.Contains(string(b), "hunter2") {
		t.Errorf("relatório = %s", b)
	}
	if len(*msgs) != 1 || strings.Contains((*msgs)[0], "sem banco") {
		t.Errorf("o aviso leva só a contagem: %v", *msgs)
	}
}
