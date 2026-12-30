package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"squad-chronos/workers/fabrica/domain"
)

// GitHub acessa as issues do remoto do repositório pela CLI `gh`, já autenticada na máquina do worker.
type GitHub struct{}

// marcaAnalise identifica o comentário da fábrica, para uma nova análise atualizar o mesmo em vez de abrir outro.
const marcaAnalise = "<!-- chronos:analise-issue -->"

// limiteCorpoIssue mantém a issue dentro do payload do Temporal e do prompt.
const limiteCorpoIssue = 20000

func (GitHub) gh(ctx context.Context, dir, stdin string, args ...string) (string, error) {
	var out strings.Builder
	r, err := Rodar(ctx, Execucao{Dir: dir, Nome: "gh", Args: args, Stdin: stdin, Stdout: &out, Env: []string{"GH_PROMPT_DISABLED=1", "NO_COLOR=1"}})
	if err != nil {
		return "", err
	}
	if r.Codigo != 0 {
		return "", fmt.Errorf("gh %s: %s", strings.Join(args[:min(2, len(args))], " "), strings.TrimSpace(r.Saida))
	}
	return strings.TrimSpace(out.String()), nil
}

// Issue lê título, corpo e rótulos.
func (g GitHub) Issue(ctx context.Context, dir string, numero int) (domain.Issue, error) {
	out, err := g.gh(ctx, dir, "", "issue", "view", strconv.Itoa(numero), "--json", "number,title,body,labels,url")
	if err != nil {
		return domain.Issue{}, err
	}
	var bruto struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		URL    string `json:"url"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal([]byte(out), &bruto); err != nil {
		return domain.Issue{}, fmt.Errorf("gh issue view: %w", err)
	}
	i := domain.Issue{Numero: bruto.Number, Titulo: bruto.Title, Corpo: bruto.Body, URL: bruto.URL}
	if len(i.Corpo) > limiteCorpoIssue {
		i.Corpo = strings.ToValidUTF8(i.Corpo[:limiteCorpoIssue], "") + "…"
	}
	for _, l := range bruto.Labels {
		i.Rotulos = append(i.Rotulos, l.Name)
	}
	return i, nil
}

// Comentar cria o comentário da análise ou atualiza o que esta mesma conta já fez. Devolve a URL.
func (g GitHub) Comentar(ctx context.Context, dir string, numero int, texto string) (string, error) {
	conta, err := g.gh(ctx, dir, "", "api", "user", "--jq", ".login")
	if err != nil {
		return "", err
	}
	base := "repos/{owner}/{repo}/issues/"
	// Só um comentário da própria conta: a marca é texto, e outra pessoa poderia copiá-la.
	ids, err := g.gh(ctx, dir, "", "api", "--paginate", base+strconv.Itoa(numero)+"/comments",
		"--jq", `.[] | select((.body | startswith("`+marcaAnalise+`")) and .user.login == "`+conta+`") | .id`)
	if err != nil {
		return "", err
	}
	args := []string{"api", "-X", "POST", base + strconv.Itoa(numero) + "/comments"}
	if f := strings.Fields(ids); len(f) > 0 {
		args = []string{"api", "-X", "PATCH", base + "comments/" + f[len(f)-1]}
	}
	return g.gh(ctx, dir, marcaAnalise+"\n"+texto, append(args, "-F", "body=@-", "--jq", ".html_url")...)
}
