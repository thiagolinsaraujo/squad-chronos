package domain

import (
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Contexto em grafos (ADR 0011): quem importa quem, lido dos imports com os padrões do pacote de ecossistema.
// É aproximado de propósito: resolve o alvo pelo caminho, sem compilador e sem conhecer a linguagem (ADR 0004).

// EntradaGrafo é a entrada de GerarGrafo.
type EntradaGrafo struct {
	Worktree string `json:"worktree"`
	// CommitBase permite destacar os arquivos alterados desde ele.
	CommitBase string `json:"commitBase,omitempty"`
}

// SaidaGrafo é a saída de GerarGrafo. Texto vazio quer dizer que não há grafo a mostrar.
type SaidaGrafo struct {
	Texto    string `json:"texto,omitempty"`
	Arquivos int    `json:"arquivos"`
	Ligacoes int    `json:"ligacoes"`
}

// ArquivoGrafo é o grafo inteiro, relativo ao worktree. A pasta é ignorada pelo Git.
const ArquivoGrafo = ".chronos/tmp/grafo.json"

// FonteGrafo é um arquivo de código com os imports crus.
type FonteGrafo struct {
	Caminho string
	// Raiz é o caminho do componente ("" para a raiz do repositório).
	Raiz    string
	Importa []string
}

// NoGrafo é um arquivo ou uma pasta importada como módulo.
type NoGrafo struct {
	Importa      []string `json:"importa,omitempty"`
	ImportadoPor []string `json:"importado_por,omitempty"`
}

func semExtensao(c string) string { return strings.TrimSuffix(c, path.Ext(c)) }

// MontarGrafo liga cada arquivo ao que ele importa dentro do repositório. Import externo ou ambíguo não vira ligação.
func MontarGrafo(fontes []FonteGrafo) map[string]*NoGrafo {
	nos := map[string]*NoGrafo{}
	exatos := map[string]string{}    // caminho sem extensão, ou pasta → nó
	sufixos := map[string][]string{} // sufixo com dois ou mais segmentos → nós
	registrar := func(chave, no string) {
		if _, ja := exatos[chave]; ja {
			return
		}
		exatos[chave] = no
		segs := strings.Split(chave, "/")
		for i := 0; i+2 <= len(segs); i++ {
			s := strings.Join(segs[i:], "/")
			sufixos[s] = append(sufixos[s], no)
		}
	}
	for _, f := range fontes {
		nos[f.Caminho] = &NoGrafo{}
		registrar(semExtensao(f.Caminho), f.Caminho)
	}
	for _, f := range fontes {
		dir := path.Dir(f.Caminho)
		if dir == "." {
			continue
		}
		// `index` e `__init__` representam a pasta; sem eles, a pasta é o nó.
		if base := path.Base(semExtensao(f.Caminho)); base == "index" || base == "__init__" || base == "mod" {
			if atual, ja := exatos[dir]; !ja || atual == dir {
				exatos[dir] = f.Caminho
				segs := strings.Split(dir, "/")
				for i := 0; i+2 <= len(segs); i++ {
					sufixos[strings.Join(segs[i:], "/")] = []string{f.Caminho}
				}
			}
			continue
		}
		registrar(dir, dir)
	}

	for _, f := range fontes {
		for _, imp := range f.Importa {
			alvo := resolver(f, imp, exatos, sufixos)
			if alvo == "" || alvo == f.Caminho {
				continue
			}
			if nos[alvo] == nil {
				nos[alvo] = &NoGrafo{}
			}
			if !slices.Contains(nos[f.Caminho].Importa, alvo) {
				nos[f.Caminho].Importa = append(nos[f.Caminho].Importa, alvo)
				nos[alvo].ImportadoPor = append(nos[alvo].ImportadoPor, f.Caminho)
			}
		}
	}
	for _, n := range nos {
		sort.Strings(n.Importa)
		sort.Strings(n.ImportadoPor)
	}
	return nos
}

func resolver(f FonteGrafo, imp string, exatos map[string]string, sufixos map[string][]string) string {
	imp = strings.TrimSpace(imp)
	if strings.HasPrefix(imp, "./") || strings.HasPrefix(imp, "../") {
		alvo := path.Join(path.Dir(f.Caminho), imp)
		if no, ok := exatos[alvo]; ok {
			return no
		}
		return exatos[semExtensao(alvo)]
	}
	if _, resto, ok := strings.Cut(imp, ":"); ok && !strings.Contains(imp, "::") {
		imp = resto // package:app/x.dart
	}
	if strings.Contains(imp, "/") {
		switch path.Ext(imp) {
		case ".dart", ".js", ".ts", ".rb":
			imp = semExtensao(imp)
		}
	} else {
		imp = strings.NewReplacer("::", "/", `\`, "/", ".", "/").Replace(imp)
	}
	var segs []string
	for _, s := range strings.Split(imp, "/") {
		if s != "" && s != "@" && s != "~" && s != "crate" && s != "self" && s != "super" {
			segs = append(segs, s)
		}
	}
	// Do alvo inteiro ao mais curto; depois sem o último segmento, que pode ser um símbolo do módulo.
	for corte := 0; corte <= 1; corte++ {
		alvo := segs[:max(0, len(segs)-corte)]
		for k := range alvo {
			s := strings.Join(alvo[k:], "/")
			if no, ok := exatos[path.Join(f.Raiz, s)]; ok && (k == 0 || corte == 0) {
				return no
			}
			if nos := sufixos[s]; len(alvo)-k >= 2 && len(nos) == 1 {
				return nos[0]
			}
		}
	}
	return ""
}

const limiteTextoGrafo = 4000

// TextoGrafo resume o grafo para o prompt: os nós mais importados e a vizinhança dos arquivos alterados.
func TextoGrafo(nos map[string]*NoGrafo, alterados []string) string {
	var centrais []string
	ligacoes := 0
	for c, n := range nos {
		ligacoes += len(n.Importa)
		if len(n.ImportadoPor) >= 2 {
			centrais = append(centrais, c)
		}
	}
	if ligacoes == 0 {
		return ""
	}
	sort.Slice(centrais, func(i, j int) bool {
		a, b := len(nos[centrais[i]].ImportadoPor), len(nos[centrais[j]].ImportadoPor)
		return a > b || a == b && centrais[i] < centrais[j]
	})
	linhas := []string{
		"Code graph built by the pipeline from import statements. It is approximate: use it to decide what to read, and confirm in the code. The full graph (file -> importa, importado_por) is in " + ArquivoGrafo + ".",
	}
	var vizinhos []string
	for _, a := range alterados {
		n := nos[a]
		if n == nil {
			continue
		}
		por := slices.Clone(n.ImportadoPor)
		if d := nos[path.Dir(a)]; d != nil { // importado como pasta (pacote)
			por = append(por, d.ImportadoPor...)
		}
		sort.Strings(por)
		por = slices.Compact(por)
		vizinhos = append(vizinhos, "- "+a+" <- "+resumir(por)+"; imports "+resumir(n.Importa))
	}
	if len(vizinhos) > 0 {
		linhas = append(append(linhas, "Changed files, who imports them (what the change can break) and what they import:"), vizinhos...)
	}
	if len(centrais) > 0 {
		linhas = append(linhas, "Most imported files and packages:")
		for _, c := range centrais[:min(15, len(centrais))] {
			linhas = append(linhas, "- "+c+" ("+strconv.Itoa(len(nos[c].ImportadoPor))+" importers)")
		}
	}
	var b strings.Builder
	for _, l := range linhas {
		if b.Len()+len(l)+1 > limiteTextoGrafo {
			b.WriteString("(truncated: see the full graph)")
			break
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimSpace(b.String())
}

func resumir(cs []string) string {
	if len(cs) == 0 {
		return "nothing"
	}
	if len(cs) > 6 {
		return strings.Join(cs[:6], ", ") + " (+" + strconv.Itoa(len(cs)-6) + ")"
	}
	return strings.Join(cs, ", ")
}
