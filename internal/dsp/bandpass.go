// Package dsp implements the "flight-deck speaker" voice chain in pure Go:
// a 4th-order Butterworth band-pass (300–3400 Hz), mild speaker saturation
// and peak normalisation. No cgo, no external binaries.
package dsp

import "math"

// Biquad is a Direct Form II Transposed second-order IIR section.
type Biquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

// Process filters one sample.
func (f *Biquad) Process(x float64) float64 {
	y := f.b0*x + f.z1
	f.z1 = f.b1*x - f.a1*y + f.z2
	f.z2 = f.b2*x - f.a2*y
	return y
}

// Reset clears filter state.
func (f *Biquad) Reset() { f.z1, f.z2 = 0, 0 }

func normalise(b0, b1, b2, a0, a1, a2 float64) *Biquad {
	return &Biquad{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

// NewHighPass returns an RBJ-cookbook high-pass biquad.
func NewHighPass(sampleRate, cutoff, q float64) *Biquad {
	w0 := 2 * math.Pi * cutoff / sampleRate
	cw, alpha := math.Cos(w0), math.Sin(w0)/(2*q)
	return normalise((1+cw)/2, -(1 + cw), (1+cw)/2, 1+alpha, -2*cw, 1-alpha)
}

// NewLowPass returns an RBJ-cookbook low-pass biquad.
func NewLowPass(sampleRate, cutoff, q float64) *Biquad {
	w0 := 2 * math.Pi * cutoff / sampleRate
	cw, alpha := math.Cos(w0), math.Sin(w0)/(2*q)
	return normalise((1-cw)/2, 1-cw, (1-cw)/2, 1+alpha, -2*cw, 1-alpha)
}

// Q values for a 4th-order Butterworth built from two cascaded biquads.
var butter4Q = [2]float64{0.54119610, 1.30656296}

// BandPass is a 4th-order Butterworth HPF cascaded with a 4th-order
// Butterworth LPF (24 dB/oct skirts on each side).
type BandPass struct{ stages []*Biquad }

// NewBandPass builds the filter. If high >= Nyquist the LPF is skipped.
func NewBandPass(sampleRate, low, high float64) *BandPass {
	bp := &BandPass{}
	for _, q := range butter4Q {
		bp.stages = append(bp.stages, NewHighPass(sampleRate, low, q))
	}
	if high < sampleRate/2*0.98 {
		for _, q := range butter4Q {
			bp.stages = append(bp.stages, NewLowPass(sampleRate, high, q))
		}
	}
	return bp
}

// Process filters one sample through every stage.
func (bp *BandPass) Process(x float64) float64 {
	for _, s := range bp.stages {
		x = s.Process(x)
	}
	return x
}

// Options for the cockpit voice chain.
type Options struct {
	LowHz, HighHz float64 // band edges (default 300 / 3400)
	Drive         float64 // 0 = clean, ~0.3–0.6 = small cone speaker grit
	TargetPeak    float64 // final peak level, 0..1 (default 0.89 ≈ -1 dBFS)
}

// DefaultOptions are tuned for the classic GPWS loudspeaker character.
func DefaultOptions() Options {
	return Options{LowHz: 300, HighHz: 3400, Drive: 0.35, TargetPeak: 0.89}
}

// CockpitSpeaker applies band-pass + soft saturation + normalisation and
// returns a new slice. Input samples are expected in [-1, 1].
func CockpitSpeaker(in []float32, sampleRate int, o Options) []float32 {
	if o.LowHz == 0 {
		o.LowHz = 300
	}
	if o.HighHz == 0 {
		o.HighHz = 3400
	}
	if o.TargetPeak == 0 {
		o.TargetPeak = 0.89
	}
	bp := NewBandPass(float64(sampleRate), o.LowHz, o.HighHz)
	out := make([]float32, len(in))
	peak := 0.0
	for i, s := range in {
		y := bp.Process(float64(s))
		if o.Drive > 0 { // tanh soft clip, gain-compensated
			g := 1 + o.Drive*4
			y = math.Tanh(y*g) / math.Tanh(g)
		}
		if a := math.Abs(y); a > peak {
			peak = a
		}
		out[i] = float32(y)
	}
	if peak > 1e-9 {
		k := float32(o.TargetPeak / peak)
		for i := range out {
			out[i] *= k
		}
	}
	return out
}

// Resample converts mono audio with linear interpolation (good enough for
// speech-band material that has already been low-passed at 3.4 kHz).
func Resample(in []float32, from, to int) []float32 {
	if from == to || len(in) == 0 {
		return in
	}
	n := int(int64(len(in)) * int64(to) / int64(from))
	out := make([]float32, n)
	ratio := float64(from) / float64(to)
	for i := range out {
		pos := float64(i) * ratio
		j := int(pos)
		frac := float32(pos - float64(j))
		if j+1 < len(in) {
			out[i] = in[j]*(1-frac) + in[j+1]*frac
		} else {
			out[i] = in[len(in)-1]
		}
	}
	return out
}
