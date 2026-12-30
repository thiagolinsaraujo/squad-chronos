package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Telegram envia mensagens de texto por um bot. As credenciais ficam em CHRONOS_HOME/ops.env, e não no
// ambiente do worker, porque as CLIs de IA herdam o ambiente (falha F6 do ADR 0008).
type Telegram struct {
	Token string
	Chat  string
	// Base troca o endereço da API nos testes.
	Base string
}

// ErroSemTelegram indica que ops.env não existe ou está incompleto.
var ErroSemTelegram = errors.New("sem TELEGRAM_BOT_TOKEN e TELEGRAM_CHAT_ID em ops.env")

// ArquivoOps devolve o caminho do arquivo de credenciais da operação.
func ArquivoOps(home string) string { return filepath.Join(home, "ops.env") }

// LerTelegram lê as credenciais. É chamada a cada envio: trocar o token não exige reiniciar o worker.
func LerTelegram(home string) (Telegram, error) {
	b, err := os.ReadFile(ArquivoOps(home))
	if err != nil && !os.IsNotExist(err) {
		return Telegram{}, err
	}
	var t Telegram
	for _, l := range strings.Split(string(b), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), "=")
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "TELEGRAM_BOT_TOKEN":
			t.Token = v
		case "TELEGRAM_CHAT_ID":
			t.Chat = v
		}
	}
	if t.Token == "" || t.Chat == "" {
		return Telegram{}, ErroSemTelegram
	}
	return t, nil
}

// Enviar manda um texto simples. Nenhum erro devolvido traz a URL, que contém o token.
func (t Telegram) Enviar(ctx context.Context, texto string) error {
	base := t.Base
	if base == "" {
		base = "https://api.telegram.org"
	}
	corpo, err := json.Marshal(map[string]any{"chat_id": t.Chat, "text": texto, "disable_web_page_preview": true})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/bot"+t.Token+"/sendMessage", bytes.NewReader(corpo))
	if err != nil {
		return errors.New("telegram: token com formato inválido")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		var eu *url.Error
		if errors.As(err, &eu) {
			err = eu.Err
		}
		return fmt.Errorf("telegram: %w", err)
	}
	defer resp.Body.Close()
	var r struct {
		OK        bool   `json:"ok"`
		Descricao string `json:"description"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&r)
	if !r.OK {
		return fmt.Errorf("telegram: HTTP %d %s", resp.StatusCode, r.Descricao)
	}
	return nil
}
