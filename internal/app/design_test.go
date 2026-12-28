package app

import (
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestPreparedDesigns(t *testing.T) {
	s := newSession(t)
	p := s.Editor.Pattern().Clone()
	p.Tracks = p.Tracks[2:]
	s.Open(p, "")
	e := s.Editor
	if err := e.Make(3, nil); err != nil {
		t.Fatal(err)
	}
	target := e.Target(e.Pattern().Tracks[0])
	if err := e.AddSound(target, s.Kit[instrument.Kick][1]); err != nil {
		t.Fatal(err)
	}
	m := e.Pattern().Tracks[0].Made
	e.EditTrack(4, func(t *document.Track) { t.Use(m.Independent(), 1) })
	lib := new(Library)
	s.Attach(lib)
	done := make(chan struct{}, 1)
	s.OnSamples(func() { done <- struct{}{} })
	settle := func() {
		t.Helper()
		s.Flush()
		for s.Loading() {
			select {
			case <-done:
				s.Flush()
			case <-time.After(5 * time.Second):
				t.Fatal("worker did not wake the session")
			}
		}
	}
	settle()
	start := s.plan.Parts[0].Sound
	if start != s.plan.Parts[1].Sound || len(lib.presets) != 1 {
		t.Fatal("independent identical designs rendered twice")
	}
	e.EditTrack(3, func(t *document.Track) { t.Select(t.Made.Sounds[0]) })
	settle()
	other := s.plan.Parts[0].Sound
	e.EditTrack(3, func(t *document.Track) { t.Select(t.Made.Sounds[1]) })
	settle()
	if s.plan.Parts[0].Sound != start || len(lib.presets) != 2 {
		t.Fatal("failed to reuse alternate")
	}
	score := &s.Score.Lanes[0][0]
	target = e.Target(e.Pattern().Tracks[0])
	for i := range 40 {
		if err := e.EditInstrument(target, func(m *instrument.Made, p *instrument.Preset) error {
			p.Knobs.Seconds = .05
			return p.Set("level", float64(i)/50)
		}); err != nil {
			t.Fatal(err)
		}
		settle()
		if len(lib.presets) > 3 || s.plan.Parts[1].Sound != start {
			t.Fatal("unbounded cache or unrelated track changed", i)
		}
		if &s.Score.Lanes[0][0] != score {
			t.Fatal("knob rebuilt the score")
		}
	}
	e.EditTrack(3, func(t *document.Track) { t.Select(t.Made.Sounds[0]) })
	settle()
	if s.plan.Parts[0].Sound != other {
		t.Fatal("lost needed alternate")
	}
	e.Remove(4)
	e.Remove(3)
	settle()
	if len(lib.presets) != 0 {
		t.Fatal("unused designs retained")
	}
}
