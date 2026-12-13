// Package tts abstracts the speech backend: in-process sherpa-onnx
// (default) or a local HTTP server such as LocalAI (fallback).
package tts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/brutalzinn/goboeing/internal/audio"
)

// Engine synthesises text into a mono clip using the cloned reference voice.
type Engine interface {
	Name() string
	Synthesize(text string, speed float32) (*audio.Clip, error)
	Close()
}

// Config is loaded from config.json next to the models (all paths relative
// to the models directory unless absolute).
type Config struct {
	Backend string `json:"backend"` // "zipvoice" | "pocket" | "localai"

	ReferenceWav  string `json:"reference_wav"`  // boeing_ref.wav (6–10 s)
	ReferenceText string `json:"reference_text"` // exact transcript of the reference (ZipVoice needs it)

	NumThreads int    `json:"num_threads"`
	NumSteps   int    `json:"num_steps"` // flow-matching steps (ZipVoice distill: 4–8)
	Provider   string `json:"provider"`  // cpu | coreml

	Zipvoice struct {
		Dir     string `json:"dir"`
		Encoder string `json:"encoder"`
		Decoder string `json:"decoder"`
		Tokens  string `json:"tokens"`
		Lexicon string `json:"lexicon"`
		DataDir string `json:"data_dir"`
		Vocoder string `json:"vocoder"`
	} `json:"zipvoice"`

	Pocket struct {
		Dir             string `json:"dir"`
		LmFlow          string `json:"lm_flow"`
		LmMain          string `json:"lm_main"`
		Encoder         string `json:"encoder"`
		Decoder         string `json:"decoder"`
		TextConditioner string `json:"text_conditioner"`
		VocabJSON       string `json:"vocab_json"`
		TokenScoresJSON string `json:"token_scores_json"`
	} `json:"pocket"`

	LocalAI struct {
		URL   string `json:"url"`   // e.g. http://127.0.0.1:8080/v1/audio/speech
		Model string `json:"model"` // model name configured in LocalAI
		Voice string `json:"voice"` // voice / reference id configured in LocalAI
	} `json:"localai"`

	baseDir string
}

// LoadConfig reads <modelsDir>/config.json.
func LoadConfig(modelsDir string) (*Config, error) {
	b, err := os.ReadFile(filepath.Join(modelsDir, "config.json"))
	if err != nil {
		return nil, err
	}
	c := &Config{}
	if err := json.Unmarshal(b, c); err != nil {
		return nil, err
	}
	c.baseDir = modelsDir
	if c.NumThreads == 0 {
		c.NumThreads = 4
	}
	if c.NumSteps == 0 {
		c.NumSteps = 6
	}
	if c.Provider == "" {
		c.Provider = "cpu"
	}
	return c, nil
}

// Path resolves p relative to the models dir (and an optional sub dir).
func (c *Config) Path(sub, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.baseDir, sub, p)
}

// Find resolves p like Path, but if that file doesn't exist it falls back to
// the first match of glob in the same directory. This tolerates model
// archives that name files "encoder.int8.onnx" vs "encoder.onnx" etc.
func (c *Config) Find(sub, p, glob string) string {
	full := c.Path(sub, p)
	if _, err := os.Stat(full); err == nil || glob == "" {
		return full
	}
	if m, _ := filepath.Glob(filepath.Join(c.baseDir, sub, glob)); len(m) > 0 {
		return m[0]
	}
	return full
}

// ErrNative is returned when the binary was built without sherpa-onnx.
var ErrNative = errors.New("this build has no native sherpa-onnx engine (built with -tags nosherpa); set backend to \"localai\"")

// New builds the engine selected in the config.
func New(c *Config) (Engine, error) {
	switch c.Backend {
	case "localai":
		return newLocalAI(c)
	case "", "zipvoice", "pocket":
		return newNative(c)
	default:
		return nil, errors.New("unknown backend " + c.Backend)
	}
}
