package ambiente

import "testing"

func TestParsePSAceitaOsDoisFormatos(t *testing.T) {
	linhas := `{"Service":"temporal","State":"running","ExitCode":0,"Health":"healthy"}
{"Service":"temporal-setup","State":"exited","ExitCode":0,"Health":""}
`
	lista := `[{"Service":"temporal","State":"running","ExitCode":0},{"Service":"temporal-setup","State":"exited","ExitCode":0}]`
	for _, entrada := range []string{linhas, lista} {
		ss, err := ParsePS([]byte(entrada))
		if err != nil || len(ss) != 2 || ss[1].Service != "temporal-setup" {
			t.Errorf("ParsePS(%q) = %+v, %v", entrada, ss, err)
		}
	}
	if ss, err := ParsePS([]byte("  \n")); err != nil || ss != nil {
		t.Errorf("saída vazia: %+v, %v", ss, err)
	}
}

func TestAvaliarEstado(t *testing.T) {
	pronto := []Servico{
		{Service: "temporal", State: "running"},
		{Service: "temporal-setup", State: "exited", ExitCode: 0},
		{Service: "temporal-ui", State: "running"},
	}
	if e := AvaliarEstado(pronto); !e.Pronto || e.ServicosAtivos != 2 {
		t.Errorf("deveria estar pronto: %+v", e)
	}
	falhou := []Servico{{Service: "temporal", State: "running"}, {Service: "temporal-setup", State: "exited", ExitCode: 1}}
	if e := AvaliarEstado(falhou); e.Pronto || !e.SetupFalhou {
		t.Errorf("deveria indicar falha no setup: %+v", e)
	}
	if e := AvaliarEstado(nil); e.Pronto || e.TemporalNoAr {
		t.Errorf("sem serviços não está pronto: %+v", e)
	}
}
