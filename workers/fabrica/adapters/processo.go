// Package adapters reúne o acesso a processos externos: Git, CLIs de IA e comandos de gate.
package adapters

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Execucao descreve um processo externo.
type Execucao struct {
	Dir   string
	Nome  string
	Args  []string
	Env   []string // acrescentadas ao ambiente do worker
	Stdin string
	// Pulso é chamado periodicamente enquanto o processo roda (heartbeat da activity).
	Pulso     func(decorrido time.Duration)
	Intervalo time.Duration
	// LimiteSaida é quantos bytes do fim da saída são guardados (padrão: 16 KiB).
	LimiteSaida int
	// Stdout recebe a saída padrão inteira, quando informado; SaidaProcesso.Saida fica só com o stderr.
	Stdout io.Writer
}

// SaidaProcesso é o resultado de um processo que chegou a rodar.
type SaidaProcesso struct {
	Codigo  int
	Saida   string // fim da saída combinada (stdout + stderr)
	Duracao time.Duration
}

// Rodar executa o processo até terminar ou o contexto ser cancelado.
// Código de saída diferente de zero não é erro: vem em SaidaProcesso.Codigo.
// O cancelamento encerra o grupo de processos inteiro, para não deixar filhos órfãos.
func Rodar(ctx context.Context, e Execucao) (SaidaProcesso, error) {
	limite := e.LimiteSaida
	if limite <= 0 {
		limite = 16 << 10
	}
	cauda := &bufferCauda{limite: limite}
	cmd := exec.CommandContext(ctx, e.Nome, e.Args...)
	cmd.Dir = e.Dir
	cmd.Env = append(os.Environ(), e.Env...)
	cmd.Stdout, cmd.Stderr = cauda, cauda
	if e.Stdout != nil {
		cmd.Stdout = e.Stdout
	}
	if e.Stdin != "" {
		cmd.Stdin = strings.NewReader(e.Stdin)
	}
	isolarGrupo(cmd)
	cmd.WaitDelay = 15 * time.Second

	inicio := time.Now()
	if err := cmd.Start(); err != nil {
		return SaidaProcesso{}, err
	}
	fim := make(chan struct{})
	if e.Pulso != nil {
		intervalo := e.Intervalo
		if intervalo <= 0 {
			intervalo = 20 * time.Second
		}
		go func() {
			t := time.NewTicker(intervalo)
			defer t.Stop()
			for {
				select {
				case <-fim:
					return
				case <-t.C:
					e.Pulso(time.Since(inicio))
				}
			}
		}()
	}
	err := cmd.Wait()
	close(fim)
	out := SaidaProcesso{Saida: cauda.String(), Duracao: time.Since(inicio)}
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	var sair *exec.ExitError
	if errors.As(err, &sair) {
		out.Codigo = sair.ExitCode()
		return out, nil
	}
	return out, err
}

// bufferCauda guarda só os últimos `limite` bytes escritos.
type bufferCauda struct {
	mu     sync.Mutex
	limite int
	buf    []byte
	cortou bool
}

func (b *bufferCauda) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > 2*b.limite {
		b.buf = append(b.buf[:0], b.buf[len(b.buf)-b.limite:]...)
		b.cortou = true
	}
	return len(p), nil
}

func (b *bufferCauda) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := b.buf
	cortou := b.cortou
	if len(s) > b.limite {
		s, cortou = s[len(s)-b.limite:], true
	}
	// Não começa no meio de um caractere UTF-8.
	for len(s) > 0 && s[0]&0xC0 == 0x80 {
		s = s[1:]
	}
	s = bytes.ToValidUTF8(s, []byte("?"))
	if cortou {
		return "…" + string(s)
	}
	return string(s)
}
