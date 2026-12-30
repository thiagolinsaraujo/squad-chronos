package adapters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"squad-chronos/workers/fabrica/domain"
)

// Git executa comandos Git em repositórios e worktrees da máquina do worker.
type Git struct {
	// Home é o CHRONOS_HOME do worker: guarda clones (`repos/`) e worktrees (`worktrees/`).
	Home string
}

// ErroGit é uma falha de comando Git, com a saída para diagnóstico.
type ErroGit struct {
	Args  []string
	Saida string
}

func (e *ErroGit) Error() string {
	return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), strings.TrimSpace(e.Saida))
}

func (g Git) rodar(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := Rodar(ctx, Execucao{Dir: dir, Nome: "git", Args: args, Env: []string{"GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}})
	if err != nil {
		return "", err
	}
	if out.Codigo != 0 {
		return out.Saida, &ErroGit{Args: args, Saida: out.Saida}
	}
	return strings.TrimSpace(out.Saida), nil
}

// ok informa se o comando terminou com código zero.
func (g Git) ok(ctx context.Context, dir string, args ...string) bool {
	_, err := g.rodar(ctx, dir, args...)
	return err == nil
}

func ehURL(s string) bool {
	return strings.Contains(s, "://") || strings.HasPrefix(s, "git@")
}

// Repositorio localiza o repositório do produto: um caminho local que já existe, ou uma URL clonada em Home/repos.
func (g Git) Repositorio(ctx context.Context, repositorio, projeto string) (string, error) {
	if strings.TrimSpace(repositorio) == "" {
		return "", errors.New("repositório não informado")
	}
	if !ehURL(repositorio) {
		abs, err := filepath.Abs(repositorio)
		if err != nil {
			return "", err
		}
		if !g.ok(ctx, abs, "rev-parse", "--git-dir") {
			return "", fmt.Errorf("%s não é um repositório Git nesta máquina", abs)
		}
		return abs, nil
	}
	destino := filepath.Join(g.Home, "repos", domain.Slug(projeto))
	if g.ok(ctx, destino, "rev-parse", "--git-dir") {
		// Clone já existe: só atualiza as referências remotas.
		if _, err := g.rodar(ctx, destino, "fetch", "--prune", "origin"); err != nil {
			return "", err
		}
		// O clone é do worker: pode acompanhar o remoto sem risco para o trabalho de ninguém.
		g.rodar(ctx, destino, "merge", "--ff-only", "@{upstream}")
		return destino, nil
	}
	if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
		return "", err
	}
	if _, err := g.rodar(ctx, filepath.Dir(destino), "clone", repositorio, destino); err != nil {
		return "", err
	}
	return destino, nil
}

// TemRemoto informa se o repositório tem o remoto `origin`.
func (g Git) TemRemoto(ctx context.Context, dir string) bool {
	return g.ok(ctx, dir, "remote", "get-url", "origin")
}

// CaminhoWorktree é determinístico: a mesma story cai sempre na mesma pasta, em qualquer tentativa.
func (g Git) CaminhoWorktree(projeto, ramo string) string {
	return filepath.Join(g.Home, "worktrees", domain.Slug(projeto), domain.Slug(ramo))
}

func (g Git) existeRef(ctx context.Context, dir, ref string) bool {
	return g.ok(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
}

// Preparar garante um worktree do ramo, criando o ramo a partir do branch base quando ele não existe.
// É idempotente: se o worktree já está lá, só confere o ramo e traz o que houver de novo no remoto.
func (g Git) Preparar(ctx context.Context, repo, caminho, ramo, base string) (commitBase string, err error) {
	remoto := g.TemRemoto(ctx, repo)
	if remoto {
		// Falha de rede não impede o trabalho local.
		g.rodar(ctx, repo, "fetch", "--prune", "origin")
	}
	refBase := base
	if !g.existeRef(ctx, repo, "refs/heads/"+base) {
		if !remoto || !g.existeRef(ctx, repo, "refs/remotes/origin/"+base) {
			return "", fmt.Errorf("branch base %q não existe em %s", base, repo)
		}
		refBase = "origin/" + base
	}

	if g.ok(ctx, caminho, "rev-parse", "--is-inside-work-tree") {
		atual, err := g.rodar(ctx, caminho, "rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return "", err
		}
		if atual != ramo {
			return "", fmt.Errorf("worktree %s está no ramo %q, esperado %q", caminho, atual, ramo)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
			return "", err
		}
		// Limpa registros de worktrees cujas pastas sumiram.
		g.rodar(ctx, repo, "worktree", "prune")
		switch {
		case g.existeRef(ctx, repo, "refs/heads/"+ramo):
			_, err = g.rodar(ctx, repo, "worktree", "add", caminho, ramo)
		case remoto && g.existeRef(ctx, repo, "refs/remotes/origin/"+ramo):
			_, err = g.rodar(ctx, repo, "worktree", "add", "-b", ramo, caminho, "origin/"+ramo)
		default:
			_, err = g.rodar(ctx, repo, "worktree", "add", "-b", ramo, caminho, refBase)
		}
		if err != nil {
			return "", err
		}
	}
	if remoto && g.existeRef(ctx, repo, "refs/remotes/origin/"+ramo) {
		// Outro worker pode ter avançado o ramo; só fast-forward, nunca reescreve trabalho local.
		g.rodar(ctx, caminho, "merge", "--ff-only", "origin/"+ramo)
	}
	if err := g.ignorarTemporarios(ctx, caminho); err != nil {
		return "", err
	}
	return g.rodar(ctx, caminho, "merge-base", "HEAD", refBase)
}

// ignorarTemporarios mantém .chronos/tmp fora do Git sem alterar o .gitignore do produto.
func (g Git) ignorarTemporarios(ctx context.Context, caminho string) error {
	comum, err := g.rodar(ctx, caminho, "rev-parse", "--git-common-dir")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(comum) {
		comum = filepath.Join(caminho, comum)
	}
	arquivo := filepath.Join(comum, "info", "exclude")
	const linha = ".chronos/tmp/"
	atual, _ := os.ReadFile(arquivo)
	for _, l := range strings.Split(string(atual), "\n") {
		if strings.TrimSpace(l) == linha {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(arquivo), 0o755); err != nil {
		return err
	}
	if len(atual) > 0 && !strings.HasSuffix(string(atual), "\n") {
		atual = append(atual, '\n')
	}
	return os.WriteFile(arquivo, append(atual, []byte(linha+"\n")...), 0o644)
}

// Cabeca devolve o commit atual do worktree.
func (g Git) Cabeca(ctx context.Context, dir string) (string, error) {
	return g.rodar(ctx, dir, "rev-parse", "HEAD")
}

// Ramo devolve o ramo atual do worktree.
func (g Git) Ramo(ctx context.Context, dir string) (string, error) {
	return g.rodar(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
}

// identidade devolve opções -c quando a máquina não tem autor configurado (containers).
func (g Git) identidade(ctx context.Context, dir string) []string {
	if g.ok(ctx, dir, "config", "user.email") {
		return nil
	}
	return []string{"-c", "user.name=chronos", "-c", "user.email=chronos@localhost"}
}

// CommitTudo grava em um commit o que estiver pendente no worktree. Devolve se criou commit.
func (g Git) CommitTudo(ctx context.Context, dir, mensagem string) (bool, error) {
	if _, err := g.rodar(ctx, dir, "add", "-A"); err != nil {
		return false, err
	}
	if g.ok(ctx, dir, "diff", "--cached", "--quiet") {
		return false, nil
	}
	args := append(g.identidade(ctx, dir), "commit", "--no-verify", "-m", mensagem)
	if _, err := g.rodar(ctx, dir, args...); err != nil {
		return false, err
	}
	return true, nil
}

// Publicar envia o ramo ao remoto, se houver.
func (g Git) Publicar(ctx context.Context, dir, ramo string) (bool, error) {
	if !g.TemRemoto(ctx, dir) {
		return false, nil
	}
	_, err := g.rodar(ctx, dir, "push", "--set-upstream", "origin", ramo)
	return err == nil, err
}

// ArquivosAlterados lista os arquivos que mudaram desde `desde`.
func (g Git) ArquivosAlterados(ctx context.Context, dir, desde string) ([]string, error) {
	out, err := g.rodar(ctx, dir, "diff", "--name-only", desde+"...HEAD")
	if err != nil {
		return nil, err
	}
	var arquivos []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			arquivos = append(arquivos, l)
		}
	}
	return arquivos, nil
}

// AtualizarComBase incorpora ao ramo os commits novos do branch base (o local e, se houver, o do remoto).
// Em conflito, desfaz o merge e avisa: resolver conflito é decisão de uma pessoa.
func (g Git) AtualizarComBase(ctx context.Context, dir, base string) (mudou, conflito bool, detalhe string, err error) {
	var refs []string
	if g.existeRef(ctx, dir, "refs/heads/"+base) {
		refs = append(refs, base)
	}
	if g.TemRemoto(ctx, dir) {
		g.rodar(ctx, dir, "fetch", "origin", base)
		if g.existeRef(ctx, dir, "refs/remotes/origin/"+base) {
			refs = append(refs, "origin/"+base)
		}
	}
	if len(refs) == 0 {
		return false, false, "", fmt.Errorf("branch base %q não existe", base)
	}
	for _, ref := range refs {
		if g.ok(ctx, dir, "merge-base", "--is-ancestor", ref, "HEAD") {
			continue
		}
		args := append(g.identidade(ctx, dir), "merge", "--no-edit", ref)
		out, errMerge := g.rodar(ctx, dir, args...)
		if errMerge != nil {
			var eg *ErroGit
			if !errors.As(errMerge, &eg) {
				return mudou, false, "", errMerge
			}
			g.rodar(ctx, dir, "merge", "--abort")
			return mudou, true, domain.Cauda(out, 2000), nil
		}
		mudou = true
	}
	return mudou, false, "", nil
}

// Mostrar lê um arquivo do repositório em uma referência (sem depender do que está aberto na pasta).
func (g Git) Mostrar(ctx context.Context, repo, ref, caminho string) ([]byte, error) {
	out, err := Rodar(ctx, Execucao{Dir: repo, Nome: "git", Args: []string{"show", ref + ":" + caminho}, LimiteSaida: 4 << 20, Env: []string{"LC_ALL=C"}})
	if err != nil {
		return nil, err
	}
	if out.Codigo != 0 {
		return nil, os.ErrNotExist
	}
	return []byte(out.Saida), nil
}

// Listar devolve os arquivos de uma pasta do repositório em uma referência.
func (g Git) Listar(ctx context.Context, repo, ref, pasta string) []string {
	out, err := g.rodar(ctx, repo, "ls-tree", "--name-only", ref, strings.TrimSuffix(pasta, "/")+"/")
	if err != nil {
		return nil
	}
	var nomes []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			nomes = append(nomes, l)
		}
	}
	return nomes
}

// RefBase devolve a referência do branch base a consultar: a local, ou a do remoto se só ela existir.
func (g Git) RefBase(ctx context.Context, repo, base string) string {
	if g.existeRef(ctx, repo, "refs/heads/"+base) {
		return base
	}
	return "origin/" + base
}

// RamoAtual devolve o ramo aberto no repositório, ou "" em HEAD destacado.
func (g Git) RamoAtual(ctx context.Context, repo string) string {
	out, err := g.rodar(ctx, repo, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

// IntegrarLocal avança o branch base até o ramo, só por fast-forward. Exige que o ramo já contenha a base.
func (g Git) IntegrarLocal(ctx context.Context, repo, ramo, base string) (string, error) {
	if !g.existeRef(ctx, repo, "refs/heads/"+base) {
		return "", fmt.Errorf("branch base %q não existe localmente em %s", base, repo)
	}
	if !g.ok(ctx, repo, "merge-base", "--is-ancestor", base, ramo) {
		return "", fmt.Errorf("o ramo %s não contém %s: atualize com a base antes de integrar", ramo, base)
	}
	alvo, err := g.rodar(ctx, repo, "rev-parse", ramo)
	if err != nil {
		return "", err
	}
	if onde := g.worktreeDoRamo(ctx, repo, base); onde != "" {
		// O branch base está aberto em uma pasta: o fast-forward atualiza os arquivos dela.
		// O Git recusa se houver mudança local em arquivo que o merge tocaria; nada é sobrescrito.
		if _, err := g.rodar(ctx, onde, "merge", "--ff-only", ramo); err != nil {
			return "", err
		}
		return alvo, nil
	}
	antigo, err := g.rodar(ctx, repo, "rev-parse", "refs/heads/"+base)
	if err != nil {
		return "", err
	}
	_, err = g.rodar(ctx, repo, "update-ref", "refs/heads/"+base, alvo, antigo)
	return alvo, err
}

// worktreeDoRamo devolve a pasta em que o ramo está aberto, ou "".
func (g Git) worktreeDoRamo(ctx context.Context, repo, ramo string) string {
	out, err := g.rodar(ctx, repo, "worktree", "list", "--porcelain")
	if err != nil {
		return ""
	}
	pasta := ""
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "worktree "):
			pasta = strings.TrimPrefix(l, "worktree ")
		case l == "branch refs/heads/"+ramo:
			return pasta
		}
	}
	return ""
}

