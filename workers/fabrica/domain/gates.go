package domain

import (
	"slices"
	"strings"

	"squad-chronos/comum/ecossistema"
	"squad-chronos/comum/perfil"
)

// LimiteIteracoesPadrao vale quando nem a entrada nem o perfil definem o limite.
const LimiteIteracoesPadrao = 2

// BranchBasePadrao vale quando o perfil não define politicas.branch_base.
const BranchBasePadrao = "main"

// GatePlanejado é um gate a executar em um componente.
type GatePlanejado struct {
	Componente  string
	Caminho     string
	Gate        string
	Comando     string
	Obrigatorio bool
}

// PlanoDeGates resolve, para cada componente pedido, os comandos de gate na ordem padronizada.
// Entram os gates obrigatórios e os opcionais listados no perfil que tenham comando definido.
// A decisão usa só o perfil e o pacote: nada aqui depende da linguagem do produto (ADR 0004).
func PlanoDeGates(p *perfil.Perfil, pacotes []ecossistema.Pacote, componentes []string) []GatePlanejado {
	obrigatorios := p.Politicas.GatesObrigatorios
	if len(obrigatorios) == 0 {
		obrigatorios = ecossistema.GatesObrigatoriosPadrao
	}
	var plano []GatePlanejado
	for _, c := range p.Componentes {
		if len(componentes) > 0 && !slices.Contains(componentes, c.ID) {
			continue
		}
		pac, ok := ecossistema.PorID(pacotes, c.Ecossistema)
		if !ok {
			continue
		}
		cmds := ecossistema.Resolver(pac, []string{c.Framework, c.Build, c.GerenciadorPacotes}, c.Comandos)
		for _, g := range ecossistema.Gates {
			obrigatorio := slices.Contains(obrigatorios, g)
			cmd := strings.TrimSpace(cmds[g])
			if !obrigatorio && (cmd == "" || !slices.Contains(p.Politicas.GatesOpcionais, g)) {
				continue
			}
			plano = append(plano, GatePlanejado{Componente: c.ID, Caminho: c.Caminho, Gate: g, Comando: cmd, Obrigatorio: obrigatorio})
		}
	}
	return plano
}

// ComponentesAfetados devolve os componentes cujos caminhos contêm algum dos arquivos alterados.
// Um arquivo pertence ao componente de caminho mais específico. Se nenhum arquivo cair em um
// componente (ex.: só documentação), devolve todos, para a verificação não ficar vazia.
func ComponentesAfetados(componentes []ComponentePerfil, arquivos []string) []string {
	var afetados []string
	for _, a := range arquivos {
		a = strings.TrimPrefix(strings.ReplaceAll(a, "\\", "/"), "./")
		melhor, tamanho := "", -1
		for _, c := range componentes {
			base := strings.Trim(strings.TrimPrefix(c.Caminho, "./"), "/")
			if base == "." || base == "" {
				if tamanho < 0 {
					melhor, tamanho = c.ID, 0
				}
				continue
			}
			if (a == base || strings.HasPrefix(a, base+"/")) && len(base) > tamanho {
				melhor, tamanho = c.ID, len(base)
			}
		}
		if melhor != "" && !slices.Contains(afetados, melhor) {
			afetados = append(afetados, melhor)
		}
	}
	if len(afetados) == 0 {
		for _, c := range componentes {
			afetados = append(afetados, c.ID)
		}
	}
	// Ordem do perfil, para o resultado não depender da ordem do diff.
	var ordenados []string
	for _, c := range componentes {
		if slices.Contains(afetados, c.ID) {
			ordenados = append(ordenados, c.ID)
		}
	}
	return ordenados
}

// ResumirPerfil converte o perfil no resumo que os workflows usam.
func ResumirPerfil(p *perfil.Perfil, pacotes []ecossistema.Pacote) ResumoPerfil {
	r := ResumoPerfil{Projeto: p.Projeto, LimiteIteracoes: p.Politicas.LimiteIteracoes, BranchBase: p.Politicas.BranchBase}
	if r.LimiteIteracoes <= 0 {
		r.LimiteIteracoes = LimiteIteracoesPadrao
	}
	if r.BranchBase == "" {
		r.BranchBase = BranchBasePadrao
	}
	for _, c := range p.Componentes {
		pac, _ := ecossistema.PorID(pacotes, c.Ecossistema)
		r.Componentes = append(r.Componentes, ComponentePerfil{ID: c.ID, Caminho: c.Caminho, Ambiente: pac.Ambiente})
	}
	return r
}
