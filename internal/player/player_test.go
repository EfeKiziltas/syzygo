package player

import (
	"runtime"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func plan() *audio.Plan {
	strip := audio.NewStrip(1, [3]int{})
	return &audio.Plan{Rate: audio.Rate,
		BPM: 100, Master: strip, Strips: [music.MaxTracks]audio.Strip{strip, strip}, Parts: []audio.Part{{
			ID: 7, Cell: "X", Grid: music.Sixteenth, Audible: true,
			Sound: &synth.Sound{Accent: synth.Hit{Samples: []float32{.25}}},
		}},
	}
}

func TestDelivery(t *testing.T) {
	var p Player
	a, b := plan(), plan()
	b.Parts[0].Audible = false
	buf := make([]float32, 256)
	p.Play(a)
	if s := p.State(); !s.Requested || s.Playing {
		t.Fatal(s)
	}
	p.Update(b)
	p.Render(buf)
	if buf[0] != 0 || p.State().Plan != b {
		t.Fatal("the first hit preceded its mute")
	}
	p.Stop()
	p.Play(a)
	p.Render(buf)
	if buf[0] != .25 || p.State().Peak != .25 {
		t.Fatal("lost play")
	}
	p.Update(a)
	p.Render(buf)
	if buf[0] != 0 {
		t.Fatal("edit restarted the clock")
	}
	p.Play(a)
	p.Stop()
	p.Stop()
	p.Update(b)
	p.Render(buf)
	if p.State().Playing || p.State().Requested || buf[0] != 0 {
		t.Fatal("stop lost")
	}
	p.Play(a)
	if n := testing.AllocsPerRun(100, func() { p.Render(buf) }); n != 0 {
		t.Fatal(n)
	}
}

// Retire real buffers on successive edits while collection runs.
// The callback must observe Stop without waiting for any old resources.
func TestStopDuringRetirement(t *testing.T) {
	var p Player
	var out [256]float32
	p.Play(plan())
	p.Render(out[:])
	collected := make(chan struct{})
	go func() {
		defer close(collected)
		for range 3 {
			runtime.GC()
		}
	}()
	for i := range 2048 {
		next := plan()
		next.Parts[0].Sound.Accent.Samples = make([]float32, 1024)
		next.Parts[0].Sound.Accent.Samples[0] = .75
		p.Preview(next, 1, false)
		if i%4 == 0 {
			p.Render(out[:])
		}
	}
	p.Stop()
	p.Update(plan())
	p.Render(out[:])
	<-collected
	if out != [256]float32{} || p.Requested() || p.active != nil || p.status.active.Load() != nil {
		t.Fatal("Stop was blocked by the previous sounds")
	}
}

func TestConcurrentReports(t *testing.T) {
	var p Player
	a, b := plan(), plan()
	b.BPM = 200
	done := make(chan struct{})
	p.Play(a)
	go func() {
		buf := make([]float32, 64)
		for range 500 {
			p.Render(buf)
		}
		close(done)
	}()
	for i := range 500 {
		p.Update(b)
		s := p.State()
		if s.Playing && s.Position.Beat != s.Position.Lanes[0] {
			t.Fatal("torn report", s)
		}
		if i%20 == 0 {
			p.Stop()
			p.Play(a)
		}
	}
	<-done
}

// Hold the consumer back beyond any realistic queue capacity. Only the
// latest complete edit can be observed and Stop needs no free slot.
func TestBurstBeforeFirstReport(t *testing.T) {
	var p Player
	a, b := plan(), plan()
	b.BPM = 240
	b.Strips[0] = audio.NewStrip(.25, [3]int{})
	b.Parts[0].ID = 87
	b.Parts[0].Sound.Accent.Samples = []float32{.5}
	p.Play(a)
	first := p.desired.Load()
	for range 20000 {
		p.Update(a)
		p.Update(b)
	}
	if s := p.State(); !s.Requested || s.Playing || p.desired.Load().generation != first.generation {
		t.Fatal("duplicate play or premature report")
	}
	var buf [256]float32
	p.Render(buf[:])
	if got := p.State(); got.Plan != b || buf[0] != .125 || got.Position.Beat != 256*240.0/(60*audio.Rate) {
		t.Fatal(got, buf[0])
	}
	for range 10000 {
		p.Preview(b, 1, false)
		p.Update(a)
	}
	p.Stop()
	if n := testing.AllocsPerRun(1000, func() { p.Stop(); p.Update(a); p.Update(b) }); n != 0 {
		t.Fatal("Stop needed queue space", n)
	}
	if s := p.State(); s.Requested || !s.Playing || p.desired.Load() != nil {
		t.Fatal("stale playback requested", s)
	}
	p.Render(buf[:])
	if p.State().Playing || buf != [256]float32{} || p.active != nil {
		t.Fatal("first buffer after Stop contained a stale voice")
	}
	p.Play(b)
	p.Render(buf[:])
	if buf[0] != .125 || p.State().Plan != b {
		t.Fatal("obsolete sound returned")
	}
}
