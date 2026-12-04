package painel

import (
	"encoding/base64"
	"testing"
)

func TestDecodificarConsulta(t *testing.T) {
	type estado struct {
		Etapa string `json:"etapa"`
	}
	dado := base64.StdEncoding.EncodeToString([]byte(`{"etapa":"revisao"}`))
	casos := map[string]string{
		"payload explícito": `{"queryResult":{"payloads":[{"metadata":{"encoding":"anNvbi9wbGFpbg=="},"data":"` + dado + `"}]}}`,
		"forma abreviada":   `{"queryResult":[{"etapa":"revisao"}]}`,
	}
	for nome, corpo := range casos {
		var e estado
		if err := DecodificarConsulta([]byte(corpo), &e); err != nil || e.Etapa != "revisao" {
			t.Errorf("%s: etapa = %q, err = %v", nome, e.Etapa, err)
		}
	}
	var e estado
	if err := DecodificarConsulta([]byte(`{}`), &e); err == nil {
		t.Error("resposta sem resultado deveria dar erro")
	}
}

func TestPayloadsUsaJSONPlain(t *testing.T) {
	p, err := payloads(map[string]string{"acao": "aprovar"})
	if err != nil {
		t.Fatal(err)
	}
	item := p["payloads"].([]map[string]any)[0]
	enc, _ := base64.StdEncoding.DecodeString(item["metadata"].(map[string]string)["encoding"])
	dado, _ := base64.StdEncoding.DecodeString(item["data"].(string))
	if string(enc) != "json/plain" || string(dado) != `{"acao":"aprovar"}` {
		t.Errorf("payload = %s / %s", enc, dado)
	}
}
