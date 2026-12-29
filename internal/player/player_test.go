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

func TestAwaitingBuffer(t *testing.T) {
	var p Player
	s := p.AudibleState()
	if p.Awaiting(s) {
		t.Fatal("idle")
	}
	a, b := plan(), plan()
	b.BPM = 200
	buf := make([]float32, 256)
	check := func(action string) {
		t.Helper()
		if !p.Awaiting(s) {
			t.Fatal("missed", action)
		}
		p.Render(buf)
		if !p.Awaiting(s) {
			t.Fatal("old frame appeared current", action)
		}
		s = p.AudibleState()
		if p.Awaiting(s) {
			t.Fatal("still waiting", action)
		}
	}
	p.Play(a)
	check("Play")
	p.Update(b)
	check("edit")
	p.Stop()
	p.Play(b)
	check("restart with the same plan")
	p.Stop()
	check("Stop")
	p.Preview(a, 1, false)
	if p.Awaiting(s) {
		t.Fatal("a stopped preview does not publish playback positions")
	}
}

func TestTakePeak(t *testing.T) {
	var p Player
	buf := make([]float32, 256)
	a, b := plan(), plan()
	b.Parts[0].Audible = false
	p.Play(a)
	p.Render(buf)
	p.Render(buf)
	if p.State().Peak != 0 || p.TakePeak() != .25 || p.TakePeak() != 0 {
		t.Fatal("lost or repeated a short hit")
	}
	wave := make([]float32, 3*len(buf))
	wave[0], wave[256], wave[512] = .125, -.7, .3
	run := plan()
	run.Parts[0].Sound.Accent.Samples = wave
	p.Play(run)
	for range 3 {
		p.Render(buf)
	}
	if peak := p.TakePeak(); peak != .7 || p.State().Peak != .3 {
		t.Fatal("three unequal hits", peak, p.State().Peak)
	}
	p.Play(a)
	p.Render(buf)
	p.Play(b)
	p.Render(buf)
	if p.TakePeak() != 0 {
		t.Fatal("restart retained the previous hit")
	}
	p.Play(a)
	p.Render(buf)
	p.Stop()
	p.Render(buf)
	if p.TakePeak() != 0 {
		t.Fatal("Stop retained the previous hit")
	}
	p.Play(a)
	if n := testing.AllocsPerRun(100, func() {
		p.Render(buf)
		p.TakePeak()
	}); n != 0 {
		t.Fatal("meter allocated", n)
	}
}

func TestOutputReports(t *testing.T) {
	var p Player
	var buf [256]float32
	a := plan()
	a.Click = audio.Click{On: true, CountBars: 1, BeatsPerBar: 4, Sounds: &[2]synth.Hit{}}
	check := func(want uint64, expected bool) {
		t.Helper()
		if got, active := p.OutputReports(); got != want || active != expected {
			t.Fatalf("got %d reports, waiting %t, want %d and %t", got, active, want, expected)
		}
	}
	check(0, false)
	p.Preview(a, 1, false)
	check(0, true)
	first := p.PrepareChannels(buf[:], 1)
	check(0, true)
	first.Submit(128)
	check(1, false)
	p.Render(buf[:])
	check(1, false)
	if s := p.State(); s.Playing || s.Requested || s.Position != (audio.Position{}) {
		t.Fatal("preview advanced the transport", s)
	}
	p.Preview(a, 1, true)
	p.CancelPreviews(0, true)
	check(1, true)
	quiet := *a
	quiet.Strips[0] = quiet.Strips[0].WithGain(0)
	p.Update(&quiet)
	check(1, false)
	p.Update(a)
	check(1, false)
	p.Play(a)
	check(1, true)
	p.Render(buf[:])
	check(2, true)
	p.Update(a)
	p.Render(nil)
	check(2, true)
	p.Render(buf[:])
	if p.State().Position.CountLeft == 0 {
		t.Fatal("missing count-in")
	}
	check(3, true)
	p.Stop()
	check(3, true)
	p.Render(buf[:])
	check(4, false)
	p.Render(buf[:])
	check(4, false)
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
		for i := range 500 {
			p.Render(buf)
			p.ReportOutput(len(buf), len(buf)+i%128)
		}
		close(done)
	}()
	for i := range 500 {
		p.Update(b)
		for _, s := range []State{p.State(), p.AudibleState()} {
			if s.Playing && s.Position.Beat != s.Position.Lanes[0] {
				t.Fatal("torn report", s)
			}
		}
		if peak := p.TakePeak(); !(peak >= 0 && peak <= 1) {
			t.Fatal("invalid peak", peak)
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
