package audio

import (
	"slices"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

// A strip without input still owns its ramp, ringing EQ and the time
// of its next tiny-value flush. Compare with processing every frame.
func TestSilentStrip(t *testing.T) {
	p := testPlan(testPart(1, []float32{.5}))
	p.Strips[0] = NewStrip(.7, [3]int{7, -4, 9})
	var m Mixer
	m.Start(&p)
	want := m.lanes[0].strip
	check := func(n int, pulse float32) {
		t.Helper()
		var out, reference [blockFrames]float32
		if pulse != 0 {
			m.voices.start(voice{samples: []float32{pulse}, gain: 1})
			reference[0] = pulse
		}
		for i, x := range reference[:n] {
			reference[i] = want.tick(x)
		}
		m.mix(out[:n])
		if !slices.Equal(reference[:n], out[:n]) || m.lanes[0].strip != want {
			t.Fatalf("mismatch after %d frames, input %g, gain %g, blend %d", n, pulse, want.gain, want.blend)
		}
	}
	change := func(s Strip) {
		m.lanes[0].strip.set(s)
		want.set(s)
	}
	check(63, 0)
	check(9, .8)
	for range 50 {
		check(97, 0)
	}
	change(p.Strips[0].WithGain(.2))
	check(19, 0)
	change(NewStrip(.3, [3]int{-6, 3, -4}))
	check(79, 0)
	change(NewStrip(.6, [3]int{}))
	check(127, .5)
	for range 5 {
		check(111, 0)
	}
	check(1, .2)
}

func TestFadeIntoQuietStrip(t *testing.T) {
	p := testPlan(testPart(1, []float32{1}))
	p.Strips[0] = NewStrip(.5, [3]int{})
	for _, tail := range []bool{false, true} {
		var m Mixer
		m.Start(&p)
		v := voice{samples: []float32{1}, gain: 1}
		if tail {
			m.voices.tails.add(v, fadeFrames)
		} else {
			m.voices.fading[0] = fade{v, fadeFrames}
		}
		var out [2]float32
		m.mix(out[:])
		if out != [2]float32{.5, 0} {
			t.Fatal(tail, out)
		}
	}
}

func BenchmarkSparse(b *testing.B) {
	p := busy()
	p.BPM = 100
	for i := range p.Parts {
		part := &p.Parts[i]
		part.OwnBPM = 0
		// One short note per bar, spreading the hits across the kit.
		part.Cell = music.Cell(strings.Repeat(".", i) + "X" + strings.Repeat(".", 15-i))
		part.Sound.Accent.Samples = part.Sound.Accent.Samples[:1200]
	}
	var m Mixer
	m.Start(&p)
	var out [256]float32
	for range 200 {
		m.Render(out[:])
	}
	b.ReportAllocs()
	for b.Loop() {
		m.Render(out[:])
	}
}
