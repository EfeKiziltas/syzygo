package export

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const maxStrokes = 1_000_000

// MIDI writes a type 1 Standard MIDI File. Each heard row gets a separate
// named track on percussion channel 10, with a common end tick.
func MIDI(w io.Writer, p document.Pattern) error {
	if err := CheckTracks(p); err != nil {
		return err
	}
	if p.BPM < music.MinBPM || p.BPM > music.MaxBPM || len(p.Tracks) > music.MaxTracks {
		return errors.New("invalid MIDI arrangement")
	}
	var heard []document.Track
	var steps []music.Beat
	for i, t := range p.Tracks {
		if !t.Grid.Valid() || len(t.Cell) == 0 || t.Sound == nil || t.OwnBPM != 0 && (t.OwnBPM < music.MinBPM || t.OwnBPM > music.MaxBPM) {
			return errors.New("invalid sound or timing in MIDI arrangement")
		}
		if !p.Audible(i) {
			continue
		}
		heard = append(heard, t)
		steps = append(steps, t.Grid.Time(1, p.BPM, t.OwnBPM))
	}
	span := p.ExportSpan()
	ticks := resolution(steps)
	end := tickAt(span, 1, ticks)
	if end == 0 || end > 0x0fffffff {
		return errors.New("MIDI duration is out of range")
	}

	// Reject excessive inputs before touching the destination.
	count := 0
	for i, t := range heard {
		step := steps[i]
		n := span.StepsBefore(step)
		for j := range n {
			if t.Cell.At(int(j)) != music.Rest {
				count++
			}
			if count > maxStrokes {
				return errors.New("MIDI export exceeds one million strokes")
			}
		}
	}

	head := []byte("MThd\x00\x00\x00\x06\x00\x01")
	head = binary.BigEndian.AppendUint16(head, uint16(1+len(heard)))
	head = binary.BigEndian.AppendUint16(head, uint16(ticks))
	if err := writeAll(w, head); err != nil {
		return err
	}

	micros := (60_000_000 + p.BPM/2) / p.BPM
	conductor := []byte{0, 0xff, 0x51, 3, byte(micros >> 16), byte(micros >> 8), byte(micros), 0, 0xff, 0x58, 4, 4, 2, 24, 8}
	if err := writeTrack(w, conductor, end); err != nil {
		return err
	}
	for i, t := range heard {
		if err := writeNotes(w, t, steps[i], span, ticks, end); err != nil {
			return err
		}
	}
	return nil
}

func tickAt(step music.Beat, index, ticks uint64) uint64 {
	return (index*step.Num*ticks + step.Den/2) / step.Den
}

func writeNotes(w io.Writer, t document.Track, step, span music.Beat, ticks, end uint64) error {
	name := t.Part()
	data := append(vlq([]byte{0, 0xff, 3}, uint64(len(name))), name...)
	length := max(1, min(tickAt(step, 1, ticks), tickAt(music.Beats(1, 8), 1, ticks)))
	// Defer each note-off until the next attack is known. This keeps
	// note-offs ahead of simultaneous note-ons with no event sort.
	var last uint64
	pending := false
	off := func(until uint64) {
		if !pending {
			return
		}
		delta := min(length, until-last)
		data = append(vlq(data, delta), 0x89, t.Sound.Note, 0)
		last += delta
	}
	for j := range span.StepsBefore(step) {
		s := t.Cell.At(int(j))
		if s == music.Rest {
			continue
		}
		when := min(tickAt(step, j, ticks), end-1)
		if pending && when == last {
			continue
		}
		off(when)
		data = append(vlq(data, when-last), 0x99, t.Sound.Note, s.Velocity())
		pending = true
		last = when
	}
	off(end)
	return writeTrack(w, data, end-last)
}

// MIDI delta times use seven bits per byte, most significant group first.
func vlq(dst []byte, n uint64) []byte {
	var buf [4]byte
	i := len(buf) - 1
	buf[i] = byte(n & 127)
	for n >>= 7; n > 0; n >>= 7 {
		i--
		buf[i] = byte(n&127) | 128
	}
	return append(dst, buf[i:]...)
}

func writeTrack(w io.Writer, data []byte, delta uint64) error {
	if delta > 0x0fffffff {
		return errors.New("MIDI delta time is out of range")
	}
	data = append(vlq(data, delta), 0xff, 0x2f, 0)
	head := binary.BigEndian.AppendUint32([]byte("MTrk"), uint32(len(data)))
	if err := writeAll(w, head); err != nil {
		return err
	}
	return writeAll(w, data)
}

func resolution(steps []music.Beat) uint64 {
	lengths := make([]music.Beat, len(steps))
	for i, b := range steps {
		lengths[i] = music.Beats(b.Den, 1)
	}
	base, ok := music.CommonCycle(lengths)
	if !ok || base.Num > 32767 {
		return 30240
	}
	return ((96 + base.Num - 1) / base.Num) * base.Num
}
