package domain

import (
	"fmt"
	"strings"
)

// MarcadorResultado é trocado pela activity pelo caminho absoluto do arquivo de resultado.
const MarcadorResultado = "{{CHRONOS_RESULTADO}}"

// VariavelResultado é a variável de ambiente com o mesmo caminho, lida pelo on_complete do bmad-build-auto.
const VariavelResultado = "CHRONOS_RESULTADO"

// PastaImplementacao é onde o BMAD grava specs de story, sprint-status e trabalho adiado.
const PastaImplementacao = "_bmad-output/implementation-artifacts"

// ArquivoSprintPadrao é o sprint-status.yaml gerado pelo bmad-sprint-planning.
const ArquivoSprintPadrao = PastaImplementacao + "/sprint-status.yaml"

// Os prompts ficam em inglês: são instruções para a IA, e os skills BMAD também estão em inglês.
// O idioma das respostas e dos documentos é o configurado no BMAD do produto.

const regrasAutonomia = `You are running unattended inside an automated delivery pipeline. Never ask questions and never wait for input: when the skill would ask, take the most conservative option and record the assumption in your summary. If the skill offers a headless mode, use it.`

const rodapeResultado = `When you finish, write a JSON file to ` + MarcadorResultado + ` (create parent directories; never stage or commit that file) with exactly this shape:
{"status": "done" | "blocked", "summary": "<one paragraph>", "blocking_condition": "<empty unless blocked>"}`

const rodapeRevisao = `Review only. Do not change, stage or commit any file in the repository, and do not apply patches: skip every step that offers to fix findings or asks the user to choose.
When you finish, write a JSON file to ` + MarcadorResultado + ` (create parent directories) with exactly this shape:
{"status": "approved" | "changes-requested" | "blocked", "summary": "<one paragraph>", "blocking_condition": "<empty unless blocked>", "findings": [{"category": "decision-needed" | "patch" | "defer", "title": "<short>", "detail": "<what is wrong and what the fix must do>", "location": "<file:line>"}]}
Use "approved" only when there is no decision-needed and no patch finding. Rejected findings are left out.`

// invocar monta a chamada do skill no formato de cada CLI.
func invocar(cli, skill, argumentos string) string {
	if cli == "claude" {
		return strings.TrimSpace("/" + skill + " " + argumentos)
	}
	return fmt.Sprintf("Run the `%s` skill: read `.agents/skills/%s/SKILL.md` (or `.claude/skills/%s/SKILL.md`) and follow it exactly. Invocation prompt for the skill:\n\n%s", skill, skill, skill, argumentos)
}

// PromptImplementacao monta o primeiro despacho de uma story para o bmad-build-auto.
// O texto vai sem rodapé: o skill trata o prompt como intenção, e o resultado sai pelo on_complete.
func PromptImplementacao(cli string, e EntradaStory, orientacao, grafo string) string {
	var arg string
	switch {
	case e.ArquivoSpec != "":
		arg = e.ArquivoSpec
	case e.PastaSpec != "":
		arg = fmt.Sprintf("spec folder: %s\nstory id: %s", e.PastaSpec, e.Story)
	default:
		arg = "Implement story " + e.Story
		if e.Titulo != "" {
			arg += " (" + e.Titulo + ")"
		}
		arg += " from the epics in the planning artifacts."
	}
	for _, extra := range []string{e.Instrucoes, orientacao, grafo} {
		if s := strings.TrimSpace(extra); s != "" {
			arg += "\n\n" + s
		}
	}
	return invocar(cli, SkillBuildAuto, arg)
}

