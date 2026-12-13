# goboeing

Voice-synthesizer plugin for [focus-helper](https://github.com/brutalzinn/focus-helper).
It clones a voice from a short reference clip (default: a GPWS-style cockpit voice)
using sherpa-onnx ZipVoice, fully offline, and serves it over gRPC.

```
focus-helper ──gRPC──▶ goboeing (Synthesizer) ──▶ sherpa-onnx ZipVoice / LocalAI
```

## API

`proto/goboeing/v1/synthesizer.proto`

- `Synthesize(text, speed, effect, drive, repeat, gap_ms)` → mono 16-bit WAV bytes
  - `EFFECT_COCKPIT`: 300–3400 Hz band-pass + soft clip (cockpit speaker)
- `Health()` → `LOADING | READY | ERROR`

Go client: `github.com/brutalzinn/goboeing/client`.

## Run

```bash
make build
./bin/goboeing -addr 127.0.0.1:50051 -models models
./bin/goboeing-say "Pull up. Pull up."     # writes out.wav
./bin/goboeing-say                          # health
```

Flags / env: `-addr` (`GOBOEING_ADDR`), `-models` (`GOBOEING_MODELS`),
`-cache` (`GOBOEING_CACHE`, default user cache dir), `-warm "Pull up.|Terrain."`
(`GOBOEING_WARM`, phrases pre-generated at startup).

Generated clips are cached (memory + disk), keyed by model config, speed and text,
so repeated alerts return in about 1 ms. A fresh synthesis takes about 5–7 s on CPU.

## Models

Put in `models/` (see `models/config.json`):

- ZipVoice: `sherpa-onnx-zipvoice-distill-int8-zh-en-emilia` from the
  [sherpa-onnx tts-models release](https://github.com/k2-fsa/sherpa-onnx/releases/tag/tts-models),
  extracted to `models/zipvoice/`
- Vocoder: `vocos_24khz.onnx` in `models/`
- Reference voice: `models/boeing_ref.wav` (3–15 s) and its transcript in
  `reference_text`. `go run ./tools/mkref build` joins sample clips into one.

Set `"backend": "localai"` to use a LocalAI server instead, or build with
`-tags nosherpa` for a pure-Go binary that only supports LocalAI.

## Develop

`make proto` regenerates `gen/` (needs `buf`, `protoc-gen-go`, `protoc-gen-go-grpc`).
