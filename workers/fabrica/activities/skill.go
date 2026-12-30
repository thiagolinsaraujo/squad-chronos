package activities

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	if in.SoLeitura {
		return a.executarSoLeitura(ctx, in)
	}
	if in.Worktree == "" || in.Prompt == "" {
		return domain.ResultadoSkill{}, definitivo(domain.ErroEntradaInvalida, errors.New("worktree e prompt são obrigatórios"))
	}
	if !existe(in.Worktree) {
		return domain.ResultadoSkill{}, definitivo(domain.ErroEntradaInvalida, errors.New("worktree não existe nesta máquina: "+in.Worktree))
	}
	arquivo := arquivoResultado(ctx, in)
	if r, ok := a.lerArquivoResultado(in, arquivo); ok {
		// A tentativa anterior rodou a CLI e caiu antes de devolver: ela nunca chegou ao workflow,
		// então o consumo e a duração dela vêm do arquivo ao lado e contam agora.
		r.Reaproveitado = true
		r.Consumo, r.Turnos, r.DuracaoSegundos = lerConsumoGuardado(arquivo)
		return r, nil
	}
	_ = os.Remove(arquivo + sufixoConsumo) // sobra de uma tentativa que falhou sem resultado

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
	consumo, turnos := adapters.LerConsumo(a.CLI, saida.Saida)
	guardarConsumo(arquivo, consumo, turnos, int(saida.Duracao.Seconds()))
	defer os.Remove(arquivo + sufixoConsumo)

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
	r.Consumo, r.Turnos = consumo, turnos
	return r, nil
}

// limiteSoLeitura guarda a saída inteira da CLI: nela está o resultado, e não em um arquivo.
const limiteSoLeitura = 2 << 20

// executarSoLeitura roda a CLI sem escrita, comandos ou rede, e lê o resultado do texto final dela.
// Repetir é seguro: a execução não altera nada.
func (a *Atividades) executarSoLeitura(ctx context.Context, in domain.EntradaSkill) (domain.ResultadoSkill, error) {
	if in.Prompt == "" {
		return domain.ResultadoSkill{}, definitivo(domain.ErroEntradaInvalida, errors.New("prompt é obrigatório"))
	}
	dir := in.Worktree
	if dir == "" {
		tmp, err := os.MkdirTemp("", "chronos-leitura-")
		if err != nil {
			return domain.ResultadoSkill{}, err
		}
		defer os.RemoveAll(tmp)
		dir = tmp
	} else if !existe(dir) {
		return domain.ResultadoSkill{}, definitivo(domain.ErroEntradaInvalida, errors.New("worktree não existe nesta máquina: "+dir))
	}
	nome, args, stdin, err := adapters.ComandoSoLeitura(a.CLI, in.Prompt)
	if err != nil {
		return domain.ResultadoSkill{}, definitivo(domain.ErroCLIAusente, err)
	}
	if !adapters.Existe(nome) {
		return domain.ResultadoSkill{}, definitivo(domain.ErroCLIAusente, fmt.Errorf("a CLI %s não está instalada neste worker", nome))
	}
	saida, err := adapters.Rodar(ctx, adapters.Execucao{
		Dir: dir, Nome: nome, Args: args, Stdin: stdin, LimiteSaida: limiteSoLeitura,
		Pulso: func(d time.Duration) { pulso(ctx, int(d.Seconds())) },
	})
	if err != nil {
		return domain.ResultadoSkill{}, err
	}
	if saida.Codigo != 0 {
		return domain.ResultadoSkill{}, temporal.NewApplicationError(
			fmt.Sprintf("%s terminou com código %d: %s", nome, saida.Codigo, domain.Cauda(saida.Saida, 1500)), "FalhaDaCLI")
	}
	r, err := domain.LerResultado([]byte(adapters.TextoFinal(a.CLI, saida.Saida)))
	if err != nil {
		r = domain.ResultadoSkill{Status: domain.StatusBloqueado, Motivo: "a resposta da CLI não traz o JSON pedido: " + err.Error()}
	}
	r.Origem, r.CLI = "saida", a.CLI
	r.DuracaoSegundos = int(saida.Duracao.Seconds())
	r.Consumo, r.Turnos = adapters.LerConsumo(a.CLI, saida.Saida)
	return r, nil
}

// sufixoConsumo nomeia o arquivo, ao lado do resultado, com o consumo da execução da CLI.
const sufixoConsumo = ".consumo"

type consumoGuardado struct {
	Consumo         []domain.ConsumoIA `json:"consumo,omitempty"`
	Turnos          int                `json:"turnos,omitempty"`
	DuracaoSegundos int                `json:"duracaoSegundos,omitempty"`
}

// guardarConsumo grava o consumo logo que a CLI termina, para a retentativa que reaproveitar o resultado.
// Falha ao gravar só perde a métrica; não muda o resultado da story.
func guardarConsumo(arquivo string, consumo []domain.ConsumoIA, turnos, duracao int) {
	b, err := json.Marshal(consumoGuardado{Consumo: consumo, Turnos: turnos, DuracaoSegundos: duracao})
	if err == nil {
		_ = os.WriteFile(arquivo+sufixoConsumo, b, 0o644)
	}
}

// lerConsumoGuardado devolve o consumo gravado pela tentativa anterior e apaga o arquivo. Sem arquivo, zeros.
func lerConsumoGuardado(arquivo string) ([]domain.ConsumoIA, int, int) {
	b, err := os.ReadFile(arquivo + sufixoConsumo)
	if err != nil {
		return nil, 0, 0
	}
	defer os.Remove(arquivo + sufixoConsumo)
	var c consumoGuardado
	if json.Unmarshal(b, &c) != nil {
		return nil, 0, 0
	}
	return c.Consumo, c.Turnos, c.DuracaoSegundos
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
