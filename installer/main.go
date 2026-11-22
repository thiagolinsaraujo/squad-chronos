// Comando chronos: instala e opera o ambiente local da fábrica squad-chronos (ADR 0005).
package main

import (
	"os"

	"squad-chronos/installer/internal/cli"
)

func main() {
	os.Exit(cli.Executar(os.Args[1:]))
}
