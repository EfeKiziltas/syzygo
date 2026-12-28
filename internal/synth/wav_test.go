package synth

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"
)

func recording(kind, bits, channels, rate int, extras, data []byte) []byte {
	le := binary.LittleEndian
	align := bits / 8 * channels
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	b = le.AppendUint32(b, uint32(16+len(extras)))
	b = le.AppendUint16(b, uint16(kind))
	b = le.AppendUint16(b, uint16(channels))
	b = le.AppendUint32(b, uint32(rate))
	b = le.AppendUint32(b, uint32(rate*align))
	b = le.AppendUint16(b, uint16(align))
	b = le.AppendUint16(b, uint16(bits))
	b = append(b, extras...)
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(len(data)))
	b = append(b, data...)
	le.PutUint32(b[4:], uint32(len(b)-8))
	return b
}

func checkAudio(t *testing.T, b []byte, rate int, expected []float32) {
	t.Helper()
	s, err := DecodeWAV(b, rate)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Accent.Samples, expected) || &s.Accent.Samples[0] != &s.Stroke.Samples[0] || &s.Ghost.Samples[0] != &s.Accent.Samples[0] || s.Ghost.Attacks[0] != nil {
		t.Fatalf("got %v, want %v", s.Accent.Samples, expected)
	}
}

func TestWAVWidths(t *testing.T) {
	for n, raw := range map[int][]byte{
		8:  {0, 128, 192},
		16: {0, 128, 0, 0, 0, 64},
		24: {0, 0, 128, 0, 0, 0, 0, 0, 64},
		32: {0, 0, 0, 128, 0, 0, 0, 0, 0, 0, 0, 64},
	} {
		checkAudio(t, recording(1, n, 1, 8000, nil, raw), 8000, []float32{-.5, 0, .25})
	}
	var raw []byte
	for _, v := range []float32{.5, -.25, float32(math.NaN()), float32(math.Inf(1)), 4, -3} {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
	}
	for _, n := range []int{0, 2, 24} {
		checkAudio(t, recording(3, 32, 1, 8000, make([]byte, n), raw), 8000, []float32{.25, -.125, 0, 0, .5, -.5})
	}
	extra := []byte{22, 0, 16, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113}
	checkAudio(t, recording(0xfffe, 16, 1, 768000, extra, []byte{0, 128}), 768000, []float32{-.5})
	stereo := recording(1, 8, 2, 8000, nil, []byte{0, 128, 224, 160, 1})
	checkAudio(t, stereo, 16000, []float32{-.25, 0, .25, .25})
	checkAudio(t, stereo, 4000, []float32{-.25})
}

func TestWAVChunks(t *testing.T) {
	w := recording(1, 16, 1, 8000, nil, []byte{0, 64, 7})
	for _, padding := range []string{"", "\x00"} {
		b := slices.Concat(w[:12], []byte("LIST\x03\x00\x00\x00odd"+padding), w[12:36], []byte("note\x01\x00\x00\x00x"+padding), w[36:])
		checkAudio(t, b, 8000, []float32{.25})
	}
	le := binary.LittleEndian
	for _, size := range []uint32{0x7fff0000, 0xffffffff, 0} {
		le.PutUint32(w[4:], 0)
		le.PutUint32(w[40:], size)
		checkAudio(t, w, 8000, []float32{.25})
	}
	le.PutUint32(w[4:], uint32(len(w)-8))
	if _, err := DecodeWAV(w, 8000); !errors.Is(err, errEmpty) {
		t.Fatal("finished empty recording", err)
	}
	le.PutUint32(w[40:], 42)
	if _, err := DecodeWAV(w, 8000); !errors.Is(err, errTruncated) {
		t.Fatal("expected truncated", err)
	}
}

func TestWAVLimits(t *testing.T) {
	for _, n := range []int{10000, 10001} {
		s, err := DecodeWAV(recording(1, 8, 1, 1000, nil, make([]byte, n)), 2000)
		if err != nil {
			t.Fatal(err)
		}
		out := s.Accent.Samples
		if len(out) != 20000 || out[19899] != -.5 {
			t.Fatal("incorrect cut", len(out))
		}
		if n == 10001 && (out[19949] != -.25 || out[19999] != 0) || n == 10000 && out[19999] != -.5 {
			t.Fatal("fade", n)
		}
	}
	bad := [][]byte{nil, {}, []byte("WAVE"), recording(1, 8, 0, 8000, nil, []byte{1}),
		recording(1, 8, 1, 0, nil, []byte{1}), recording(1, 8, 1, 768001, nil, []byte{1}),
		recording(2, 8, 1, 8000, nil, []byte{1}), recording(3, 16, 1, 8000, nil, []byte{1, 1}),
		recording(1, 64, 1, 8000, nil, make([]byte, 8)), recording(1, 16, 1, 8000, nil, nil),
		recording(0xfffe, 16, 1, 8000, make([]byte, 24), []byte{1, 2})}
	for i, b := range bad {
		if _, err := DecodeWAV(b, 8000); err == nil {
			t.Fatal(i)
		}
	}
	b := recording(1, 8, 1, 8000, nil, bytes.Repeat([]byte{1}, 8))
	for i := range b {
		if _, err := DecodeWAV(b[:i], 8000); err == nil {
			t.Fatal(i)
		}
	}
	for _, rate := range []int{0, -1, 768001} {
		if _, err := DecodeWAV(b, rate); err == nil {
			t.Fatal(rate)
		}
	}
}

func FuzzDecodeWAV(f *testing.F) {
	f.Add(recording(1, 16, 2, 8000, nil, []byte{1, 2, 3, 4}))
	f.Add(recording(3, 32, 1, 48000, nil, []byte{0, 1, 2, 3, 4, 5, 6, 7}))
	f.Add([]byte("RIFF\x00\x00\x00\x00WAVE"))
	f.Fuzz(func(t *testing.T, b []byte) {
		s, err := DecodeWAV(b, 8000)
		if err != nil {
			return
		}
		if n := len(s.Accent.Samples); n == 0 || n > 80000 {
			t.Fatal(n)
		}
		for _, x := range s.Accent.Samples {
			if !(x >= -.5 && x <= .5) {
				t.Fatal("unsafe sample", x)
			}
		}
	})
}
