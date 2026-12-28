package app

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// The device and the WAV encoder ask for different block sizes. Compare a
// complete cycle before the next downbeat, where only the file decays.
func TestLiveCycleMatchesWAV(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(kit)
	s.Attach(new(Library))
	s.WantPlay = true
	s.Flush()
	buf := make([]float32, 997)
	s.Player.Render(buf[:256])
	s.Editor.EditTrack(1, func(row *document.Track) { row.Type("g.x.x..") })
	s.Flush()
	s.Player.Render(buf[:256])
	if s.Player.State().Plan.Parts[0].Cell != "g.x.x.." || !s.Editor.Undo() {
		t.Fatal("live edit did not reach the mixer")
	}
	s.Flush()
	s.Player.Render(buf[:256])
	s.WantPlay = false
	s.Flush()
	s.Player.Render(buf[:256])
	path := filepath.Join(t.TempDir(), "cycle.wav")
	if _, err := WriteFile(path, s.Editor.Pattern(), kit); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const frames = 1209600 // 42 beats at 100 BPM at 48 kHz
	if len(data) != 44+2*(frames+158880) {
		t.Fatal("unexpected WAV length", len(data))
	}
	// An unfinished draft must leave the restored cell playable.
	s.Editor.EditTrack(1, func(row *document.Track) { row.Type("X?") })
	s.WantPlay = true
	s.Flush()
	sizes := [...]int{1, 127, 256, 511, 997}
	for offset, block := 0, 0; offset < frames; block++ {
		n := min(frames-offset, sizes[block%len(sizes)])
		s.Player.Render(buf[:n])
		for i, v := range buf[:n] {
			got := int16(math.Round(float64(v * 32767)))
			want := int16(binary.LittleEndian.Uint16(data[44+2*(offset+i):]))
			if got != want {
				t.Fatalf("frame %d, live %d, file %d", offset+i, got, want)
			}
		}
		offset += n
	}
}

func TestWriteFile(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(kit)
	dir := t.TempDir()
	for _, output := range []struct{ ext, magic, detail string }{
		{".json", "{", "Saved pattern"},
		{".MID", "MThd", "42 beats of MIDI"},
		{".wav", "RIFF", "42 beats of audio plus 3.31 s decay"},
	} {
		path := filepath.Join(dir, "drums"+output.ext)
		message, err := WriteFile(path, p, kit)
		if err != nil || !strings.Contains(message, output.detail) {
			t.Fatal(message, err)
		}
		b, err := os.ReadFile(path)
		if err != nil || len(b) < 4 || string(b[:len(output.magic)]) != output.magic {
			t.Fatal("unexpected output", output.ext, err)
		}
		if _, err := WriteFile(path, p, kit); !errors.Is(err, os.ErrExist) {
			t.Fatal("expected name collision")
		}
	}
	for i := range p.Tracks {
		p.Tracks[i].Muted = true
	}
	for _, ext := range []string{".wav", ".mid", ".txt"} {
		path := filepath.Join(dir, "empty"+ext)
		msg, err := WriteFile(path, p, kit)
		if err == nil || msg != "" || ext != ".txt" && !errors.Is(err, export.ErrSilent) {
			t.Fatal("expected export error", err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("failed export left a file")
		}
	}
}
