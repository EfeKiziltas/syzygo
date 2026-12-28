package export_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func starter(t *testing.T) document.Pattern {
	t.Helper()
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	return document.Starter(kit)
}

func TestMIDI(t *testing.T) {
	p := starter(t)
	var buf bytes.Buffer
	if err := export.MIDI(&buf, p); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if string(b[:4]) != "MThd" || binary.BigEndian.Uint16(b[10:]) != 5 || binary.BigEndian.Uint16(b[12:]) != 96 {
		t.Fatal("header")
	}
	for _, part := range p.Tracks {
		if !bytes.Contains(b, []byte(part.Sound.Part())) || !bytes.Contains(b, []byte{0x99, part.Sound.Note, 120}) {
			t.Fatal(part.Sound.Name)
		}
	}
	p.Tracks[0].Muted = true
	buf.Reset()
	if err := export.MIDI(&buf, p); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(buf.Bytes(), []byte("Ride")) || binary.BigEndian.Uint16(buf.Bytes()[10:]) != 4 {
		t.Fatal("muted track exported")
	}
	p.Tracks[0].Solo = true
	if !errors.Is(export.MIDI(&buf, p), export.ErrSilent) {
		t.Fatal("all silent")
	}
}

func TestStreamedWAV(t *testing.T) {
	p := starter(t)
	p.Tracks = p.Tracks[3:]
	var l app.Library
	plan := l.Prepare(p, app.DefaultPractice())
	var buf bytes.Buffer
	tail, err := export.WAV(&buf, plan, p.ExportSpan())
	if err != nil {
		t.Fatal(err)
	}
	n := int(p.ExportSpan().Frames(p.BPM, audio.Rate)) + tail
	b := buf.Bytes()
	if len(b) != 44+n*2 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" || tail != audio.Rate {
		t.Fatal("length or tail")
	}
	if binary.LittleEndian.Uint32(b[24:]) != 48000 || binary.LittleEndian.Uint32(b[40:]) != uint32(n*2) {
		t.Fatal("invalid header")
	}
	if bytes.Equal(b[44:], make([]byte, n*2)) {
		t.Fatal("silent WAV")
	}
	withClick := app.DefaultPractice()
	withClick.Enabled = true
	var also bytes.Buffer
	if _, err := export.WAV(&also, l.Prepare(p, withClick), p.ExportSpan()); err != nil || !bytes.Equal(b, also.Bytes()) {
		t.Fatal("practice changed file", err)
	}
	if _, err := export.WAV(shortWriter{}, plan, p.ExportSpan()); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

// Optional fixtures are independent exports from an isolated Syzygy v2.1.0.
// The header, every 16-bit PCM frame and the complete MIDI file must agree.
func TestRustStarter(t *testing.T) {
	dir := os.Getenv("SYZYGO_REFERENCE_DIR")
	if dir == "" {
		t.Skip("set SYZYGO_REFERENCE_DIR for the cross-language comparison")
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	p := starter(t)
	var b bytes.Buffer
	if err := export.MIDI(&b, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b.Bytes(), read("starter-rust.mid")) {
		t.Fatal("starter MIDI differs")
	}
	b.Reset()
	var l app.Library
	_, err := export.WAV(&b, l.Prepare(p, app.DefaultPractice()), p.ExportSpan())
	if err != nil {
		t.Fatal(err)
	}
	want, got := read("starter-rust.wav"), b.Bytes()
	if len(got) != len(want) || !bytes.Equal(got[:44], want[:44]) {
		t.Fatal("waveform size or format changed")
	}
	sample := func(b []byte) int { return int(int16(binary.LittleEndian.Uint16(b))) }
	for i := 44; i < len(want); i += 2 {
		d := sample(want[i:]) - sample(got[i:])
		if d != 0 {
			t.Fatalf("frame %d differs by %d", (i-44)/2, d)
		}
	}
	t.Logf("MIDI and WAV match exactly, including all %d PCM frames", (len(want)-44)/2)
}

func TestCustomNote(t *testing.T) {
	e := document.New(starter(t))
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	e.EditTrack(1, func(t *document.Track) { t.Solo = true })
	r := e.Pattern().Tracks[0]
	if r.Sound.Note == 72 {
		t.Fatal("expected a different original note")
	}
	if err := e.EditInstrument(e.Target(r), func(_ *instrument.Made, s *instrument.Preset) error { s.Note = 72; return nil }); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := export.MIDI(&out, e.Pattern()); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out.Bytes(), []byte{0x99, 72}) || !bytes.Contains(out.Bytes(), []byte{0x89, 72, 0}) || e.Pattern().Tracks[0].Sound.Design != r.Sound.Design {
		t.Fatal("note override lost or altered the sound")
	}
}
