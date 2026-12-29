package lab

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

func playerAt(t *testing.T, rate int) *player.Player {
	t.Helper()
	out := new(player.Player)
	must(t, out.Configure(rate))
	return out
}

func TestPlayback(t *testing.T) {
	s := newSession(t)
	out := playerAt(t, 16000)
	changed := make(chan struct{}, 1)
	p := NewPlayback(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer p.Close()
	if p.Listen(s, s.Target()) {
		t.Fatal("listened without an output")
	}
	p.Connect(out)
	if !p.Listen(s, s.Target()) {
		t.Fatal("listen refused")
	}
	must(t, p.Sync(s))
	waitFor(t, changed)
	must(t, p.Sync(s))
	var got, want [256]float32
	var m audio.Mixer
	m.Start(p.current.plan)
	m.Render(want[:]) // the first step of Alone is an accent
	out.Render(got[:])
	if got != want || got == ([256]float32{}) || out.State().Playing {
		t.Fatal("Listen was not the isolated accent")
	}
	p.Toggle()
	must(t, p.Sync(s))
	m.Start(p.current.plan)
	m.Render(want[:]) // the audition is still ringing under the first hit
	out.Render(got[:])
	state := out.State()
	if got != want || !state.Playing || state.Plan.Rate != 16000 {
		t.Fatal("play", state)
	}
	if n := testing.AllocsPerRun(100, func() {
		if p.Sync(s) != nil {
			panic("sync")
		}
	}); n != 0 {
		t.Fatal(n, "allocations on unchanged frames")
	}
	edit(t, s, func(p *instrument.Preset) { p.Note = 36 })
	must(t, p.Sync(s))
	m.Render(want[:])
	out.Render(got[:])
	if got != want || out.State().Plan != state.Plan || out.State().Position.Beat <= state.Position.Beat || p.pending != (soundKey{}) {
		t.Fatal("MIDI edit restarted audio")
	}
	p.Toggle()
	if p.Listen(s, s.Target()) {
		t.Fatal("heard edit whilst stopping")
	}
	must(t, p.Sync(s))
	m.Stop()
	m.Render(want[:])
	out.Render(got[:])
	if p.Playing() || out.State().Playing || got != want {
		t.Fatal("did not stop")
	}
}

func TestWaitingListenAndDeviceLoss(t *testing.T) {
	s := newSession(t)
	changed := make(chan struct{}, 8)
	p := NewPlayback(func() { changed <- struct{}{} })
	defer p.Close()
	out := playerAt(t, 8000)
	p.Connect(out)
	before := s.Target()
	p.Listen(s, before)
	must(t, p.Sync(s))
	s.Compare(Comparison{Family: instrument.HiHat, Kit: true, Slot: 9})
	if p.Listen(s, before) {
		t.Fatal("stale Listen accepted")
	}
	waitFor(t, changed)
	must(t, p.Sync(s))
	var buf [256]float32
	out.Render(buf[:])
	if buf != ([256]float32{}) {
		t.Fatal("stale Listen followed a comparison")
	}
	p.Toggle()
	must(t, p.Sync(s))
	p.Stop()
	must(t, p.Sync(s))
	out.Render(buf[:])
	if out.State().Playing || buf != ([256]float32{}) {
		t.Fatal("late Play beat Stop")
	}
	p.Toggle()
	must(t, p.Sync(s))
	p.Connect(nil)
	must(t, p.Sync(s))
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .7 })
	p.Toggle()
	if p.Playing() || !s.Current.Dirty() {
		t.Fatal("lost edits or started without audio")
	}
	fresh := playerAt(t, 44100)
	p.Connect(fresh)
	must(t, p.Sync(s))
	fresh.Render(buf[:])
	if fresh.State().Playing || buf != ([256]float32{}) {
		t.Fatal("reconnected with sound")
	}
}

func TestLiveSwitchPreservesBacking(t *testing.T) {
	s := newSession(t)
	must(t, s.OpenKit(instrument.Snare))
	s.Groove = true
	out := playerAt(t, 16000)
	changed := make(chan struct{}, 4)
	p := NewPlayback(func() { changed <- struct{}{} })
	defer p.Close()
	p.Connect(out)
	p.Toggle()
	submit := func() {
		must(t, p.Sync(s))
		waitFor(t, changed)
		must(t, p.Sync(s))
	}
	submit()
	var control audio.Mixer
	control.Start(p.current.plan)
	// Before the snare enters, changing its design should leave every
	// decaying ride and kick sample exactly where it was.
	block := make([]float32, 1400)
	want := make([]float32, len(block))
	out.Render(block)
	control.Render(want)
	if !s.Compare(Comparison{Family: instrument.Snare, Kit: true, Slot: 3}) {
		t.Fatal("comparison")
	}
	previous := p.current
	submit()
	if p.current.plan.Parts[p.current.place].Sound == previous.plan.Parts[previous.place].Sound {
		t.Fatal("wrong sound")
	}
	out.Render(block)
	control.Render(want)
	if !slices.Equal(block, want) || out.State().Position.Beat != control.Position().Beat {
		t.Fatal("the backing restarted or lost a tail")
	}
}

func TestLatestPreparation(t *testing.T) {
	s := newSession(t)
	// Control completion deterministically by holding the first selection
	// before the preparation worker takes the next one.
	first := make(chan struct{})
	resume := make(chan struct{})
	second := make(chan struct{})
	count := 0
	p := NewPlayback(func() {
		count++
		if count == 1 {
			close(first)
			<-resume
		} else if count == 2 {
			close(second)
		}
	})
	defer p.Close()
	out := playerAt(t, 8000)
	p.Connect(out)
	p.Toggle()
	must(t, p.Sync(s))
	waitFor(t, first)
	for i := range 4000 {
		s.Compare(Comparison{Family: instrument.HiHat, Kit: true, Slot: i % 11})
		must(t, p.Sync(s))
	}
	close(resume)
	waitFor(t, second)
	must(t, p.Sync(s))
	if p.current.key != s.soundKey(8000) || !out.State().Requested || p.current.plan.Parts[0].Hat != s.Heard().Hat {
		t.Fatal("stale prepared selection returned")
	}
	var buf [64]float32
	for range 4 {
		must(t, p.Sync(s))
		out.Render(buf[:])
	}
	if out.State().Position.Beat <= .05 {
		t.Fatal("repeated Play")
	}
}
