//go:build !nosherpa

package tts

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/sherpa_onnx"

	"github.com/brutalzinn/goboeing/internal/audio"
)

// sherpaEngine keeps the ONNX graphs resident for the app's lifetime so
// every alert after the first only pays inference cost.
type sherpaEngine struct {
	mu   sync.Mutex // OfflineTts is not safe for concurrent Generate calls
	tts  *sherpa.OfflineTts
	kind string
	ref  *audio.Clip
	cfg  *Config
}

func newNative(c *Config) (Engine, error) {
	ref, err := audio.ReadWAV(c.Path("", c.ReferenceWav))
	if err != nil {
		return nil, fmt.Errorf("reference audio: %w", err)
	}
	if d := ref.DurationMs(); d < 3000 || d > 15000 {
		return nil, fmt.Errorf("reference audio is %d ms; use a clean 6–10 s clip", d)
	}

	mc := sherpa.OfflineTtsModelConfig{NumThreads: c.NumThreads, Provider: c.Provider}
	kind := c.Backend
	if kind == "" {
		kind = "zipvoice"
	}
	switch kind {
	case "zipvoice":
		if strings.TrimSpace(c.ReferenceText) == "" {
			return nil, errors.New("zipvoice needs reference_text = transcript of the reference wav")
		}
		z, d := c.Zipvoice, c.Zipvoice.Dir
		mc.Zipvoice = sherpa.OfflineTtsZipvoiceModelConfig{
			Encoder: c.Find(d, z.Encoder, "*encoder*.onnx"), Decoder: c.Find(d, z.Decoder, "*decoder*.onnx"),
			Tokens: c.Path(d, z.Tokens), Lexicon: c.Path(d, z.Lexicon),
			DataDir: c.Path(d, z.DataDir), Vocoder: c.Find("", z.Vocoder, "vocos*.onnx"),
			FeatScale: 0.1, TShift: 0.5, TargetRms: 0.1, GuidanceScale: 1.0,
		}
	case "pocket":
		p, d := c.Pocket, c.Pocket.Dir
		mc.Pocket = sherpa.OfflineTtsPocketModelConfig{
			LmFlow: c.Path(d, p.LmFlow), LmMain: c.Path(d, p.LmMain),
			Encoder: c.Path(d, p.Encoder), Decoder: c.Path(d, p.Decoder),
			TextConditioner: c.Path(d, p.TextConditioner),
			VocabJson:       c.Path(d, p.VocabJSON), TokenScoresJson: c.Path(d, p.TokenScoresJSON),
			VoiceEmbeddingCacheCapacity: 4, // reference embedding computed once, then cached
		}
	}

	t := sherpa.NewOfflineTts(&sherpa.OfflineTtsConfig{Model: mc, MaxNumSentences: 1})
	if t == nil {
		return nil, fmt.Errorf("sherpa-onnx failed to load the %s model (check paths in config.json)", kind)
	}
	e := &sherpaEngine{tts: t, kind: kind, ref: ref, cfg: c}
	// Warm-up: first ONNX run allocates arenas / JITs kernels.
	_, _ = e.Synthesize("Check.", 1.0)
	return e, nil
}

func (e *sherpaEngine) Name() string { return "sherpa-onnx/" + e.kind }

func (e *sherpaEngine) Synthesize(text string, speed float32) (*audio.Clip, error) {
	if speed <= 0 {
		speed = 1
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.tts == nil {
		return nil, errors.New("engine closed")
	}
	out := e.tts.GenerateWithConfig(text, &sherpa.GenerationConfig{
		Speed:               speed,
		NumSteps:            e.cfg.NumSteps,
		ReferenceAudio:      e.ref.Samples,
		ReferenceSampleRate: e.ref.SampleRate,
		ReferenceText:       e.cfg.ReferenceText,
	}, nil)
	if out == nil || len(out.Samples) == 0 {
		return nil, errors.New("synthesis returned no audio")
	}
	return &audio.Clip{Samples: out.Samples, SampleRate: out.SampleRate}, nil
}

func (e *sherpaEngine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.tts != nil {
		sherpa.DeleteOfflineTts(e.tts)
		e.tts = nil
	}
}
