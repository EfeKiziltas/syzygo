package player

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func TestPreviewTransport(t *testing.T) {
	a := plan()
	a.Click = audio.Click{On: true, CountBars: 1, BeatsPerBar: 2, Gain: .5, Sounds: &[2]synth.Hit{{Samples: []float32{.25, .25, .25}}, {Samples: []float32{.1}}}}
	buf := make([]float32, 4)
	var p Player
	p.Preview(a, 1, false)
	if p.State().Requested {
		t.Fatal("preview requested playback")
	}
	p.Render(buf)
	if !slices.Equal(buf, []float32{.25, 0, 0, 0}) || p.State().Playing || p.State().Position.Beat != 0 {
		t.Fatal("preview advanced transport", buf)
	}
	p.Update(a)
	p.Render(buf)
	if !slices.Equal(buf, []float32{0, 0, 0, 0}) {
		t.Fatal("replayed a preview", buf)
	}
	p.Preview(a, 0, true)
	p.Render(buf[:1])
	if buf[0] != .125 {
		t.Fatal("missing click preview")
	}
	p.Update(a)
	p.Render(buf)
	if !slices.Equal(buf, []float32{.125, .125, 0, 0}) {
		t.Fatal("click was cut off", buf)
	}
	p.Preview(a, 1, true)
	p.Play(a)
	p.Render(buf)
	if buf[0] != .125 || p.State().Position.CountLeft != 2 || p.State().Position.Lanes[0] != 0 {
		t.Fatal("pending preview doubled count", buf)
	}
	p.Stop()
	p.Preview(a, 1, true)
	p.Stop()
	p.Render(buf)
	if !slices.Equal(buf, []float32{0, 0, 0, 0}) {
		t.Fatal("Stop leaked preview")
	}
	a = plan()
	p.Preview(a, 1, false)
	p.Play(a)
	p.Render(buf)
	if buf[0] != .25 {
		t.Fatal("doubled first hit", buf)
	}
	p.Preview(a, 1, false)
	p.Render(buf)
	if buf[0] != .25 || !p.State().Playing || p.State().Position.Beat <= 0 {
		t.Fatal("Listen during playback", buf)
	}
}

func TestPreviewFollowsTrack(t *testing.T) {
	a, b := plan(), plan()
	b.Parts[0].ID = 9
	b.Parts[0].Sound.Accent.Samples[0] = .5
	a.Parts = append(a.Parts, b.Parts[0])
	var p Player
	p.Preview(a, 1, false)
	p.Preview(a, 2, false)
	p.Preview(a, 2, false)
	moved := *a
	moved.Parts = slices.Clone(a.Parts)
	slices.Reverse(moved.Parts)
	moved.Parts[1].Audible = false
	p.Update(&moved)
	var buf [4]float32
	p.Render(buf[:])
	if buf[0] != .5 {
		t.Fatal("expected only surviving track once", buf)
	}
	p.Preview(&moved, 1, false)
	p.Update(plan())
	p.Render(buf[:])
	if buf[0] != 0 {
		t.Fatal("preview reached a new track")
	}
	old := plan()
	p.Preview(old, 1, false)
	p.Update(plan())
	p.Render(buf[:])
	if buf[0] != 0 {
		t.Fatal("preview reached obsolete sound")
	}
	p.Preview(old, 1, false)
	if n := testing.AllocsPerRun(100, func() { p.Render(buf[:]) }); n != 0 {
		t.Fatal(n)
	}
}

