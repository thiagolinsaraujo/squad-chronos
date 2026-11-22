package tests

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/worker"

	"squad-chronos/workers/fabrica/workflows"
)

// TestReplay reexecuta o código atual dos workflows contra históricos reais, exportados com
// `temporal workflow show --output json` de execuções no ambiente local (docs/temporal/guia-temporal.md, seção 6).
//
// Se este teste falhar depois de uma mudança em workflow, a mudança não é compatível com execuções
// em andamento: proteja-a com workflow.GetVersion e mantenha o histórico antigo aqui. Ao adicionar
// um caminho novo, exporte um histórico que passe por ele e acrescente o arquivo em testdata/.
func TestReplay(t *testing.T) {
	arquivos, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, arquivos, "sem históricos em testdata/")
	for _, arquivo := range arquivos {
		t.Run(filepath.Base(arquivo), func(t *testing.T) {
			replayer := worker.NewWorkflowReplayer()
			workflows.Registrar(replayer)
			require.NoError(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, arquivo))
		})
	}
}
