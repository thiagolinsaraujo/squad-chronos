//go:build windows

package adapters

import "os/exec"

func isolarGrupo(cmd *exec.Cmd) {}

// Shell devolve o interpretador usado para os comandos de gate.
func Shell(comando string) (string, []string) { return "cmd", []string{"/C", comando} }
