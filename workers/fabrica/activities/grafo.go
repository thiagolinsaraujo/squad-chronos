package activities

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/perfil"
	"squad-chronos/workers/fabrica/domain"
)

const (
	maximoArquivosGrafo = 10000
	maximoBytesFonte    = 512 << 10
)

// leitorGrafo é o bloco `grafo` de um componente, com as expressões compiladas.
type leitorGrafo struct {
	raiz      string
	extensoes []string
	importa   []*regexp.Regexp
}

// GerarGrafo monta o grafo de dependências do worktree e grava em .chronos/tmp (ignorada pelo Git).
// Os padrões de import vêm do pacote de ecossistema; produto cujo pacote não tem o bloco `grafo` fica sem contexto.
func (a *Atividades) GerarGrafo(ctx context.Context, in domain.EntradaGrafo) (domain.SaidaGrafo, error) {
	p, err := perfil.Carregar(in.Worktree)
	if err != nil {
		return domain.SaidaGrafo{}, definitivo(domain.ErroPerfilInvalido, err)
	}
	pacotes, err := a.pacotesDoProduto(in.Worktree)
	if err != nil {
		return domain.SaidaGrafo{}, err
	}
	var leitores []leitorGrafo
	for _, c := range p.Componentes {
		pac, ok := ecossistema.PorID(pacotes, c.Ecossistema)
		if !ok || len(pac.Grafo.Extensoes) == 0 {
			continue
		}
		l := leitorGrafo{raiz: strings.TrimPrefix(path.Clean("/"+filepath.ToSlash(c.Caminho)), "/"), extensoes: pac.Grafo.Extensoes}
		for _, s := range pac.Grafo.Importa {
			re, err := regexp.Compile(s)
			if err != nil {
				return domain.SaidaGrafo{}, definitivo(domain.ErroPerfilInvalido, err)
			}
			if re.NumSubexp() > 0 {
				l.importa = append(l.importa, re)
			}
		}
		leitores = append(leitores, l)
	}
	if len(leitores) == 0 {
		return domain.SaidaGrafo{}, nil
	}
	arquivos, err := a.Git.Arquivos(ctx, in.Worktree)
	if err != nil {
		return domain.SaidaGrafo{}, err
	}
	var fontes []domain.FonteGrafo
	for _, arq := range arquivos {
		l, ok := leitorDe(leitores, arq)
		if !ok {
			continue
		}
		if len(fontes) == maximoArquivosGrafo {
			break
		}
		fontes = append(fontes, domain.FonteGrafo{Caminho: arq, Raiz: l.raiz, Importa: lerImports(filepath.Join(in.Worktree, filepath.FromSlash(arq)), l.importa)})
	}
	nos := domain.MontarGrafo(fontes)
	out := domain.SaidaGrafo{Arquivos: len(fontes)}
	for _, n := range nos {
		out.Ligacoes += len(n.Importa)
	}
	var alterados []string
	if in.CommitBase != "" {
		if alterados, err = a.Git.ArquivosAlterados(ctx, in.Worktree, in.CommitBase); err != nil {
			return out, err
		}
	}
	b, err := json.Marshal(nos)
	if err != nil {
		return out, err
	}
	destino := filepath.Join(in.Worktree, filepath.FromSlash(domain.ArquivoGrafo))
	if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
		return out, err
	}
	if err := os.WriteFile(destino, b, 0o644); err != nil {
		return out, err
	}
	out.Texto = domain.TextoGrafo(nos, alterados)
	return out, nil
}

// leitorDe escolhe o componente de caminho mais específico que cobre o arquivo e aceita a extensão dele.
func leitorDe(ls []leitorGrafo, arq string) (leitorGrafo, bool) {
	var melhor leitorGrafo
	achou := false
	for _, l := range ls {
		dentro := l.raiz == "" || strings.HasPrefix(arq, l.raiz+"/")
		if dentro && slices.Contains(l.extensoes, path.Ext(arq)) && (!achou || len(l.raiz) > len(melhor.raiz)) {
			melhor, achou = l, true
		}
	}
	return melhor, achou
}

func lerImports(caminho string, res []*regexp.Regexp) []string {
	// Lstat: um link simbólico no repositório não pode levar a leitura para fora do worktree.
	info, err := os.Lstat(caminho)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maximoBytesFonte {
		return nil
	}
	b, err := os.ReadFile(caminho)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		for _, re := range res {
			for _, m := range re.FindAllStringSubmatch(strings.TrimSuffix(l, "\r"), -1) {
				if m[1] != "" && !slices.Contains(out, m[1]) {
					out = append(out, m[1])
				}
			}
		}
	}
	return out
}
