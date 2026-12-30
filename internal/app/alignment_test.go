package app

import (
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

func TestRealignment(t *testing.T) {
	s := newSession(t)
	short, text := s.Realignment()
	if !strings.Contains(text, "10½ bars of 4/4") || !strings.Contains(short, "42 beats") {
		t.Fatal(short, text)
	}
	if n := testing.AllocsPerRun(1000, func() { s.Realignment() }); n != 0 {
		t.Fatal("reformatted the same cycle", n)
	}
	s.Editor.EditTrack(1, func(row *document.Track) { row.SetCell("X...") })
	s.RefreshScore()
	if title, detail := s.Realignment(); title != "6 beats · 1½ bars" || !strings.Contains(detail, "1½ bars of 4/4") {
		t.Fatal(title, detail)
	}
	s.Editor.Undo()
	s.RefreshScore()
	if title, detail := s.Realignment(); title != short || detail != text {
		t.Fatal("Undo left a stale summary", title, detail)
	}
	s.Practice.Enabled = true
	s.Practice.BeatsPerBar = 3
	if _, text = s.Realignment(); !strings.Contains(text, "14 bars of 3/4") {
		t.Fatal(text)
	}
	s.Practice.Enabled = false
	if _, text = s.Realignment(); !strings.Contains(text, "10½ bars of 4/4") {
		t.Fatal(text)
	}
	s.Attach(new(Library))
	want := func(after bool) {
		t.Helper()
		s.Flush()
		s.Player.Render(make([]float32, 257))
		if _, text = s.Realignment(); strings.Contains(text, "after the next Play") != after {
			t.Fatal(text)
		}
	}
	s.WantPlay = true
	want(false)
	setTempo(s, 121)
	want(false)
	own := func(id document.ID, n int) { s.Editor.EditTrack(id, func(t *document.Track) { t.OwnBPM = n }) }
	own(1, 121)
	want(true)
	s.Stop()
	want(true)
	s.WantPlay = true
	want(false)
	s.Editor.Move(1, 2)
	want(false)
	setTempo(s, 111)
	want(true)
	own(1, 0)
	want(false)
	s.Stop()
	own(2, 103)
	want(false)
	s.WantPlay = true
	want(false)
	own(2, 201)
	want(true)
	s.Open(document.Starter(s.Kit), "")
	want(false)
	s.Editor.Change(func(p *document.Pattern) { p.Tracks = nil })
	s.Flush()
	if short, _ := s.Realignment(); short != "Overview needs a track" {
		t.Fatal(short)
	}
}