// PromptCorrecao pede uma correção focada, com a saída dos gates ou os achados da revisão como contexto.
func PromptCorrecao(cli string, e EntradaStory, arquivoSpec, problemas, orientacao, grafo string) string {
	arg := "Fix story " + e.Story + " so that it passes the quality gates and resolves the review findings listed below. Keep the story scope; do not rewrite unrelated code."
	if arquivoSpec != "" {
		arg += "\nStory spec (context, do not re-implement it from scratch): " + arquivoSpec
	}
	arg += "\n\n" + strings.TrimSpace(problemas)
	if s := strings.TrimSpace(orientacao); s != "" {
		arg += "\n\nHuman guidance:\n" + s
	}
	if grafo != "" {
		arg += "\n\n" + grafo
	}
	return invocar(cli, SkillBuildAuto, arg)
}

// PromptNovaRevisao redespacha um spec concluído: o bmad-build-auto faz uma passada de revisão de acompanhamento.
func PromptNovaRevisao(cli, arquivoSpec string) string {
	return invocar(cli, SkillBuildAuto, arquivoSpec)
}

// PromptRevisao monta a revisão independente (bmad-code-review) de uma story.
func PromptRevisao(cli string, e EntradaStory, arquivoSpec, commitBase, grafo string) string {
	arg := "Review the changes of story " + e.Story + " on the current branch: every commit after " + commitBase + " (use `git diff " + commitBase + "...HEAD`)."
	if arquivoSpec != "" {
		arg += "\nStory spec: " + arquivoSpec
	}
	if grafo != "" {
		arg += "\n\n" + grafo
	}
	return invocar(cli, SkillCodeReview, arg) + "\n\n---\n" + regrasAutonomia + "\n" + rodapeRevisao
}

// PromptPlanejamento monta um passo das fases 1 a 3.
func PromptPlanejamento(cli, skill, briefing, ajustes string) string {
	arg := "Create or update the artifact for this product, headless."
	if s := strings.TrimSpace(briefing); s != "" {
		arg += "\n\nInput:\n" + s
	}
	if s := strings.TrimSpace(ajustes); s != "" {
		arg += "\n\nA reviewer asked for these changes to the previous version. Update the existing artifact instead of starting over:\n" + s
	}
	return invocar(cli, skill, arg) + "\n\n---\n" + regrasAutonomia + "\n" + rodapeResultado
}

// SpecEsperado devolve o caminho ou glob do spec em que o bmad-build-auto grava o status da story.
func SpecEsperado(e EntradaStory) string {
	switch {
	case e.ArquivoSpec != "":
		return e.ArquivoSpec
	case e.PastaSpec != "":
		return strings.TrimSuffix(e.PastaSpec, "/") + "/stories/" + e.Story + "-*.md"
	default:
		return PastaImplementacao + "/spec-*" + Slug(e.Story) + "*.md"
	}
}

// OnCompleteBuildAuto é a instrução gravada em _bmad/custom/bmad-build-auto.toml do produto (onboarding).
const OnCompleteBuildAuto = `If the environment variable ` + VariavelResultado + ` is set, write to that path (create parent directories; never stage or commit that file) a JSON object with exactly these keys: "status" (the final status), "blocking_condition" (empty unless blocked), "spec_file" (the spec file path relative to the project root), "followup_review_recommended" (true or false) and "summary" (one paragraph).`

const limiteContexto = 12000

const cabecalhoGates = "Quality gates that failed (the pipeline runs them again after your fix):\n"

// ContextoGates resume os gates que falharam para o prompt de correção. O cabeçalho fica sempre, e o
// orçamento é dividido entre os gates vermelhos: cada um guarda a cauda da própria saída, então nenhum
// gate some quando vários falham ao mesmo tempo. O que um gate curto não usa vai para os outros.
func ContextoGates(v SaidaVerificacoes) string {
	var falhos []ResultadoGate
	for _, g := range v.Gates {
		if g.Status == GateFalhou && g.Obrigatorio {
			falhos = append(falhos, g)
		}
	}
	var b strings.Builder
	b.WriteString(cabecalhoGates)
	titulos := make([]string, len(falhos))
	usado := len(cabecalhoGates)
	for i, g := range falhos {
		titulos[i] = "\n### component `" + g.Componente + "`, gate `" + g.Gate + "`\ncommand: " + Cauda(g.Comando, 300) + "\noutput (tail):\n"
		usado += len(titulos[i]) + 1
	}
	if usado > limiteContexto {
		return contextoSoTitulos(&b, falhos, titulos)
	}
	cotas := dividirOrcamento(falhos, limiteContexto-usado)
	for i, g := range falhos {
		b.WriteString(titulos[i] + Cauda(g.Saida, cotas[i]) + "\n")
	}
	return b.String()
}

