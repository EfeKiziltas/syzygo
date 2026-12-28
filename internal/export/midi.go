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
	span := p.ExportSpan()
	var heard []document.Track
	var steps []music.Beat
	for i, t := range p.Tracks {
		if !p.Audible(i) {
			continue
		}
		heard = append(heard, t)
		steps = append(steps, t.Grid.Time(1, p.BPM, t.OwnBPM))
	}
	if len(heard) == 0 {
		return ErrSilent
	}
	ticks := resolution(steps)
	tick := func(b music.Beat) uint64 { return (b.Num*ticks + b.Den/2) / b.Den }
	end := tick(span)
	if end == 0 || end > 0x0fffffff {
		return errors.New("MIDI duration is out of range")
	}

	// Reject excessive inputs before touching the destination.
	count := 0
	for i, t := range heard {
		step := steps[i]
		n := (span.Num*step.Den-1)/(span.Den*step.Num) + 1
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
		name := t.Sound.Part()
		data := append(vlq([]byte{0, 0xff, 3}, uint64(len(name))), name...)
		step := steps[i]
		length := max(1, min(tick(step), tick(music.Beats(1, 8))))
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
		for j := 0; ; j++ {
			at := t.Grid.Time(j, p.BPM, t.OwnBPM)
			if !at.Less(span) {
				break
			}
			s := t.Cell.At(j)
			if s == music.Rest {
				continue
			}
			when := min(tick(at), end-1)
			if pending && when == last {
				continue
			}
			off(when)
			data = append(vlq(data, when-last), 0x99, t.Sound.Note, s.Velocity())
			pending = true
			last = when
		}
		off(end)
		if err := writeTrack(w, data, end-last); err != nil {
			return err
		}
	}
	return nil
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
