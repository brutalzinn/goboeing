package dsp

import (
	"math"
	"testing"
)

func rmsGain(freq float64) float64 {
	const sr = 24000
	bp := NewBandPass(sr, 300, 3400)
	var in, out float64
	for i := 0; i < sr; i++ {
		x := math.Sin(2 * math.Pi * freq * float64(i) / sr)
		y := bp.Process(x)
		if i > sr/4 { // skip transient
			in += x * x
			out += y * y
		}
	}
	return 20 * math.Log10(math.Sqrt(out/in))
}

func TestBandPassResponse(t *testing.T) {
	cases := []struct {
		f        float64
		min, max float64
	}{
		{1000, -1, 0.5},    // passband
		{300, -4, -2},      // -3 dB corner
		{3400, -4, -2},     // -3 dB corner
		{75, -60, -40},     // two octaves below: ~-48 dB
		{10000, -120, -25}, // well above
	}
	for _, c := range cases {
		g := rmsGain(c.f)
		if g < c.min || g > c.max {
			t.Errorf("%v Hz: gain %.1f dB, want [%v, %v]", c.f, g, c.min, c.max)
		}
	}
}

func TestCockpitSpeakerNormalises(t *testing.T) {
	in := make([]float32, 24000)
	for i := range in {
		in[i] = float32(0.1 * math.Sin(2*math.Pi*1000*float64(i)/24000))
	}
	out := CockpitSpeaker(in, 24000, DefaultOptions())
	peak := 0.0
	for _, s := range out {
		peak = math.Max(peak, math.Abs(float64(s)))
	}
	if math.Abs(peak-0.89) > 1e-3 {
		t.Fatalf("peak %.4f, want 0.89", peak)
	}
}
