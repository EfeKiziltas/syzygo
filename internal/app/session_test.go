package app

import (
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestEditPlayAndUndo(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(k)
	if s.Dirty() || s.Editor.CanUndo() || s.Score.LimbMeetings != 52 {
		t.Fatal("initial state")
	}
	p := s.Editor.Pattern().Clone()
	p.Tracks = p.Tracks[3:]
	s.Open(p, "")
	s.Attach(new(Library))
	s.WantPlay = true
	s.Editor.EditTrack(4, func(t *document.Track) { t.Muted = true })
	s.Flush()
	buf := make([]float32, 256)
	s.Player.Render(buf)
	for _, v := range buf {
		if v != 0 {
			t.Fatal("mute was too late")
		}
	}
	start := s.Player.State()
	s.Editor.EditTrack(4, func(t *document.Track) { t.SetCell(t.Cell.Set(1, music.Accent)) })
	s.Flush()
	s.Player.Render(buf)
	saved := s.Editor.Pattern()
	s.Editor.Undo()
	s.Flush()
	s.Player.Render(buf)
	if s.Editor.Pattern().Tracks[0].Cell != "X.." || s.Player.State().Position.Beat <= start.Position.Beat {
		t.Fatal("playback reset")
	}
	s.Saved(saved, "Beat.json")
	if !s.Dirty() || s.Title() != "Beat" {
		t.Fatal("late save covered another edit")
	}
	s.WantPlay = false
	s.Flush()
	s.Player.Render(buf)
	if s.Player.State().Playing {
		t.Fatal("failed to stop")
	}
}

func TestScoreFollowsTheWrittenPattern(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := New(k)
	if s.WindowTitle() != "Untitled — Syzygo" || s.Player.State().Requested || s.Editor.CanRedo() {
		t.Fatal("unexpected startup state")
	}
	initial := &s.Score.Lanes[0][0]
	s.Editor.EditTrack(2, func(row *document.Track) { row.Muted = true; row.Volume = 60; row.EQ[0] = 3; row.Type("?") })
	s.Flush()
	if initial != &s.Score.Lanes[0][0] || s.WindowTitle() != "Untitled • — Syzygo" {
		t.Fatal("mix and draft changes rebuilt the score or missed edited mark")
	}
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(k[instrument.HiHat][2]) })
	s.Flush()
	if len(s.Score.Conflicts) != 9 {
		t.Fatal("missing conflicts on muted part")
	}
	s.SelectConflict(-1)
	if s.Conflict != 8 || s.Advice.Suggestion != "Choose the sound Pedal · Chick on track 2." {
		t.Fatal("bad suggestion", s.Advice)
	}
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(k[instrument.HiHat][9]) })
	s.Flush()
	if s.Conflict != 0 || s.Advice.Suggestion != "" || len(s.Score.Conflicts) != 0 {
		t.Fatal("stale conflict after applying advice")
	}
}

func TestPracticeClickPreparation(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	s.Practice.Enabled = true
	s.Flush()
	a := s.plan.Click
	s.Practice.Volume = 50
	s.Flush()
	b := s.plan.Click
	if a.Sounds == nil || a.Sounds != b.Sounds || b.Gain != .25 || a.Gain == b.Gain {
		t.Fatal("volume did not reuse click pair")
	}
	for _, i := range []int{1, 2, 0} {
		s.Practice.Sound = i
		s.Flush()
		c := s.plan.Click
		if c.Sounds == b.Sounds || (c.Sounds == a.Sounds) != (i == 0) {
			t.Fatal("wrong click choice", i)
		}
		b = c
	}
}
