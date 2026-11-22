package domain

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// EntradaStories é uma entrada do stories.yaml (bmad-spec, assets/stories-schema.md).
type EntradaStories struct {
	ID             string `yaml:"id"`
	Title          string `yaml:"title"`
	Description    string `yaml:"description"`
	DoneCheckpoint bool   `yaml:"done_checkpoint"`
	InvokeDevWith  string `yaml:"invoke_dev_with"`
}

// LerStories interpreta o stories.yaml, na ordem de execução.
func LerStories(b []byte) ([]EntradaStories, error) {
	var es []EntradaStories
	if err := yaml.Unmarshal(b, &es); err != nil {
		return nil, err
	}
	vistos := map[string]bool{}
	for _, e := range es {
		if strings.TrimSpace(e.ID) == "" {
			return nil, errors.New("stories.yaml: entrada sem id")
		}
		if vistos[e.ID] {
			return nil, fmt.Errorf("stories.yaml: id %q repetido", e.ID)
		}
		vistos[e.ID] = true
	}
	return es, nil
}

// ProximaDoSpec escolhe a primeira story do stories.yaml que ainda não terminou.
// `status` traz o status do spec de cada story que já tem arquivo (id → status do frontmatter).
// As stories rodam em ordem: uma story bloqueada para a fila até uma pessoa resolver.
func ProximaDoSpec(pasta string, es []EntradaStories, status map[string]string, ignorar []string) SaidaSelecao {
	var out SaidaSelecao
	for _, e := range es {
		st := strings.ToLower(status[e.ID])
		if st == "done" || slices.Contains(ignorar, e.ID) {
			continue
		}
		out.Pendentes++
		if out.Encontrada || len(out.Bloqueadas) > 0 {
			continue
		}
		if st == "blocked" {
			out.Bloqueadas = append(out.Bloqueadas, e.ID)
			continue
		}
		out.Encontrada = true
		out.Story = StorySelecionada{
			ID: e.ID, Titulo: e.Title, PastaSpec: pasta,
			Instrucoes: strings.TrimSpace(e.InvokeDevWith), PausarAoConcluir: e.DoneCheckpoint,
		}
	}
	return out
}

var (
	chaveEpico         = regexp.MustCompile(`^epic-\d+$`)
	chaveRetrospectiva = regexp.MustCompile(`-retrospective$`)
)

// ProximaDoSprint escolhe a primeira story não concluída de `development_status`, na ordem do arquivo.
func ProximaDoSprint(arquivo string, b []byte, ignorar []string) (SaidaSelecao, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return SaidaSelecao{}, err
	}
	var out SaidaSelecao
	mapa := filho(&doc, "development_status")
	if mapa == nil || mapa.Kind != yaml.MappingNode {
		return out, errors.New("sprint-status.yaml sem development_status")
	}
	for i := 0; i+1 < len(mapa.Content); i += 2 {
		chave, st := mapa.Content[i].Value, strings.ToLower(mapa.Content[i+1].Value)
		if chaveEpico.MatchString(chave) || chaveRetrospectiva.MatchString(chave) || st == "done" || slices.Contains(ignorar, chave) {
			continue
		}
		out.Pendentes++
		if !out.Encontrada {
			out.Encontrada = true
			out.Story = StorySelecionada{ID: chave, Titulo: strings.ReplaceAll(chave, "-", " "), ArquivoSprint: arquivo}
		}
	}
	return out, nil
}

func filho(n *yaml.Node, chave string) *yaml.Node {
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == chave {
			return n.Content[i+1]
		}
	}
	return nil
}

// AtualizarSprint troca o status de uma chave do sprint-status.yaml, preservando comentários e ordem.
func AtualizarSprint(b []byte, chave, status string) ([]byte, bool) {
	re := regexp.MustCompile(`(?m)^([ \t]+` + regexp.QuoteMeta(chave) + `:[ \t]*)([A-Za-z-]+)([ \t]*(?:#.*)?)$`)
	mudou := false
	novo := re.ReplaceAllFunc(b, func(linha []byte) []byte {
		m := re.FindSubmatch(linha)
		if string(m[2]) == status {
			return linha
		}
		mudou = true
		return bytes.Join([][]byte{m[1], []byte(status), m[3]}, nil)
	})
	return novo, mudou
}

// TextoAdiados formata os itens adiados para o deferred-work.md do BMAD.
func TextoAdiados(story, data string, itens []ItemAdiado) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n## Deferred from: story %s (%s)\n\n", story, data)
	for _, i := range itens {
		fmt.Fprintf(&b, "- %s", i.Resumo)
		if i.Local != "" {
			fmt.Fprintf(&b, " [%s]", i.Local)
		}
		if i.Severidade != "" {
			fmt.Fprintf(&b, " (%s)", i.Severidade)
		}
		if i.Evidencia != "" {
			fmt.Fprintf(&b, " — %s", strings.ReplaceAll(strings.TrimSpace(i.Evidencia), "\n", " "))
		}
		b.WriteString("\n")
	}
	return b.String()
}