func TestChangedHatDoesNotChoke(t *testing.T) {
	a := plan()
	wash := a.Parts[0]
	wash.Hat = instrument.Open
	wash.Sound.Accent.Samples = slices.Repeat([]float32{.25}, 1000)
	pedal := wash
	pedal.ID = 11
	pedal.Cell = "."
	pedal.Hat = instrument.Closed
	a.Parts = []audio.Part{wash, pedal}
	for _, cancel := range []bool{false, true} {
		var p Player
		p.Play(a)
		var buf [400]float32
		p.Render(buf[:23])
		p.Preview(a, 2, false)
		if cancel {
			next := *a
			next.Parts = slices.Clone(a.Parts)
			next.Parts[1].Hat = instrument.HalfOpen
			p.Update(&next)
		}
		p.Render(buf[:])
		if cancel && (buf[0] != .25 || buf[399] != .25) {
			t.Fatal("the old preview fired under a different technique", buf[0], buf[399])
		}
		if !cancel && (buf[0] != .5 || buf[399] != .25) {
			t.Fatal("the intended preview did not close the open wash")
		}
	}
}

func TestZeroVolumeCancelsUnheardAccent(t *testing.T) {
	a := plan()
	second := a.Parts[0]
	second.ID++
	second.Sound = &synth.Sound{Accent: synth.Hit{Samples: []float32{.5}}}
	a.Parts = append(a.Parts, second)
	for _, moved := range []bool{false, true} {
		quiet := *a
		if moved {
			quiet.Parts = []audio.Part{second, a.Parts[0]}
			quiet.Strips[1] = quiet.Strips[1].WithGain(0)
		} else {
			quiet.Strips[0] = quiet.Strips[0].WithGain(0)
		}
		for _, atZero := range []bool{false, true} {
			var p Player
			if atZero {
				p.Preview(&quiet, 3, false)
			} else {
				p.Preview(a, 3, false)
				p.Update(&quiet)
			}
			// Restore the level and order before the first callback. Only
			// the unrelated request on the second track should survive.
			p.Update(a)
			var out [4]float32
			p.Render(out[:])
			if out[0] != .5 {
				t.Errorf("moved=%t requested at zero=%t: heard %v, want .5", moved, atZero, out[0])
			}
			p.Preview(a, 1, false)
			p.Render(out[:])
			if out[0] != .25 {
				t.Fatal("fresh Listen after raising the fader was lost", out)
			}
		}
	}
}

func TestSilentEditBeforeListen(t *testing.T) {
	for _, master := range []bool{false, true} {
		a := plan()
		b := *a
		if master {
			b.Master = b.Master.WithGain(.25)
		} else {
			b.Strips[0] = b.Strips[0].WithGain(.25)
		}
		var p Player
		p.Preview(a, 1, false)
		var buf [256]float32
		for range 100 {
			p.Render(buf[:])
		}
		if buf != [256]float32{} {
			t.Fatal("first audition did not finish")
		}
		p.Update(&b)
		for range 4 {
			p.Render(buf[:])
		}
		p.Preview(&b, 1, false)
		p.Render(buf[:])
		if buf[0] != .0625 {
			t.Errorf("master %t, second Listen started at %g, want .0625", master, buf[0])
		}
	}
}

func TestEQSettlesBetweenAuditions(t *testing.T) {
	a := plan()
	a.Parts[0].Sound.Accent.Samples = slices.Repeat([]float32{.25, -.25}, 64)
	b, c := *a, *a
	b.Strips[0] = audio.NewStrip(1, [3]int{7, -4, 9})
	b.Master = audio.NewStrip(.7, [3]int{-6, 5, -2})
	c.Strips[0] = audio.NewStrip(.8, [3]int{-4, 9, 1})
	c.Master = audio.NewStrip(.5, [3]int{3, 5, 0})
	var p, fresh Player
	var got, want [256]float32
	p.Preview(a, 1, false)
	for range 100 {
		p.Render(got[:])
	}
	p.Update(&b)
	p.Render(got[:17])
	p.Update(&c)
	for range 3 {
		p.Render(got[:])
	}
	p.Preview(&c, 1, false)
	fresh.Preview(&c, 1, false)
	p.Render(got[:])
	fresh.Render(want[:])
	if got != want || got == [256]float32{} {
		t.Fatal("an earlier EQ setting was still audible", got[:4], want[:4])
	}
}
