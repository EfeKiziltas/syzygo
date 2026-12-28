// Package export writes independent snapshots. File replacement belongs to
// storage, allowing the same encoders to write files or in-memory fixtures.
package export

import (
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

var ErrSilent = errors.New("no audible tracks to export")

// WAV writes mono 16-bit PCM, including a bounded decay tail. It returns
// the number of frames in that tail for the completion notice.
func WAV(w io.Writer, live *audio.Plan, span music.Beat) (int, error) {
	if span.Den == 0 || span.Num == 0 || live.BPM < music.MinBPM || music.Beats(1800*uint64(live.BPM)/60, 1).Less(span) {
		return 0, errors.New("invalid or excessive WAV duration")
	}
	p, tail := live.ForExport(span)
	if len(p.Parts) == 0 {
		return 0, ErrSilent
	}
	frames := span.Frames(p.BPM, audio.Rate) + uint64(tail)
	head := make([]byte, 44)
	copy(head, "RIFF")
	copy(head[8:], "WAVEfmt ")
	copy(head[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(head[4:], 36+uint32(frames)*2)
	le.PutUint32(head[16:], 16)
	le.PutUint16(head[20:], 1)
	le.PutUint16(head[22:], 1)
	le.PutUint32(head[24:], audio.Rate)
	le.PutUint32(head[28:], audio.Rate*2)
	le.PutUint16(head[32:], 2)
	le.PutUint16(head[34:], 16)
	le.PutUint32(head[40:], uint32(frames)*2)
	if err := writeAll(w, head); err != nil {
		return 0, err
	}
	var m audio.Mixer
	m.Start(&p)
	samples := make([]float32, 4096)
	pcm := make([]byte, len(samples)*2)
	for frames > 0 {
		n := int(min(frames, uint64(len(samples))))
		m.Render(samples[:n])
		for i, v := range samples[:n] {
			raw := int16(math.Round(float64(v * 32767)))
			le.PutUint16(pcm[2*i:], uint16(raw))
		}
		if err := writeAll(w, pcm[:2*n]); err != nil {
			return 0, err
		}
		frames -= uint64(n)
	}
	return tail, nil
}

func writeAll(w io.Writer, b []byte) error {
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}
