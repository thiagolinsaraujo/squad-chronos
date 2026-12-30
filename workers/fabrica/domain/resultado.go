package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// resultadoArquivo é o JSON que a IA grava no arquivo de resultado (chaves em inglês, como nos skills BMAD).
type resultadoArquivo struct {
	Status   string          `json:"status"`
	Summary  string          `json:"summary"`
	Blocking string          `json:"blocking_condition"`
	SpecFile string          `json:"spec_file"`
	FollowUp bool            `json:"followup_review_recommended"`
	Findings json.RawMessage `json:"findings"`
	Analysis *analiseBruta   `json:"analysis"`
	Attack   *RodadaAtaque   `json:"attack"`
}

// NormalizarStatus converte os status dos skills para os da fábrica; "" quando não reconhece.
func NormalizarStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(strings.ReplaceAll(s, "_", "-"))) {
	case "done", "complete", "completed", "approved", "pass", "ok":
		return StatusConcluido
	case "blocked", "fail", "failed":
		return StatusBloqueado
	case "changes-requested", "changes", "needs-changes":
		return StatusMudancas
	}
	return ""
}

// LerResultado interpreta o arquivo de resultado gravado pela IA.
func LerResultado(b []byte) (ResultadoSkill, error) {
	b = bytes.TrimSpace(b)
	// Tolera o JSON embrulhado em bloco de código.
	if i, j := bytes.IndexByte(b, '{'), bytes.LastIndexByte(b, '}'); i >= 0 && j > i {
		b = b[i : j+1]
	}
	var a resultadoArquivo
	if err := json.Unmarshal(b, &a); err != nil {
		return ResultadoSkill{}, err
	}
	r := ResultadoSkill{
		Status: NormalizarStatus(a.Status), Resumo: a.Summary, Motivo: a.Blocking,
		ArquivoSpec: a.SpecFile, RecomendaNovaRevisao: a.FollowUp, Origem: "arquivo-resultado",
	}
	if r.Status == "" {
		return r, errors.New("status ausente ou desconhecido: " + a.Status)
	}
	// `findings` é lista de objetos na revisão; outros skills usam lista de textos, que não interessa aqui.
	var achados []struct {
		Category string `json:"category"`
		Title    string `json:"title"`
		Detail   string `json:"detail"`
		Location string `json:"location"`
	}
	if len(a.Findings) > 0 && json.Unmarshal(a.Findings, &achados) == nil {
		for _, f := range achados {
			cat := strings.ToLower(strings.TrimSpace(f.Category))
			if cat == "" || f.Title == "" {
				continue
			}
			r.Achados = append(r.Achados, Achado{Categoria: cat, Titulo: f.Title, Detalhe: f.Detail, Local: f.Location})
		}
	}
	if a.Analysis != nil {
		r.Analise = a.Analysis.normalizar()
	}
	if a.Attack != nil {
		r.Ataque = a.Attack.normalizar()
	}
	// Uma revisão com achados a resolver nunca conta como aprovada, diga o que disser o status.
	if r.Status == StatusConcluido && (TemAchado(r.Achados, "patch") || TemAchado(r.Achados, "decision-needed")) {
		r.Status = StatusMudancas
	}
	return r, nil
}

// TemAchado informa se há achado da categoria.
func TemAchado(as []Achado, categoria string) bool {
	for _, a := range as {
		if a.Categoria == categoria {
			return true
		}
	}
	return false
}

// AdiadosDosAchados converte os achados `defer` de uma revisão em itens adiados.
func AdiadosDosAchados(story string, as []Achado) []ItemAdiado {
	var out []ItemAdiado
	for _, a := range as {
		if a.Categoria == "defer" {
			out = append(out, ItemAdiado{Story: story, Resumo: a.Titulo, Evidencia: a.Detalhe, Local: a.Local})
		}
	}
	return out
}

// SepararFrontmatter devolve o YAML entre os marcadores `---` e o corpo que vem depois.
func SepararFrontmatter(b []byte) (frontmatter, corpo []byte, ok bool) {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return nil, b, false
	}
	fim := bytes.Index(b[4:], []byte("\n---"))
	if fim < 0 {
		return nil, b, false
	}
	resto := b[4+fim+4:]
	if i := bytes.IndexByte(resto, '\n'); i >= 0 {
		resto = resto[i+1:]
	} else {
		resto = nil
	}
	return b[4 : 4+fim+1], resto, true
}

type frontmatterSpec struct {
	Status   string `yaml:"status"`
	FollowUp bool   `yaml:"followup_review_recommended"`
	Deferred []struct {
		Summary  string `yaml:"summary"`
		Evidence string `yaml:"evidence"`
		Location string `yaml:"location"`
		Severity string `yaml:"severity"`
	} `yaml:"deferred"`
}

var linhaBloqueio = regexp.MustCompile(`(?mi)^\s*(?:[-*]\s*)?\**blocking condition\**\s*:\s*(.+)$`)

// StatusDoSpec devolve o status cru do frontmatter de um spec de story ("" se não houver).
func StatusDoSpec(b []byte) string {
	fm, _, ok := SepararFrontmatter(b)
	if !ok {
		return ""
	}
	var f frontmatterSpec
	if yaml.Unmarshal(fm, &f) != nil {
		return ""
	}
	return strings.TrimSpace(f.Status)
}

// LerSpec extrai o resultado de uma execução do bmad-build-auto a partir do spec da story.
// Só `done` e `blocked` são finais: qualquer outro status quer dizer que a execução não terminou.
func LerSpec(story string, b []byte) (ResultadoSkill, error) {
	fm, corpo, ok := SepararFrontmatter(b)
	if !ok {
		return ResultadoSkill{}, errors.New("spec sem frontmatter")
	}
	var f frontmatterSpec
	if err := yaml.Unmarshal(fm, &f); err != nil {
		return ResultadoSkill{}, err
	}
	r := ResultadoSkill{RecomendaNovaRevisao: f.FollowUp, Origem: "spec"}
	switch strings.ToLower(strings.TrimSpace(f.Status)) {
	case "done":
		r.Status = StatusConcluido
	case "blocked":
		r.Status = StatusBloqueado
		if m := linhaBloqueio.FindAllSubmatch(corpo, -1); len(m) > 0 {
			r.Motivo = strings.TrimSpace(string(m[len(m)-1][1]))
		}
	default:
		return r, errors.New("spec com status não final: " + f.Status)
	}
	for _, d := range f.Deferred {
		if strings.TrimSpace(d.Summary) == "" {
			continue
		}
		r.Adiados = append(r.Adiados, ItemAdiado{
			Story: story, Resumo: strings.TrimSpace(d.Summary), Evidencia: strings.TrimSpace(d.Evidence),
			Local: strings.TrimSpace(d.Location), Severidade: strings.TrimSpace(d.Severity),
		})
	}
	return r, nil
}

var linhaStatus = regexp.MustCompile(`(?m)^status:[ \t]*\S.*$`)

// ReabrirSpec troca `status: blocked` por `status: draft`, para o bmad-build-auto replanejar a story.
func ReabrirSpec(b []byte) ([]byte, bool) {
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	fm, _, ok := SepararFrontmatter(b)
	if !ok || !strings.EqualFold(StatusDoSpec(b), "blocked") {
		return b, false
	}
	novo := linhaStatus.ReplaceAll(fm, []byte("status: draft"))
	return bytes.Replace(b, fm, novo, 1), true
}
