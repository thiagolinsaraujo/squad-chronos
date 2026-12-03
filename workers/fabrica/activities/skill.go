package activities

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"squad-chronos/workers/fabrica/adapters"
	"squad-chronos/workers/fabrica/domain"
)

// ExecutarSkill roda um skill BMAD na CLI desta fila, em modo não interativo, dentro do worktree.
//
// A IA não é idempotente, então a repetição é contida de duas formas: o arquivo de resultado tem
// nome derivado do workflow e da activity, e uma tentativa que encontra o arquivo já gravado
// devolve o resultado sem rodar a CLI de novo; e o bmad-build-auto retoma do status do spec.
func (a *Atividades) ExecutarSkill(ctx context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
	if in.Worktree == "" || in.Prompt == "" {
		return domain.ResultadoSkill{}, definitivo(domain.ErroEntradaInvalida, errors.New("worktree e prompt são obrigatórios"))
	}
	if !existe(in.Worktree) {
		return domain.ResultadoSkill{}, definitivo(domain.ErroEntradaInvalida, errors.New("worktree não existe nesta máquina: "+in.Worktree))
	}
	arquivo := arquivoResultado(ctx, in)
	if r, ok := a.lerArquivoResultado(in, arquivo); ok {
		r.Reaproveitado = true // sem duração nem consumo: o workflow não conta como execução
		return r, nil
	}

	prompt := strings.ReplaceAll(in.Prompt, domain.MarcadorResultado, arquivo)
	nome, args, stdin, err := adapters.ComandoCLI(a.CLI, prompt)
	if err != nil {
		return domain.ResultadoSkill{}, definitivo(domain.ErroCLIAusente, err)
	}
	if !adapters.Existe(nome) {
		return domain.ResultadoSkill{}, definitivo(domain.ErroCLIAusente, fmt.Errorf("a CLI %s não está instalada neste worker", nome))
	}
	if err := os.MkdirAll(filepath.Dir(arquivo), 0o755); err != nil {
		return domain.ResultadoSkill{}, err
	}

	saida, err := adapters.Rodar(ctx, adapters.Execucao{
		Dir: in.Worktree, Nome: nome, Args: args, Stdin: stdin,
		Env:   []string{domain.VariavelResultado + "=" + arquivo},
		Pulso: func(d time.Duration) { pulso(ctx, int(d.Seconds())) },
	})
	if err != nil {
		return domain.ResultadoSkill{}, err
	}

	r, ok := a.lerArquivoResultado(in, arquivo)
	if !ok {
		r, ok = lerSpecEsperado(in)
	}
	if !ok {
		switch {
		case saida.Codigo != 0:
			// Sem resultado e com erro: costuma ser transitório (limite de uso, rede). Repete.
			return domain.ResultadoSkill{}, temporal.NewApplicationError(
				fmt.Sprintf("%s terminou com código %d: %s", nome, saida.Codigo, domain.Cauda(saida.Saida, 1500)), "FalhaDaCLI")
		case in.Skill == domain.SkillBuildAuto && in.SpecEsperado == "":
			// Correção sem spec próprio: os gates, que rodam em seguida, são a verificação objetiva.
			r = domain.ResultadoSkill{Status: domain.StatusConcluido, Origem: "saida"}
		default:
			r = domain.ResultadoSkill{Status: domain.StatusBloqueado, Origem: "saida",
				Motivo: "a CLI terminou sem gravar o resultado; confira a autenticação da CLI e a saída desta execução"}
		}
	}
	r.CLI, r.CodigoSaida = a.CLI, saida.Codigo
	r.DuracaoSegundos = int(saida.Duracao.Seconds())
	r.FimDaSaida = domain.Cauda(saida.Saida, 3000)
	// Só a execução que rodou a CLI tem consumo; a retentativa que reaproveita o arquivo fica sem.
	r.Consumo, r.Turnos = adapters.LerConsumo(a.CLI, saida.Saida)
	return r, nil
}

// arquivoResultado fica dentro do worktree (a sandbox das CLIs só deixa escrever ali), em pasta ignorada pelo Git.
func arquivoResultado(ctx context.Context, in domain.EntradaSkill) string {
	chave := in.Skill + "\n" + in.Prompt
	if activity.IsActivity(ctx) {
		info := activity.GetInfo(ctx)
		chave = info.WorkflowExecution.ID + "/" + info.WorkflowExecution.RunID + "/" + info.ActivityID
	}
	soma := sha256.Sum256([]byte(chave))
	return filepath.Join(in.Worktree, ".chronos", "tmp", "resultado-"+hex.EncodeToString(soma[:8])+".json")
}

// lerArquivoResultado consome o arquivo de resultado, se existir.
func (a *Atividades) lerArquivoResultado(in domain.EntradaSkill, arquivo string) (domain.ResultadoSkill, bool) {
	b, err := os.ReadFile(arquivo)
	if err != nil {
		return domain.ResultadoSkill{}, false
	}
	defer os.Remove(arquivo)
	r, err := domain.LerResultado(b)
	if err != nil {
		return domain.ResultadoSkill{Status: domain.StatusBloqueado, Origem: "arquivo-resultado", CLI: a.CLI,
			Motivo: "arquivo de resultado inválido: " + err.Error()}, true
	}
	r.CLI = a.CLI
	// O spec da story traz os itens adiados, que o arquivo de resultado não repete.
	if s, ok := lerSpecEsperado(in); ok {
		r.Adiados = s.Adiados
		if r.ArquivoSpec == "" {
			r.ArquivoSpec = s.ArquivoSpec
		}
	}
	return r, true
}

// lerSpecEsperado procura o spec da story e lê o status final dele.
func lerSpecEsperado(in domain.EntradaSkill) (domain.ResultadoSkill, bool) {
	if in.SpecEsperado == "" {
		return domain.ResultadoSkill{}, false
	}
	padrao, err := dentro(in.Worktree, in.SpecEsperado)
	if err != nil {
		return domain.ResultadoSkill{}, false
	}
	achados, _ := filepath.Glob(padrao)
	if len(achados) == 0 {
		return domain.ResultadoSkill{}, false
	}
	// Com mais de um candidato, vale o alterado por último.
	sort.Slice(achados, func(i, j int) bool {
		a, _ := os.Stat(achados[i])
		b, _ := os.Stat(achados[j])
		return a != nil && b != nil && a.ModTime().After(b.ModTime())
	})
	b, err := os.ReadFile(achados[0])
	if err != nil {
		return domain.ResultadoSkill{}, false
	}
	r, err := domain.LerSpec("", b)
	if err != nil {
		return domain.ResultadoSkill{}, false
	}
	if rel, err := filepath.Rel(in.Worktree, achados[0]); err == nil {
		r.ArquivoSpec = filepath.ToSlash(rel)
	}
	return r, true
}
