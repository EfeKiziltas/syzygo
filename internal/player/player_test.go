package player

import (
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
