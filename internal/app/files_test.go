package app

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// The device and the WAV encoder ask for different block sizes. Compare a
// complete cycle and the ringing sounds after Stop on the next downbeat.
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
	// Let the first ride finish before comparing with a fresh WAV.
	for i := 0; i < 4*s.Player.Rate(); i += len(buf) {
		s.Player.Render(buf)
	}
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
	end := (len(data) - 44) / 2
	for offset, block := 0, 0; offset < end; block++ {
		n := min(end-offset, sizes[block%len(sizes)])
		if offset < frames {
			n = min(n, frames-offset)
		} else if offset == frames {
			s.Stop()
		}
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

func allowReplace(t *testing.T, path string) *storage.Target {
	t.Helper()
	target, err := storage.Replacement(path)
	if err != nil || target == nil {
		t.Fatal("expected an existing file to replace", err)
	}
	return target
}

func TestRefusedExportKeepsDestination(t *testing.T) {
	s := newSession(t)
	for _, ext := range []string{"mid", "wav"} {
		path := filepath.Join(t.TempDir(), "existing."+ext)
		if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		job := FileJob{Path: path, Kit: s.Kit, Pattern: s.Editor.Pattern().Clone(), Replace: allowReplace(t, path)}
		job.Pattern.Tracks[0].Muted = true
		job.Pattern.Tracks[0].Solo = true
		if _, err := job.Run(); !errors.Is(err, export.ErrSilent) {
			t.Fatal("muted", err)
		}
		job.Pattern.Tracks = nil
		if _, err := job.Run(); !errors.Is(err, export.ErrEmpty) {
			t.Fatal("empty", err)
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != "existing" {
			t.Fatal("overwritten", err)
		}
		job.Pattern = s.Editor.Pattern().Clone()
		job.Pattern.Tracks = job.Pattern.Tracks[3:]
		job.Pattern.Tracks[0].Volume = 0
		if _, err := job.Run(); err != nil {
			t.Fatal("zero gain excluded", err)
		}
	}
}

func TestRenderedMixMatchesLive(t *testing.T) {
	s := newSession(t)
	p := s.Editor.Pattern().Clone()
	dir := t.TempDir()
	file := filepath.Join(dir, "own.wav")
	writeRecording(t, file, 255)
	p.BPM = 153
	for i := range p.Tracks {
		tr := &p.Tracks[i]
		tr.Cell = "XxgXX.gx"
		tr.Grid = music.Sixteenth
		tr.EQ = [3]int{-2, i, 4}
	}
	p.Tracks[0].Switch(s.Kit[instrument.HiHat][2])
	p.Tracks[0].Volume = 57
	p.Tracks[1].Cell = ".X..Xg.."
	p.Tracks[2].File = file
	p.Master.EQ = [3]int{4, -4, 9}
	p.Master.Volume = 96
	s.Attach(new(Library))
	s.Open(p, "")
	s.WantPlay = true
	s.Flush()
	path := filepath.Join(dir, "mix.wav")
	if _, err := WriteFile(path, p, s.Kit); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	frames := int(p.ExportSpan().Frames(p.BPM, 48000))
	buf := make([]float32, frames)
	s.Player.Render(buf)
	limited := false
	for i, x := range buf {
		if math.Abs(float64(x)) > .9 {
			limited = true
		}
		got := int16(binary.LittleEndian.Uint16(data[44+2*i:]))
		if want := int16(math.Round(float64(x * 32767))); got != want {
			t.Fatal("mix at frame", i, got, want)
		}
	}
	if !limited {
		t.Fatal("test did not drive limiter")
	}
}

func TestMutedConflictStillPlaysAndExports(t *testing.T) {
	s := newSession(t)
	p := s.Editor.Pattern().Clone()
	p.Tracks = p.Tracks[:2]
	p.Tracks[1].Select(s.Kit[instrument.Snare][0])
	for i := range p.Tracks {
		p.Tracks[i].SetCell("X")
		p.Tracks[i].Pin = instrument.RightHand
	}
	p.Tracks[0].Muted = true
	s.Attach(new(Library))
	s.Open(p, "")
	s.WantPlay = true
	s.Flush()
	output := make([]float32, 512)
	s.Player.Render(output)
	if !s.Player.State().Playing || slices.Max(output) == 0 || len(s.Score.Conflicts) != 1 || !s.Score.Lanes[0][0].Conflict {
		t.Fatal("muted conflict not analysed or blocked playback", s.Score)
	}
	dir := t.TempDir()
	for _, ext := range []string{".json", ".svg", ".mid", ".wav"} {
		path := filepath.Join(dir, "conflict"+ext)
		if _, err := WriteFile(path, p, s.Kit); err != nil {
			t.Fatal(ext, err)
		}
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			t.Fatal(ext, err)
		}
		if ext == ".svg" && (strings.Count(string(data), `class="conflict"`) != 2 || !strings.Contains(string(data), `opacity=".5"`)) {
			t.Fatal("missing dimmed and audible conflict marks")
		}
	}
}
