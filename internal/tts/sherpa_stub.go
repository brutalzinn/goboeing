//go:build nosherpa

package tts

// Built with -tags nosherpa: pure-Go binary, no native libs; only the
// LocalAI backend is available.
func newNative(*Config) (Engine, error) { return nil, ErrNative }
