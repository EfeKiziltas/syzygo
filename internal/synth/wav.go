package synth

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	MaxWAVBytes = 50 << 20
	maxRate     = 768000
	maxSeconds  = 10
)

var (
	errFormat    = errors.New("expected an uncompressed 8, 16, 24 or 32-bit WAV")
	errEmpty     = errors.New("the sound is empty")
	errTruncated = errors.New("the WAV ends before its declared audio finishes")
)

// DecodeWAV creates one immutable mono recording. All strengths use the
// same samples, with the usual stroke gains applied by the mixer.
func DecodeWAV(b []byte, rate int) (*Sound, error) {
	if len(b) > MaxWAVBytes {
		return nil, errors.New("WAV exceeds 50 MiB")
	}
	if rate < 1 || rate > maxRate {
		return nil, fmt.Errorf("invalid output rate %d Hz", rate)
	}
	w, err := readWAV(b)
	if err != nil {
		return nil, err
	}
	frames := len(w.data) / w.frame
	keep := min(frames, maxSeconds*w.rate)
	n := int(int64(keep) * int64(rate) / int64(w.rate))
	if n == 0 {
		return nil, errEmpty
	}

	// Calculate source positions from integers. Read only the two frames
	// at each output position, even for a very high source rate.
	out := make([]float32, n)
	previous := -2
	var a, beforeNext float32
	for i := range out {
		pos := int64(i) * int64(w.rate)
		index := int(pos / int64(rate))
		if index != previous {
			if index == previous+1 {
				a = beforeNext
			} else {
				a = w.mono(index)
			}
			beforeNext = a
			if index+1 < keep {
				beforeNext = w.mono(index + 1)
			}
			previous = index
		}
		f := float32(pos%int64(rate)) / float32(rate)
		out[i] = .5 * (a + float32((beforeNext-a)*f))
	}
	if keep < frames {
		fade := rate / 20
		for i := range fade {
			out[len(out)-1-i] *= float32(i) / float32(fade)
		}
	}
	h := Hit{Samples: out}
	return &Sound{Ghost: h, Stroke: h, Accent: h}, nil
}

type wave struct {
	data                         []byte
	rate, channels, width, frame int
	floating                     bool
}

func readWAV(b []byte) (wave, error) {
	var w wave
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return w, errors.New("expected a RIFF WAV recording")
	}
	le := binary.LittleEndian
	unfinished := uint64(le.Uint32(b[4:])) < uint64(len(b)-8)
	var format []byte
	for rest := b[12:]; len(rest) >= 8; {
		id := string(rest[:4])
		n := uint64(le.Uint32(rest[4:]))
		rest = rest[8:]
		if id == "data" {
			// A recorder that cannot seek back may leave both lengths
			// at zero, or write a sentinel close to 2 or 4 GiB.
			switch {
			case n == 0 && unfinished || n >= 0x7fff0000:
				w.data = rest
			case n > uint64(len(rest)):
				return w, errTruncated
			default:
				w.data = rest[:n]
			}
			return w.parseFormat(format)
		}
		if n > uint64(len(rest)) {
			return w, errTruncated
		}
		if id == "fmt " {
			format = rest[:n]
		}
		rest = rest[n:]
		if n%2 == 1 && len(rest) > 0 && rest[0] == 0 {
			rest = rest[1:]
		}
	}
	return w, errors.New("missing or incomplete WAV audio chunk")
}

func (w wave) parseFormat(f []byte) (wave, error) {
	if len(f) < 16 {
		return w, errors.New("missing or incomplete WAV format")
	}
	le := binary.LittleEndian
	kind := le.Uint16(f)
	w.channels = int(le.Uint16(f[2:]))
	w.rate = int(le.Uint32(f[4:]))
	w.frame = int(le.Uint16(f[12:]))
	bits := le.Uint16(f[14:])
	if w.channels == 0 {
		return w, errors.New("the WAV has no channels")
	}
	if w.rate < 1 || w.rate > maxRate {
		return w, fmt.Errorf("sample rate %d Hz outside 1–768000 Hz", w.rate)
	}
	if kind == 0xfffe { // WAVE_FORMAT_EXTENSIBLE, PCM or IEEE float subformat
		if len(f) < 40 || le.Uint16(f[16:]) < 22 || !bytes.Equal(f[26:40], []byte{0, 0, 0, 0, 16, 0, 128, 0, 0, 170, 0, 56, 155, 113}) {
			return w, errFormat
		}
		if valid := le.Uint16(f[18:]); valid != 0 && valid != bits && !(valid == 24 && bits == 32) {
			return w, errFormat
		}
		kind = le.Uint16(f[24:])
	}
	w.floating = kind == 3
	if (kind != 1 && !w.floating) || (w.floating && bits != 32) || bits == 0 || bits > 32 || bits%8 != 0 {
		return w, errFormat
	}
	w.width = int(bits / 8)
	if w.frame != w.width*w.channels || uint64(le.Uint32(f[8:])) != uint64(w.rate)*uint64(w.frame) {
		return w, errors.New("inconsistent WAV frame size or byte rate")
	}
	return w, nil
}

func (w wave) mono(i int) float32 {
	le := binary.LittleEndian
	frame := w.data[i*w.frame:][:w.frame]
	var sum float32
	for len(frame) > 0 {
		switch w.width {
		case 1:
			sum += float32(int(frame[0])-128) / 128
		case 2:
			sum += float32(int16(le.Uint16(frame))) / 32768
		case 3:
			x := int32(frame[0])<<8 | int32(frame[1])<<16 | int32(frame[2])<<24
			sum += float32(x) / (1 << 31)
		case 4:
			bits := le.Uint32(frame)
			if !w.floating {
				sum += float32(int32(bits)) / (1 << 31)
			} else if v := math.Float32frombits(bits); v >= -math.MaxFloat32 && v <= math.MaxFloat32 {
				sum += min(1, max(-1, v))
			}
		}
		frame = frame[w.width:]
	}
	return sum / float32(w.channels)
}
