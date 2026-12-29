package audio

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func TestDeviceClocks(t *testing.T) {
	rates := synth.ReferenceRates()
	for _, rate := range append([]int{1000, 8000, 44117}, rates[:]...) {
		t.Run(fmt.Sprint(rate), func(t *testing.T) {
			a := testPart(1, []float32{.25})
			a.Grid = music.Grid{Steps: 7, Beats: 2, Tuplet: true}
			a.OwnBPM = 173

			p := testPlan(a)
			p.Strips[0] = NewStripAt(1, [3]int{}, rate)
			p.Rate = rate
			p.Master = NewStripAt(1, [3]int{}, rate)
			p.BPM = 120
			clicks := [2]synth.Hit{{Samples: []float32{.5}}, {Samples: []float32{.5}}}
			p.Click = Click{On: true, CountBars: 1, BeatsPerBar: 2, Gain: 1, Sounds: &clicks}
			var m Mixer
			m.Start(&p)
			buf := make([]float32, rate*2)
			for i := 0; i < len(buf); {
				end := min(len(buf), i+1+i%331)
				m.Render(buf[i:end])
				i = end
			}
			if buf[0] != .5 || buf[(rate+1)/2] != .275 {
				t.Fatal("count-in rate")
			}
			seen := 0
			for i, v := range buf[rate:] {
				if v == 0 {
					continue
				}
				want := int(math.Round(60 * 2 * float64(seen*rate) / (173 * 7)))
				if i != want || v != .25 {
					t.Fatalf("step %d at %d instead of %d", seen, i, want)
				}
				seen++
			}
			pos := m.Position()
			if seen != 11 || pos.Beat != 2 || pos.Lanes[0] != 173.0/60 {
				t.Fatal(seen, pos)
			}
			if n := testing.AllocsPerRun(25, func() { m.Start(&p); m.Render(buf[:127]); m.Stop() }); n != 0 {
				t.Fatal("allocated", n)
			}
		})
	}
}

func TestRateTransitions(t *testing.T) {
	for _, rate := range synth.ReferenceRates() {
		frames := rate / 1000 * 3
		a := testPart(1, slices.Repeat([]float32{.25}, rate/10))

		p := testPlan(a)
		p.Strips[0] = NewStripAt(1, [3]int{}, rate)
		p.Rate = rate
		p.Master = p.Strips[0]
		var m Mixer
		m.Start(&p)
		buf := make([]float32, frames+1)
		m.Render(buf[:2])
		q := p
		q.Parts = nil
		m.Update(&q)
		m.Render(buf)
		if buf[0] != .25 || buf[frames-1] != .25/float32(frames) || buf[frames] != 0 {
			t.Fatal(rate, "fade length", buf[frames-1:])
		}
		var strip channel
		strip.snap(p.Strips[0])
		strip.set(NewStripAt(0, [3]int{4, -6, 9}, rate))
		for range rate/200 - 1 {
			if x := strip.tick(.5); !finite(x) || x == 0 {
				t.Fatal(rate, x)
			}
		}
		// Repeated float32 steps can leave a fraction of one step on
		// the final frame. The next one must reach exactly zero.
		if final := strip.tick(.5); final > .00001 || strip.blend != 0 || strip.tick(.5) != 0 {
			t.Fatal(rate, "gain or EQ transition length")
		}
		clicks := synth.ClicksAt(2, rate)
		if len(clicks[0].Samples) != rate/10 {
			t.Fatal(rate, "click length")
		}
	}
}
