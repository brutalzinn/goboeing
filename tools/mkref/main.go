package main

import (
	"encoding/binary"
	"fmt"
	"github.com/hajimehoshi/go-mp3"
	"io"
	"math"
	"os"
	"path/filepath"
)

// usage: mp3tool info <files...> | mp3tool build out.wav gapMs <files...>
func load(p string) ([]float32, int) {
	f, _ := os.Open(p)
	defer f.Close()
	d, err := mp3.NewDecoder(f)
	if err != nil {
		panic(err)
	}
	b, _ := io.ReadAll(d)
	n := len(b) / 4
	o := make([]float32, n)
	for i := 0; i < n; i++ {
		l := int16(binary.LittleEndian.Uint16(b[i*4:]))
		r := int16(binary.LittleEndian.Uint16(b[i*4+2:]))
		o[i] = (float32(l) + float32(r)) / 65536
	}
	return o, d.SampleRate()
}
func trim(s []float32, sr int) []float32 {
	th := float32(0.02)
	a, b := 0, len(s)
	for a < b && abs(s[a]) < th {
		a++
	}
	for b > a && abs(s[b-1]) < th {
		b--
	}
	pad := sr / 50
	a = max(0, a-pad)
	b = min(len(s), b+pad)
	return s[a:b]
}
func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}
func main() {
	if os.Args[1] == "info" {
		for _, p := range os.Args[2:] {
			s, sr := load(p)
			t := trim(s, sr)
			pk := 0.0
			for _, v := range t {
				pk = math.Max(pk, float64(abs(v)))
			}
			fmt.Printf("%-40s sr=%d raw=%.2fs voiced=%.2fs peak=%.2f\n", filepath.Base(p), sr, float64(len(s))/float64(sr), float64(len(t))/float64(sr), pk)
		}
		return
	}
	out := os.Args[2]
	var gap int
	fmt.Sscan(os.Args[3], &gap)
	var all []float32
	sr0 := 0
	for i, p := range os.Args[4:] {
		s, sr := load(p)
		sr0 = sr
		if i > 0 {
			all = append(all, make([]float32, sr*gap/1000)...)
		}
		all = append(all, trim(s, sr)...)
	}
	all = append(make([]float32, sr0/10), append(all, make([]float32, sr0/10)...)...)
	var w []byte
	le := binary.LittleEndian
	put := func(v any) { w, _ = binary.Append(w, le, v) }
	w = append(w, "RIFF"...)
	put(uint32(36 + len(all)*2))
	w = append(w, "WAVEfmt "...)
	put(uint32(16))
	put(uint16(1))
	put(uint16(1))
	put(uint32(sr0))
	put(uint32(sr0 * 2))
	put(uint16(2))
	put(uint16(16))
	w = append(w, "data"...)
	put(uint32(len(all) * 2))
	for _, v := range all {
		put(int16(math.Max(-1, math.Min(1, float64(v))) * 32767))
	}
	os.WriteFile(out, w, 0644)
	fmt.Printf("wrote %s %.2fs @%d\n", out, float64(len(all))/float64(sr0), sr0)
}
