// Package audio handles WAV I/O and playback.
package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
)

// Clip is mono float PCM.
type Clip struct {
	Samples    []float32
	SampleRate int
}

// Duration in milliseconds.
func (c *Clip) DurationMs() int {
	if c == nil || c.SampleRate == 0 {
		return 0
	}
	return len(c.Samples) * 1000 / c.SampleRate
}

// EncodeWAV returns a 16-bit PCM mono WAV file.
func EncodeWAV(c *Clip) []byte {
	var b bytes.Buffer
	dataLen := uint32(len(c.Samples) * 2)
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(36 + dataLen)
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1)) // PCM
	w(uint16(1)) // mono
	w(uint32(c.SampleRate))
	w(uint32(c.SampleRate * 2))
	w(uint16(2))
	w(uint16(16))
	b.WriteString("data")
	w(dataLen)
	for _, s := range c.Samples {
		w(floatToPCM16(s))
	}
	return b.Bytes()
}

func floatToPCM16(s float32) int16 {
	v := math.Max(-1, math.Min(1, float64(s)))
	return int16(math.Round(v * 32767))
}

// WriteWAV saves a clip to disk.
func WriteWAV(path string, c *Clip) error { return os.WriteFile(path, EncodeWAV(c), 0o644) }

// ReadWAV reads PCM16/PCM24/PCM32/float32 WAV and downmixes to mono.
func ReadWAV(path string) (*Clip, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := bytes.NewReader(data)
	var hdr [12]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return nil, errors.New("not a RIFF/WAVE file")
	}
	var format, channels, bits uint16
	var rate uint32
	for {
		var id [4]byte
		var size uint32
		if _, err := io.ReadFull(r, id[:]); err != nil {
			return nil, errors.New("no data chunk")
		}
		_ = binary.Read(r, binary.LittleEndian, &size)
		switch string(id[:]) {
		case "fmt ":
			chunk := make([]byte, size)
			_, _ = io.ReadFull(r, chunk)
			format = binary.LittleEndian.Uint16(chunk[0:])
			channels = binary.LittleEndian.Uint16(chunk[2:])
			rate = binary.LittleEndian.Uint32(chunk[4:])
			bits = binary.LittleEndian.Uint16(chunk[14:])
			if format == 0xFFFE && size >= 26 { // WAVE_FORMAT_EXTENSIBLE
				format = binary.LittleEndian.Uint16(chunk[24:])
			}
		case "data":
			if channels == 0 {
				return nil, errors.New("data before fmt chunk")
			}
			raw := make([]byte, size)
			n, _ := io.ReadFull(r, raw)
			return decode(raw[:n], format, int(channels), int(bits), int(rate))
		default:
			_, _ = r.Seek(int64(size+size%2), io.SeekCurrent)
		}
	}
}

func decode(raw []byte, format uint16, ch, bits, rate int) (*Clip, error) {
	bps := bits / 8
	frames := len(raw) / (bps * ch)
	out := make([]float32, frames)
	for i := 0; i < frames; i++ {
		var sum float32
		for c := 0; c < ch; c++ {
			p := raw[(i*ch+c)*bps:]
			var v float32
			switch {
			case format == 1 && bits == 16:
				v = float32(int16(binary.LittleEndian.Uint16(p))) / 32768
			case format == 1 && bits == 24:
				x := int32(p[0]) | int32(p[1])<<8 | int32(int8(p[2]))<<16
				v = float32(x) / 8388608
			case format == 1 && bits == 32:
				v = float32(int32(binary.LittleEndian.Uint32(p))) / 2147483648
			case format == 3 && bits == 32:
				v = math.Float32frombits(binary.LittleEndian.Uint32(p))
			default:
				return nil, fmt.Errorf("unsupported WAV format %d/%d-bit", format, bits)
			}
			sum += v
		}
		out[i] = sum / float32(ch)
	}
	return &Clip{Samples: out, SampleRate: rate}, nil
}