// dividirOrcamento reparte `total` bytes entre as saídas: quem cabe na cota igual leva tudo, e a sobra
// é dividida de novo entre os demais, até ninguém mais caber inteiro.
func dividirOrcamento(falhos []ResultadoGate, total int) []int {
	cotas := make([]int, len(falhos))
	pendentes := make([]int, 0, len(falhos))
	for i := range falhos {
		pendentes = append(pendentes, i)
	}
	for len(pendentes) > 0 {
		cota := total / len(pendentes)
		var restantes []int
		for _, i := range pendentes {
			if n := len(falhos[i].Saida); n <= cota {
				cotas[i], total = n, total-n
			} else {
				restantes = append(restantes, i)
			}
		}
		if len(restantes) == len(pendentes) {
			for _, i := range restantes {
				cotas[i] = cota
			}
			break
		}
		pendentes = restantes
	}
	return cotas
}

// contextoSoTitulos é o caso extremo em que nem os títulos cabem: entram os que cabem, e os demais
// são nomeados numa linha, para a correção saber quais gates ainda falham.
func contextoSoTitulos(b *strings.Builder, falhos []ResultadoGate, titulos []string) string {
	for i := range falhos {
		if b.Len()+len(titulos[i])+1 > limiteContexto {
			nomes := make([]string, 0, len(falhos)-i)
			for _, g := range falhos[i:] {
				nomes = append(nomes, g.Componente+"/"+g.Gate)
			}
			b.WriteString("\nAlso failed (output omitted): " + Cauda(strings.Join(nomes, ", "), 2000) + "\n")
			break
		}
		b.WriteString(titulos[i] + "\n")
	}
	return b.String()
}

// ContextoGatesLegado é o resumo anterior, com um corte só no texto inteiro. Fica só para o ramo
// workflow.DefaultVersion de execuções iniciadas antes da versão "contexto-gates-por-gate".
func ContextoGatesLegado(v SaidaVerificacoes) string {
	var b strings.Builder
	b.WriteString(cabecalhoGates)
	for _, g := range v.Gates {
		if g.Status != GateFalhou || !g.Obrigatorio {
			continue
		}
		b.WriteString("\n### component `" + g.Componente + "`, gate `" + g.Gate + "`\ncommand: " + g.Comando + "\noutput (tail):\n" + g.Saida + "\n")
	}
	return Cauda(b.String(), limiteContexto)
}

// ContextoAchados lista os achados de revisão que a implementação precisa resolver.
func ContextoAchados(achados []Achado, categoria string) string {
	var b strings.Builder
	b.WriteString("Review findings to resolve:\n")
	for _, a := range achados {
		if a.Categoria != categoria {
			continue
		}
		b.WriteString("\n- " + a.Titulo)
		if a.Local != "" {
			b.WriteString(" [" + a.Local + "]")
		}
		if a.Detalhe != "" {
			b.WriteString(" — " + a.Detalhe)
		}
	}
	return Cauda(b.String(), limiteContexto)
}

// Cauda devolve os últimos `n` bytes de `s`, sem cortar um caractere UTF-8 ao meio.
func Cauda(s string, n int) string {
	if len(s) <= n {
		return s
	}
	corte := len(s) - n
	for corte < len(s) && s[corte]&0xC0 == 0x80 {
		corte++
	}
	return "…" + s[corte:]
}
