// Package bmad aplica o idioma da squad no BMAD de um produto, em um bloco gerenciado.
package bmad

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	inicio = "# >>> chronos: idioma (managed by chronos; do not edit inside this block)"
	fim    = "# <<< chronos: idioma"
)

// ErrSemBMAD indica que o repositório não tem o BMAD instalado.
var ErrSemBMAD = errors.New("no _bmad directory")

// ErrCoreExistente indica uma tabela [core] fora do bloco gerenciado, que precisa de ajuste manual.
var ErrCoreExistente = errors.New("[core] table already defined")

var tabelaCore = regexp.MustCompile(`(?m)^\s*\[core\]\s*$`)

// Arquivo devolve o override de equipe do BMAD no repositório.
func Arquivo(repo string) string { return filepath.Join(repo, "_bmad", "custom", "config.toml") }

// Instalado informa se o repositório tem BMAD.
func Instalado(repo string) bool {
	fi, err := os.Stat(filepath.Join(repo, "_bmad"))
	return err == nil && fi.IsDir()
}

// IdiomaAtual devolve o communication_language do bloco gerenciado, ou "".
func IdiomaAtual(repo string) string {
	b, err := os.ReadFile(Arquivo(repo))
	if err != nil {
		return ""
	}
	_, bloco, _ := separar(string(b))
	m := regexp.MustCompile(`communication_language = "([^"]*)"`).FindStringSubmatch(bloco)
	if m == nil {
		return ""
	}
	return m[1]
}

// AplicarIdioma grava (ou substitui) o bloco gerenciado com o idioma de comunicação e de documentos.
func AplicarIdioma(repo, idiomaBMAD string) error {
	if !Instalado(repo) {
		return ErrSemBMAD
	}
	caminho := Arquivo(repo)
	atual, err := os.ReadFile(caminho)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	antes, _, depois := separar(string(atual))
	resto := antes + depois
	if tabelaCore.MatchString(resto) {
		return ErrCoreExistente
	}
	bloco := fmt.Sprintf("%s\n[core]\ncommunication_language = %q\ndocument_output_language = %q\n%s\n", inicio, idiomaBMAD, idiomaBMAD, fim)
	novo := strings.TrimRight(resto, "\n")
	if novo != "" {
		novo += "\n\n"
	}
	novo += bloco
	if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
		return err
	}
	return os.WriteFile(caminho, []byte(novo), 0o644)
}

// separar divide o conteúdo em antes, bloco gerenciado e depois.
func separar(s string) (antes, bloco, depois string) {
	i := strings.Index(s, inicio)
	if i < 0 {
		return s, "", ""
	}
	j := strings.Index(s[i:], fim)
	if j < 0 {
		return s[:i], s[i:], ""
	}
	j += i + len(fim)
	return s[:i], s[i:j], strings.TrimLeft(s[j:], "\n")
}
