package ui

import (
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func TestMeterBetweenFrames(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	s.WantPlay = true
	strip := audio.NewStrip(1, [3]int{})
	plan := &audio.Plan{
		Rate: audio.Rate, BPM: 100, Master: strip, Strips: [music.MaxTracks]audio.Strip{strip},
		Parts: []audio.Part{{
			ID: 1, Cell: "X...", Grid: music.Sixteenth, Audible: true,
			Sound: &synth.Sound{Accent: synth.Hit{Samples: []float32{.5}}},
		}},
	}
	p := s.Player
	p.Play(plan)
	buf := make([]float32, 256)
	// Three buffers arrive between two frames. Only the first has a hit.
	for range 3 {
		p.Render(buf)
	}
	w.frame()
	if w.state.Peak != 0 || w.peak != .5 {
		t.Errorf("last buffer %v, meter %v", w.state.Peak, w.peak)
	}
	p.Play(plan)
	p.Render(buf)
	w.frame()
	if w.peak != .5 {
		t.Fatal("missed direct reading", w.peak)
	}
	p.Render(buf)
	w.now = w.now.Add(70*time.Millisecond - time.Second/60)
	w.frame()
	if w.peak != .25 {
		t.Error("half-life depends on the number of frames", w.peak)
	}
	w.now = w.now.Add(time.Second)
	w.frame()
	if w.peak != 0 {
		t.Error("one segment stayed lit in silence", w.peak)
	}
}
