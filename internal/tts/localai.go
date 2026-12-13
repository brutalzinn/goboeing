package tts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/brutalzinn/goboeing/internal/audio"
)

// localAIEngine talks to an OpenAI-compatible /v1/audio/speech endpoint on
// localhost (LocalAI, or any server wrapping a cloning TTS). It's the escape
// hatch when cgo / native-library packaging is not wanted: build with
// `-tags nosherpa` and the binary is pure Go.
type localAIEngine struct {
	cfg    *Config
	client *http.Client
}

func newLocalAI(c *Config) (Engine, error) {
	if c.LocalAI.URL == "" {
		c.LocalAI.URL = "http://127.0.0.1:8080/v1/audio/speech"
	}
	return &localAIEngine{cfg: c, client: &http.Client{Timeout: 60 * time.Second}}, nil
}

func (e *localAIEngine) Name() string { return "localai(" + e.cfg.LocalAI.URL + ")" }

func (e *localAIEngine) Synthesize(text string, speed float32) (*audio.Clip, error) {
	body, _ := json.Marshal(map[string]any{
		"model":           e.cfg.LocalAI.Model,
		"input":           text,
		"voice":           e.cfg.LocalAI.Voice,
		"speed":           speed,
		"response_format": "wav",
	})
	resp, err := e.client.Post(e.cfg.LocalAI.URL, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("localai: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("localai: HTTP %d: %s", resp.StatusCode, truncate(data, 200))
	}
	// Reuse the WAV parser via a temp file (keeps one decoder implementation).
	f, err := os.CreateTemp("", "goboeing-*.wav")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, _ = f.Write(data)
	f.Close()
	return audio.ReadWAV(filepath.Clean(f.Name()))
}

func (e *localAIEngine) Close() {}

func truncate(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return string(b)
}
