//go:build !windows

package adapters

import (
	"os/exec"
	"syscall"
)

// isolarGrupo põe o processo em um grupo próprio e faz o cancelamento atingir o grupo todo.
func isolarGrupo(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	}
}

// Shell devolve o interpretador usado para os comandos de gate.
func Shell(comando string) (string, []string) { return "sh", []string{"-c", comando} }
