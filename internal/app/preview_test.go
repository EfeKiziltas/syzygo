package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func expectAudition(t *testing.T, s *Session, hits uint16) {
	t.Helper()
	buf := make([]float32, 4096)
	s.Player.Render(buf)
	if s.Player.State().Playing || s.Player.State().Requested {
		t.Fatal("preview moved the transport")
	}
	want := make([]float32, len(buf))
	if hits != 0 {
		plan := *s.plan
		plan.Parts = slices.Clone(plan.Parts)
		plan.Click = audio.Click{}
		for i := range plan.Parts {
			plan.Parts[i].Cell = "."
			if hits&(1<<i) != 0 {
				plan.Parts[i].Cell = "X"
			}
		}
		var mixer audio.Mixer
		mixer.Start(&plan)
		mixer.Render(want)
		if !slices.ContainsFunc(want, func(x float32) bool { return x != 0 }) {
			t.Fatal("reference accent silent")
		}
	}
	if !slices.Equal(buf, want) {
		t.Fatalf("expected accents on lanes %016b through the live strips", hits)
	}
}

func TestAuditionThroughMixer(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	e := s.Editor
	e.Change(func(p *document.Pattern) {
		p.Master.Volume = 56
		p.Master.EQ[0] = -7
		p.Tracks[0].Volume = 37
		p.Tracks[0].EQ[1] = 9
	})
	before := e.Pattern().Tracks[0]
	e.EditTrack(before.ID, func(r *document.Track) { r.Select(s.Kit[instrument.Ride][2]) })
	s.HearChange(before)
	s.Listen(e.Pattern().Tracks[0])
	s.Flush()
	expectAudition(t, s, 1)
	s.Stop()
	// Let the existing ride finish. Only a fresh preview could then sound.
	var tail [2048]float32
	for i := 0; i < 4*s.Player.Rate(); i += len(tail) {
		s.Player.Render(tail[:])
	}
	s.HearChange(e.Pattern().Tracks[0])
	s.Flush()
	expectAudition(t, s, 0)
	e.EditTrack(2, func(r *document.Track) { r.Solo = true; r.Muted = true })
	for _, r := range e.Pattern().Tracks {
		s.Listen(r)
	}
	s.Flush()
	expectAudition(t, s, 0)
}

func TestAuditionCancelledBeforeFirstBuffer(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	e := s.Editor
	before := e.Pattern().Tracks[0]
	for _, cancel := range []string{"undo", "open", "undo before device", "undo during load", "stop"} {
		t.Run(cancel, func(t *testing.T) {
			e = s.Editor
			e.EditTrack(before.ID, func(r *document.Track) { r.Select(s.Kit[instrument.Ride][1]) })
			s.HearChange(before)
			switch cancel {
			case "undo":
				e.Undo()
			case "open":
				s.Open(s.saved, "")
			case "undo before device":
				s.Flush()
				e.Undo()
			case "undo during load":
				s.Flush()
				e.Undo()
				// A pending worker cannot keep an obsolete request alive.
				s.samples.pending = make(chan recordings)
			case "stop":
				s.Flush()
				s.Stop()
				e.Undo()
			}
			s.Flush()
			expectAudition(t, s, 0)
			s.samples.pending = nil
			s.Stop()
		})
	}
}

func TestAuditionWaitsForRecording(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one.wav")
	writeRecording(t, path, 192)
	s := newSession(t)
	s.Attach(new(Library))
	wake := make(chan struct{}, 5)
	s.OnSamples(func() { wake <- struct{}{} })
	e := s.Editor
	before := e.Pattern().Tracks[0]
	if err := e.LoadSample(e.Target(before), path); err != nil {
		t.Fatal(err)
	}
	s.HearChange(before)
	s.Listen(e.Pattern().Tracks[1])
	s.Listen(e.Pattern().Tracks[2])
	s.Listen(e.Pattern().Tracks[3])
	s.Flush()
	if !s.Loading() {
		t.Fatal("missing background read")
	}
	e.Move(1, 3)
	e.EditTrack(2, func(r *document.Track) { r.Muted = true })
	e.EditTrack(3, func(r *document.Track) { r.Select(s.Kit[instrument.Snare][2]) })
	for s.Loading() {
		select {
		case <-wake:
			s.Flush()
		case <-time.After(4 * time.Second):
			t.Fatal("no reply from worker")
		}
	}
	if len(s.plan.Parts[3].Sound.Accent.Samples) != 4 {
		t.Fatal("did not wait for recording")
	}
	expectAudition(t, s, 1<<2|1<<3)
}

func TestLowerFaderDuringPreparation(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	e := s.Editor
	first := e.Pattern().Tracks[0]
	s.Listen(first)
	s.Listen(e.Pattern().Tracks[1])
	s.Flush()
	// No buffer has run. The old plan remains in use during a load.
	s.samples.pending = make(chan recordings)
	e.EditTrack(first.ID, func(r *document.Track) { r.Volume = 0 })
	s.Flush()
	e.Undo()
	s.samples.pending = nil
	s.Flush()
	expectAudition(t, s, 2)
}

func TestPlayTakesPrecedence(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	s.Practice.Enabled = true
	s.Practice.CountBars = 0
	before := s.Editor.Pattern().Tracks[0]
	s.Editor.EditTrack(1, func(r *document.Track) { r.Select(s.Kit[instrument.Ride][1]); r.SetCell(".") })
	s.HearChange(before)
	s.TestClick()
	s.WantPlay = true
	s.Flush()
	buf, want := make([]float32, 2048), make([]float32, 2048)
	s.Player.Render(buf)
	var mixer audio.Mixer
	mixer.Start(s.plan)
	mixer.Render(want)
	if !slices.Equal(buf, want) {
		t.Fatal("doubled first beat")
	}
	s.HearChange(before)
	s.TestClick()
	s.Flush()
	s.Player.Render(buf)
	mixer.Render(want)
	if !slices.Equal(buf, want) {
		t.Fatal("automatic preview over playback")
	}
	s.Listen(s.Editor.Pattern().Tracks[0])
	s.Flush()
	s.Player.Render(buf)
	mixer.Render(want)
	if slices.Equal(buf, want) {
		t.Fatal("no explicit accent during playback")
	}
}
