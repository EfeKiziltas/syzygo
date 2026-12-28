package export

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

type noteEvent struct {
	tick                    int
	command, note, velocity byte
}
type midiPart struct {
	name       string
	end, tempo int
	notes      []noteEvent
	signature  []byte
}

// Decode the output independently, including variable-length deltas. Only
// percussion channel 10 and the four meta event types are expected.
func readPart(t *testing.T, b *bytes.Buffer) midiPart {
	t.Helper()
	read := func(b *bytes.Buffer, n int) []byte {
		if n > b.Len() {
			t.Fatal("short chunk")
		}
		return b.Next(n)
	}
	if string(read(b, 4)) != "MTrk" {
		t.Fatal("track header")
	}
	size := binary.BigEndian.Uint32(read(b, 4))
	data := bytes.NewBuffer(read(b, int(size)))
	next := func() byte { return read(data, 1)[0] }
	number := func() int {
		n := 0
		for range 4 {
			x := next()
			n = n*128 + int(x&127)
			if x < 128 {
				return n
			}
		}
		t.Fatal("five byte delta")
		return 0
	}
	tick := 0
	var part midiPart
	for data.Len() > 0 {
		tick += number()
		switch op := next(); op {
		case 0xff:
			kind := next()
			val := read(data, number())
			switch kind {
			case 3:
				part.name = string(val)
			case 0x51:
				if len(val) != 3 {
					t.Fatal("tempo size")
				}
				part.tempo = int(val[0])<<16 | int(val[1])<<8 | int(val[2])
			case 0x58:
				part.signature = val
			case 0x2f:
				if len(val) != 0 || data.Len() != 0 {
					t.Fatal("data after end")
				}
				part.end = tick
				return part
			default:
				t.Fatalf("unexpected meta event %x", kind)
			}
		case 0x99, 0x89:
			part.notes = append(part.notes, noteEvent{tick, op, next(), next()})
		default:
			t.Fatalf("unexpected channel or command %x", op)
		}
	}
	t.Fatal("missing end")
	return part
}

func TestMIDIOrderAndEvents(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	e := document.New(document.Starter(kit))
	if err = e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	if err = e.AddSound(e.Target(e.Pattern().Tracks[0]), kit[instrument.Snare][2]); err != nil {
		t.Fatal(err)
	}
	e.Move(1, 2)
	p := e.Pattern().Clone()
	p.BPM = 137
	for i := range p.Tracks {
		row := &p.Tracks[i]
		row.SetCell("gx.X")
		row.Solo = i != 1
		row.Muted = i == 3
		row.Volume = 0
		row.Grid = music.Sixteenth
	}
	p.Tracks[0].File = "/missing/hat.wav"
	var out bytes.Buffer
	if err := MIDI(&out, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Next(14), []byte("MThd\x00\x00\x00\x06\x00\x01\x00\x03\x00\x60")) {
		t.Fatal("format, count or resolution")
	}
	c := readPart(t, &out)
	if c.end != 96 || c.tempo != int(math.Round(60000000.0/137)) || !bytes.Equal(c.signature, []byte{4, 2, 24, 8}) || len(c.notes) != 0 {
		t.Fatal(c)
	}
	for _, test := range []struct {
		name string
		note byte
	}{{"Hi-hat · Pedal", 44}, {"My Ride · Snare · Rim", 38}} {
		part := readPart(t, &out)
		n := test.note
		want := []noteEvent{{0, 0x99, n, 30}, {12, 0x89, n, 0}, {24, 0x99, n, 80}, {36, 0x89, n, 0}, {72, 0x99, n, 120}, {84, 0x89, n, 0}}
		if part.end != c.end || part.name != test.name || !slices.Equal(part.notes, want) {
			t.Fatalf("expected %s %d, got %+v", test.name, n, part)
		}
	}
	if out.Len() != 0 {
		t.Fatal("muted track in file")
	}
}