// AbrirPR publica o ramo e abre (ou reaproveita) um pull request com a CLI `gh`.
func (g Git) AbrirPR(ctx context.Context, dir, ramo, base, titulo, corpo string) (string, error) {
	if _, err := g.rodar(ctx, dir, "push", "--set-upstream", "origin", ramo); err != nil {
		return "", err
	}
	gh := func(args ...string) (SaidaProcesso, error) {
		return Rodar(ctx, Execucao{Dir: dir, Nome: "gh", Args: args, Env: []string{"GH_PROMPT_DISABLED=1"}})
	}
	if out, err := gh("pr", "view", ramo, "--json", "url", "--jq", ".url"); err == nil && out.Codigo == 0 && strings.TrimSpace(out.Saida) != "" {
		return strings.TrimSpace(out.Saida), nil
	}
	out, err := gh("pr", "create", "--base", base, "--head", ramo, "--title", titulo, "--body", corpo)
	if err != nil {
		return "", err
	}
	if out.Codigo != 0 {
		return "", fmt.Errorf("gh pr create: %s", strings.TrimSpace(out.Saida))
	}
	linhas := strings.Fields(out.Saida)
	if len(linhas) == 0 {
		return "", errors.New("gh pr create não devolveu a URL")
	}
	return linhas[len(linhas)-1], nil
}

