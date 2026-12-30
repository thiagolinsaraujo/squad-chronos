package adapters

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"squad-chronos/workers/fabrica/domain"
)

func TestComandoSoLeitura(t *testing.T) {
	t.Setenv("CHRONOS_ARGS_CLAUDE", "--dangerously-skip-permissions")
	_, args, stdin, err := ComandoSoLeitura("claude", "p")
	if err != nil || stdin != "p" || !slices.Contains(args, "--tools=Read,Grep,Glob") || slices.Contains(args, "--dangerously-skip-permissions") {
		t.Errorf("claude: %v %v", args, err)
	}
	if _, args, _, _ = ComandoSoLeitura("codex", "p"); !strings.Contains(strings.Join(args, " "), "--sandbox read-only") {
		t.Errorf("codex: %v", args)
	}
	if _, _, _, err = ComandoSoLeitura("gemini", "p"); err == nil {
		t.Error("gemini não tem modo somente leitura validado")
	}
}

func TestTextoFinal(t *testing.T) {
	if got := TextoFinal("claude", `{"type":"result","result":"{\"status\":\"done\"}"}`); got != `{"status":"done"}` {
		t.Errorf("claude: %q", got)
	}
	codex := `{"type":"item.completed","item":{"type":"agent_message","text":"primeira"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"agent_message","text":"ultima"}}` + "\n" + `{"type":"turn.completed"}`
	if got := TextoFinal("codex", codex); got != "ultima" {
		t.Errorf("codex: %q", got)
	}
}

func TestDispararSoNosAlvos(t *testing.T) {
	var cabecalho string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cabecalho = r.Header.Get("X-Id")
		if r.URL.Path == "/sai" {
			http.Redirect(w, r, "http://example.com/", http.StatusFound)
			return
		}
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(append([]byte(r.Method+" "), b...))
	}))
	defer srv.Close()
	rs := Disparar(context.Background(), []string{srv.URL, "http://example.com"}, []domain.RequisicaoAtaque{
		{ID: "ok", Metodo: "post", URL: srv.URL + "/x", Corpo: "corpo", Cabecalhos: []string{"X-Id: 7", "quebrado"}},
		{ID: "redir", URL: srv.URL + "/sai"},
		{ID: "externo", URL: "http://example.com/"},
		{ID: "outra-porta", URL: "http://127.0.0.1:1/"},
		{ID: "usuario", URL: strings.Replace(srv.URL, "http://", "http://example.com@", 1)},
	})
	if rs[0].Status != 200 || rs[0].Corpo != "POST corpo" || rs[1].Status != http.StatusFound {
		t.Errorf("respostas = %+v", rs)
	}
	if cabecalho != "" && cabecalho != "7" {
		t.Errorf("cabeçalho = %q", cabecalho)
	}
	for _, r := range rs[2:4] {
		if r.Erro == "" || r.Status != 0 {
			t.Errorf("%s deveria ser recusada: %+v", r.ID, r)
		}
	}
}

func TestTelegram(t *testing.T) {
	home := t.TempDir()
	if _, err := LerTelegram(home); err != ErroSemTelegram {
		t.Errorf("sem arquivo: %v", err)
	}
	if err := os.WriteFile(ArquivoOps(home), []byte("# x\nTELEGRAM_BOT_TOKEN=\"seg:redo\"\nTELEGRAM_CHAT_ID=-10\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tg, err := LerTelegram(home)
	if err != nil || tg.Token != "seg:redo" || tg.Chat != "-10" {
		t.Fatalf("tg = %+v, err = %v", tg, err)
	}
	var corpo string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		corpo = r.URL.Path + string(b)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	tg.Base = srv.URL
	if err := tg.Enviar(context.Background(), "oi"); err != nil || !strings.Contains(corpo, "/botseg:redo/sendMessage") || !strings.Contains(corpo, `"text":"oi"`) {
		t.Errorf("corpo = %s, err = %v", corpo, err)
	}
	srv.Close()
	if err := tg.Enviar(context.Background(), "oi"); err == nil || strings.Contains(err.Error(), "redo") {
		t.Errorf("o erro não pode trazer o token: %v", err)
	}
}

// O `gh` do teste responde como a CLI e registra as chamadas.
func TestComentarAtualizaOProprioComentario(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	script := `#!/bin/sh
echo "$@" >> ` + log + `
case "$*" in
  "api user"*) echo robo;;
  *--paginate*) cat ` + dir + `/ids 2>/dev/null || true;;
  *body=@-*) cat > ` + dir + `/corpo; echo http://c;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	comentar := func() string {
		_ = os.Remove(log)
		u, err := GitHub{}.Comentar(context.Background(), dir, 7, "texto")
		if err != nil || u != "http://c" {
			t.Fatalf("url = %q, err = %v", u, err)
		}
		b, _ := os.ReadFile(log)
		return string(b)
	}
	if l := comentar(); !strings.Contains(l, "-X POST repos/{owner}/{repo}/issues/7/comments") || !strings.Contains(l, `.user.login == "robo"`) {
		t.Errorf("log = %s", l)
	}
	if err := os.WriteFile(filepath.Join(dir, "ids"), []byte("11\n22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if l := comentar(); !strings.Contains(l, "-X PATCH repos/{owner}/{repo}/issues/comments/22") {
		t.Errorf("log = %s", l)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "corpo")); string(b) != marcaAnalise+"\ntexto" {
		t.Errorf("corpo = %q", b)
	}
}
