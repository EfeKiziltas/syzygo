package app

import (
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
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

func TestUnselectedPedalAdvice(t *testing.T) {
	s := newSession(t)
	e := s.Editor
	e.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	if err := e.Make(2, nil); err != nil {
		t.Fatal(err)
	}
	expect := func(text string) {
		t.Helper()
		s.Flush()
		if len(s.Score.Conflicts) != 9 || s.Advice.Suggestion != text || s.Advice.Text != s.Advice.Reason+" "+s.Advice.Steps+" "+text {
			t.Fatal(s.Advice)
		}
	}
	const move = "Move a hit to another step."
	expect(move)
	t2 := func() document.Track { return e.Pattern().Tracks[1] }
	if err := e.AddSound(e.Target(t2()), s.Kit[instrument.HiHat][9]); err != nil {
		t.Fatal(err)
	}
	e.EditTrack(2, func(row *document.Track) { row.Select(row.Made.Sounds[0]) })
	expect("Choose the sound Chick on track 2.")
	original := t2().Sound.ID
	if err := e.EditInstrument(e.Target(t2()), func(m *instrument.Made, _ *instrument.Preset) error {
		m.Sounds[1].Name = "Foot"
		m.Sounds[1].Follow = false
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	expect("Choose the sound Foot on track 2.")
	reading := s.Advice.Text
	if n := testing.AllocsPerRun(200, func() {
		s.RefreshScore()
		s.SelectConflict(s.Conflict)
		if s.Advice.Steps == "" || s.Advice.Suggestion == "" || s.Advice.Text != reading ||
			s.Score.CycleLabel != "42 beats" || s.Score.LimbNotice != "9 limb conflicts" ||
			s.Score.Summary != "42 beats, 4 tracks, 52 limb meetings, 9 limb conflicts." ||
			s.Score.MeetingLabel != "52 limb meetings" || s.Score.ConflictLabel != "9 conflicts" {
			panic("missing cached wording")
		}
	}); n != 0 {
		t.Fatal("steady conflict reads allocated", n)
	}
	if err := e.EditInstrument(e.Target(t2()), func(m *instrument.Made, _ *instrument.Preset) error { return m.Sounds[1].SetStroke("snare_rim") }); err != nil {
		t.Fatal(err)
	}
	expect(move)
	e.Undo()
	expect("Choose the sound Foot on track 2.")
	if err := e.EditInstrument(e.Target(t2()), func(m *instrument.Made, _ *instrument.Preset) error { m.Sounds = m.Sounds[:1]; return nil }); err != nil {
		t.Fatal(err)
	}
	expect(move)
	if t2().Sound.ID != original {
		t.Fatal("changed selected sound")
	}
}

func TestUndoAndRedoWhilePlaying(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	s.Practice.Enabled = true
	s.Practice.CountBars = 0
	s.Practice.BeatsPerBar = 7
	practice := s.Practice
	s.WantPlay = true
	var buf [256]float32
	var before float64
	expect := func(edited bool) {
		t.Helper()
		s.Flush()
		s.Player.Render(buf[:])
		state := s.Player.State()
		p := s.Editor.Pattern()
		if !state.Playing || state.Position.Beat <= before || s.Practice != practice || state.Plan.Click.BeatsPerBar != 7 {
			t.Fatal("playing or practice interrupted")
		}
		before = state.Position.Beat
		a := state.Plan
		if a.BPM != p.BPM || a.Master != audio.NewStrip(p.Master.Gain(), p.Master.EQ) || a.Strips[0] != audio.NewStrip(p.Tracks[0].Gain(), p.Tracks[0].EQ) {
			t.Fatal("stale playback controls")
		}
		if s.Dirty() != edited || strings.Contains(s.WindowTitle(), "•") != edited || (len(s.Score.Conflicts) > 0) != edited {
			t.Fatal("wrong mark or analysis")
		}
	}
	expect(false)
	s.Editor.Change(func(p *document.Pattern) {
		p.BPM = 154
		p.Master.Volume = 38
		p.Tracks[0].EQ[1] = -5
		p.Tracks[0].Volume = 46
		p.Tracks[1].Select(s.Kit[instrument.HiHat][2])
	})
	expect(true)
	for range 5 {
		if !s.Editor.Undo() {
			t.Fatal("undo")
		}
		expect(false)
		if !s.Editor.Redo() {
			t.Fatal("redo")
		}
		expect(true)
	}
}