// Remover apaga o worktree e, se pedido, o ramo local já integrado.
func (g Git) Remover(ctx context.Context, repo, caminho, ramo string, apagarRamo bool) error {
	if g.ok(ctx, caminho, "rev-parse", "--is-inside-work-tree") {
		if _, err := g.rodar(ctx, repo, "worktree", "remove", "--force", caminho); err != nil {
			return err
		}
	}
	g.rodar(ctx, repo, "worktree", "prune")
	if apagarRamo && g.existeRef(ctx, repo, "refs/heads/"+ramo) {
		// -d só apaga ramo já incorporado: trabalho não integrado nunca se perde aqui.
		g.rodar(ctx, repo, "branch", "-d", ramo)
	}
	return nil
}

// Arquivos lista os arquivos do worktree, versionados ou novos, sem os ignorados pelo Git.
func (g Git) Arquivos(ctx context.Context, dir string) ([]string, error) {
	out, err := Rodar(ctx, Execucao{Dir: dir, Nome: "git", LimiteSaida: 8 << 20, Env: []string{"LC_ALL=C"},
		Args: []string{"ls-files", "-z", "--cached", "--others", "--exclude-standard"}})
	if err != nil {
		return nil, err
	}
	if out.Codigo != 0 {
		return nil, &ErroGit{Args: []string{"ls-files"}, Saida: out.Saida}
	}
	return strings.FieldsFunc(out.Saida, func(r rune) bool { return r == 0 }), nil
}
