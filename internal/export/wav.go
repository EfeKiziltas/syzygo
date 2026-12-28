// Package export writes independent snapshots. File replacement belongs to
// storage, allowing the same encoders to write files or in-memory fixtures.
package export

import (
	"encoding/binary"
	"errors"
	"io"
	"math"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

var (
	ErrEmpty  = errors.New("add a track before exporting MIDI or WAV")
	ErrSilent = errors.New("no audible tracks to export. Check mute and solo")
)

// CheckTracks checks the written mix before asking about a replacement or
// reading any samples. A zero fader still leaves the track in the mix.
func CheckTracks(p document.Pattern) error {
	if len(p.Tracks) == 0 {
		return ErrEmpty
	}
	for i := range p.Tracks {
		if p.Audible(i) {
			return nil
		}
	}
	return ErrSilent
}

// WAV writes mono 16-bit PCM, including a bounded decay tail. It returns
// the number of frames in that tail for the completion notice.
func WAV(w io.Writer, live *audio.Plan, span music.Beat) (int, error) {
	return WAVWithProgress(w, live, span, nil)
}

// WAVWithProgress reports the percentage encoded on the file worker, at
// most once per percentage point. Final replacement can still fail.
func WAVWithProgress(w io.Writer, live *audio.Plan, span music.Beat, progress func(int)) (int, error) {
	if live == nil || len(live.Parts) == 0 {
		return 0, ErrEmpty
	}
	if !audio.ValidRate(live.Rate) {
		return 0, errors.New("invalid WAV sample rate")
	}
	rate := uint64(live.Rate)
	if span.Den == 0 || span.Num == 0 || live.BPM < music.MinBPM || live.BPM > music.MaxBPM || music.Beats(1800*uint64(live.BPM)/60, 1).Less(span) {
		return 0, errors.New("invalid or excessive WAV duration")
	}
	if len(live.Parts) > music.MaxTracks || span.Den > math.MaxUint64/uint64(live.BPM) || span.Num > (math.MaxUint64-span.Den*uint64(live.BPM)/2)/(60*rate) {
		return 0, errors.New("WAV arrangement too large")
	}
	for _, part := range live.Parts {
		if !part.Audible {
			continue
		}
		cell, err := music.ParseCell(string(part.Cell))
		if part.Sound == nil || err != nil || cell != part.Cell || !part.Grid.Valid() || part.OwnBPM != 0 && (part.OwnBPM < music.MinBPM || part.OwnBPM > music.MaxBPM) {
			return 0, errors.New("invalid sound or timing in WAV arrangement")
		}
		step := part.Grid.Time(1, live.BPM, part.OwnBPM)
		if span.Den > math.MaxUint64/step.Num || span.Num > math.MaxUint64/step.Den {
			return 0, errors.New("WAV timing is out of range")
		}
	}
	p, tail := live.ForExport(span)
	if len(p.Parts) == 0 {
		return 0, ErrSilent
	}
	frames := span.Frames(p.BPM, p.Rate) + uint64(tail)
	head := make([]byte, 44)
	copy(head, "RIFF")
	copy(head[8:], "WAVEfmt ")
	copy(head[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(head[4:], 36+uint32(frames)*2)
	le.PutUint32(head[16:], 16)
	le.PutUint16(head[20:], 1)
	le.PutUint16(head[22:], 1)
	le.PutUint32(head[24:], uint32(rate))
	le.PutUint32(head[28:], uint32(rate)*2)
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
	total, last := frames, 0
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
		if progress != nil {
			if percent := int(100 * (total - frames) / total); percent > last {
				progress(percent)
				last = percent
			}
		}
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
