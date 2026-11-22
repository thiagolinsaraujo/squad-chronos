package domain

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// CLIs conhecidas, na ordem das filas base.
var CLIs = []string{"claude", "codex", "gemini"}

// RoteamentoPadrao segue o ADR 0003: implementação no Claude (o bmad-build-auto exige subagentes)
// e revisão em outra CLI, para manter a segregação de funções.
func RoteamentoPadrao() Roteamento {
	return Roteamento{Planejamento: FilaClaude, Implementacao: FilaClaude, Revisao: FilaCodex}
}

// Completar preenche com o padrão as filas que vieram vazias.
func (r Roteamento) Completar() Roteamento {
	p := RoteamentoPadrao()
	if r.Planejamento == "" {
		r.Planejamento = p.Planejamento
	}
	if r.Implementacao == "" {
		r.Implementacao = p.Implementacao
	}
	if r.Revisao == "" {
		r.Revisao = p.Revisao
		if !r.PermitirMesmaCLI && r.Revisao == r.Implementacao {
			r.Revisao = FilaClaude
		}
	}
	return r
}

// Aplicar sobrepõe as filas informadas em `novo` (signal alterarRoteamento); campos vazios não mudam.
func (r Roteamento) Aplicar(novo Roteamento) Roteamento {
	if novo.Planejamento != "" {
		r.Planejamento = novo.Planejamento
	}
	if novo.Implementacao != "" {
		r.Implementacao = novo.Implementacao
	}
	if novo.Revisao != "" {
		r.Revisao = novo.Revisao
	}
	if novo.PermitirMesmaCLI {
		r.PermitirMesmaCLI = true
	}
	return r
}

// Validar confere os nomes das filas e a segregação de funções.
// Percorre uma lista em ordem fixa: é chamada de dentro de workflows, onde a ordem de um mapa quebraria o replay.
func (r Roteamento) Validar() error {
	for _, par := range []struct{ nome, fila string }{
		{"planejamento", r.Planejamento}, {"implementacao", r.Implementacao}, {"revisao", r.Revisao},
	} {
		if _, err := CLIDaFila(par.fila); err != nil {
			return fmt.Errorf("roteamento.%s: %w", par.nome, err)
		}
	}
	impl, _ := CLIDaFila(r.Implementacao)
	rev, _ := CLIDaFila(r.Revisao)
	if impl == rev && !r.PermitirMesmaCLI {
		return fmt.Errorf("roteamento: revisao e implementacao usam a mesma CLI (%s); use outra fila ou permitirMesmaCli", impl)
	}
	return nil
}

var filaValida = regexp.MustCompile(`^ia-([a-z]+)(?:-([a-z0-9][a-z0-9-]*))?$`)

// CLIDaFila extrai a CLI de uma fila `ia-<cli>` ou `ia-<cli>-<ambiente>`.
func CLIDaFila(fila string) (string, error) {
	m := filaValida.FindStringSubmatch(fila)
	if m == nil {
		return "", fmt.Errorf("fila %q fora do padrão ia-<cli>[-<ambiente>]", fila)
	}
	for _, c := range CLIs {
		if c == m[1] {
			return c, nil
		}
	}
	return "", fmt.Errorf("fila %q: CLI %q desconhecida (use %s)", fila, m[1], strings.Join(CLIs, ", "))
}

// Fila acrescenta o ambiente à fila base; uma fila que já tem ambiente não muda.
func Fila(base, ambiente string) string {
	m := filaValida.FindStringSubmatch(base)
	if ambiente == "" || m == nil || m[2] != "" {
		return base
	}
	return base + "-" + ambiente
}

// AmbienteDaStory devolve o ambiente exigido pelos componentes da story (todos, se `ids` vier vazio).
// Componentes com ambientes diferentes não cabem em um worker só: a story precisa ser dividida.
// Usa só listas, em ordem estável, porque roda dentro de workflows.
func AmbienteDaStory(componentes []ComponentePerfil, ids []string) (string, error) {
	var ambientes []string
	for _, id := range ids {
		if !slices.ContainsFunc(componentes, func(c ComponentePerfil) bool { return c.ID == id }) {
			return "", fmt.Errorf("componente %q não existe no perfil", id)
		}
	}
	for _, c := range componentes {
		if len(ids) > 0 && !slices.Contains(ids, c.ID) {
			continue
		}
		if c.Ambiente != "" && !slices.Contains(ambientes, c.Ambiente) {
			ambientes = append(ambientes, c.Ambiente)
		}
	}
	switch len(ambientes) {
	case 0:
		return "", nil
	case 1:
		return ambientes[0], nil
	}
	sort.Strings(ambientes)
	return "", fmt.Errorf("a story envolve ambientes de worker diferentes (%s); informe os componentes ou divida a story", strings.Join(ambientes, ", "))
}

var naoSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug normaliza um texto para uso em ids de workflow, ramos e pastas.
func Slug(s string) string {
	return strings.Trim(naoSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// RamoDaStory é o nome do branch de uma story.
func RamoDaStory(story string) string { return "chronos/story-" + Slug(story) }

// IDWorkflowStory é o id determinístico do StoryWorkflow.
func IDWorkflowStory(projeto, story string) string {
	return "story-" + Slug(projeto) + "-" + Slug(story)
}

// IDWorkflow monta o id dos workflows por projeto (`sprint-<projeto>`, `onboarding-<projeto>`...).
func IDWorkflow(prefixo, projeto string) string { return prefixo + "-" + Slug(projeto) }
