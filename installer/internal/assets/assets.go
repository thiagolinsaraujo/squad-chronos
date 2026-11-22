// Package assets embute o ambiente Temporal e os pacotes de ecossistema no binário.
// O conteúdo de data/ é copiado do repositório pelo `make chronos` antes do build.
package assets

import (
	"embed"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed all:data
var dados embed.FS

// ErrSemAssets indica um binário compilado sem o passo `make chronos`.
var ErrSemAssets = errors.New("binary built without assets: run `make chronos` from the repository root")

// Disponivel informa se o binário tem os arquivos do ambiente.
func Disponivel() bool {
	_, err := fs.Stat(dados, "data/infra/temporal/docker-compose.yml")
	return err == nil
}

// Extrair grava em home os arquivos embutidos, substituindo as versões anteriores.
func Extrair(home string) error {
	if !Disponivel() {
		return ErrSemAssets
	}
	return fs.WalkDir(dados, "data", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Base(p) == ".gitkeep" {
			return err
		}
		b, err := dados.ReadFile(p)
		if err != nil {
			return err
		}
		destino := filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(p, "data/")))
		if err := os.MkdirAll(filepath.Dir(destino), 0o755); err != nil {
			return err
		}
		modo := os.FileMode(0o644)
		if strings.HasSuffix(p, ".sh") {
			modo = 0o755
		}
		return os.WriteFile(destino, b, modo)
	})
}