func TestMIDIResolutionAndBounds(t *testing.T) {
	for _, tc := range []struct{ a, b, want uint64 }{{1, 4, 96}, {7, 3, 105}, {32767, 1, 32767}, {32768, 1, 30240}, {391, 389, 30240}, {math.MaxUint64, 17, 30240}} {
		if got := resolution([]music.Beat{music.Beats(1, tc.a), music.Beats(1, tc.b)}); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	var buf bytes.Buffer
	if err := writeTrack(&buf, nil, 0x10000000); err == nil || buf.Len() != 0 {
		t.Fatal("oversized delta")
	}
	if err := writeTrack(&buf, nil, 0x0fffffff); err != nil || readPart(t, &buf).end != 0x0fffffff {
		t.Fatal("last valid delta", err)
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(kit)
	p.BPM = 20
	for i := range p.Tracks {
		row := &p.Tracks[i]
		row.Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
		row.OwnBPM = 400
		row.Cell = "X"
	}
	long := p.Tracks[0]
	long.OwnBPM = 0
	long.Muted = true
	long.Grid = music.Grid{Steps: 1, Beats: 32, Tuplet: true}
	long.Cell = "X..............."
	p.Tracks = append(p.Tracks, long)
	if p.ExportSpan() != music.Beats(512, 1) {
		t.Fatal(p.ExportSpan())
	}
	if err := MIDI(&buf, p); err == nil || buf.Len() != 0 {
		t.Fatal("over one million strokes reached writer")
	}
	if err := MIDI(shortMIDI{}, document.Starter(kit)); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}

type shortMIDI struct{}

func (shortMIDI) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestClippedNotes(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	row := document.Starter(kit).Tracks[0]
	row.Cell = "gxX"
	span := music.Beats(1, 100)
	notes := func(step music.Beat) []noteEvent {
		var buf bytes.Buffer
		if err := writeNotes(&buf, row, step, span, 30240, 302); err != nil {
			t.Fatal(err)
		}
		part := readPart(t, &buf)
		if part.end != 302 {
			t.Fatal(part.end)
		}
		return part.notes
	}
	events := notes(music.Beats(1, 40000))
	if len(events) != 604 || events[4].velocity != 120 {
		t.Fatal("rounded collisions", len(events))
	}
	for i, e := range events {
		if e.tick != (i+1)/2 || (e.command == 0x99) != (i%2 == 0) {
			t.Fatal("off and on ordering", i, e)
		}
	}
	last := notes(music.Beats(999, 100000))
	if len(last) != 4 || last[2].tick != 301 || last[3].tick != 302 {
		t.Fatal(last)
	}
}

func TestOwnTempoNoteTimes(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(kit)
	p.Tracks = p.Tracks[:1]
	r := &p.Tracks[0]
	r.OwnBPM = 120
	r.Grid = music.Grid{Steps: 5, Beats: 4, Tuplet: true}
	r.Cell = "Xxg."
	var out bytes.Buffer
	if err := MIDI(&out, p); err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint16(out.Next(14)[12:]) != 96 {
		t.Fatal("wrong resolution")
	}
	if readPart(t, &out).end != 256 {
		t.Fatal("wrong conductor length")
	}
	part := readPart(t, &out)
	if len(part.notes) != 6 || part.notes[2].tick != 64 || part.notes[4].tick != 128 || part.end != 256 {
		t.Fatal(part)
	}
}

func TestExportLength(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(kit)
	p.BPM = 400
	p.Tracks = p.Tracks[:1]
	p.Tracks[0].Grid = music.Quarter
	p.Tracks[0].Cell = "X"
	for _, tc := range []struct {
		factors       []int
		beats         int
		representable bool
	}{
		{[]int{3}, 9, true}, {[]int{16, 8}, 256, true}, {[]int{32}, 64, true},
		{[]int{32, 27, 25, 7, 11, 13, 17, 19, 23, 29, 31}, 64, false},
		{nil, 512, true},
	} {
		p.Tracks = p.Tracks[:1]
		long := p.Tracks[0]
		long.Muted = true
		add := func(steps, beats int) {
			long.ID++
			long.Grid = music.Grid{Steps: 1, Beats: beats, Tuplet: true}
			long.Cell = music.Cell(strings.Repeat("X", steps))
			p.Tracks = append(p.Tracks, long)
		}
		if tc.factors == nil {
			add(16, 32)
		}
		for _, n := range tc.factors {
			add(n, n)
		}
		if _, ok := p.Cycle(); ok != tc.representable {
			t.Fatal(tc, ok)
		}
		var mid bytes.Buffer
		if err := MIDI(&mid, p); err != nil {
			t.Fatal(err)
		}
		mid.Next(14)
		conductor, heard := readPart(t, &mid), readPart(t, &mid)
		if conductor.end != 96*tc.beats || heard.end != conductor.end || mid.Len() != 0 {
			t.Fatal("MIDI span", tc)
		}
		plan := samplePlan(samplePart(1, .125))
		plan.BPM = p.BPM
		var sink chunkCounter
		if _, err := WAV(&sink, plan, p.ExportSpan()); err != nil || sink.bytes != 44+2*(audio.Rate+7200*tc.beats) {
			t.Fatal("WAV span", tc, sink.bytes, err)
		}
	}
}

func TestSimultaneousHatsKeepBothNotes(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(kit)
	p.Tracks = p.Tracks[:2]
	p.Tracks[0].Switch(kit[instrument.HiHat][2])
	for i := range p.Tracks {
		p.Tracks[i].Cell = "X"
	}
	var b bytes.Buffer
	if err := MIDI(&b, p); err != nil {
		t.Fatal(err)
	}
	b.Next(14)
	readPart(t, &b)
	for _, note := range []byte{46, 44} {
		events := readPart(t, &b).notes
		if len(events) != 2 || events[0].tick != 0 || events[0].note != note {
			t.Fatal(events)
		}
	}
}
