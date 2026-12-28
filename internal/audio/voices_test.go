package audio

import (
	"math"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestStealFromBusiestTrack(t *testing.T) {
	for _, tc := range []struct{ first, want int }{{33, 32}, {32, 63}} {
		var pool voices
		for i := range maxVoices {
			lane := 0
			if i >= tc.first {
				lane = 1
			}
			pool.start(voice{lane: lane, pos: i + 1})
			if pool.active[i].pos != i+1 || pool.fading[0].left != 0 {
				t.Fatal("did not take a free slot first")
			}
		}
		pool.start(voice{lane: 2})
		if pool.active[tc.want].lane != 2 || pool.fading[0].pos != tc.want+1 || pool.fading[0].left != 144 {
			t.Fatalf("expected to steal voice %d", tc.want)
		}
		pool.start(voice{lane: 3})
		if pool.active[tc.want].lane != 2 {
			t.Fatal("attack was stolen on its first frame")
		}
	}
}

func TestMixHeadroom(t *testing.T) {
	a := testPart(1, []float32{.75})
	b := testPart(2, []float32{.75})
	p := testPlan(a, b)
	p.Master = NewStrip(.5, [3]int{})
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 1)
	m.Render(buf)
	if buf[0] != .75 {
		t.Fatal("tracks were clipped before the master", buf[0])
	}
	for _, x := range []float32{-.9, -.3, 0, .7, .9} {
		if limit(x) != x {
			t.Fatalf("limited %v below threshold", x)
		}
	}
	prev := float32(.9)
	for i := 1; i < 200; i++ {
		x := .9 + float32(i)/100
		y := limit(x)
		if !(y >= prev && y <= 1 && y < x && limit(-x) == -y) {
			t.Fatalf("non-monotone, clipped or asymmetric limiter at %v", x)
		}
		prev = y
	}
}

func TestStripTransitions(t *testing.T) {
	var c channel
	flat := NewStrip(1, [3]int{})
	c.snap(flat)
	if !c.bypass() || c.tick(.6) != .6 {
		t.Fatal("flat channel changed signal")
	}
	c.set(NewStrip(.25, [3]int{}))
	for i := 1; i <= 240; i++ {
		got := c.tick(1)
		if want := 1 - .75*float32(i)/240; abs(got-want) > 1e-5 {
			t.Fatal("abrupt gain change", i, got, want)
		}
	}
	c.set(NewStrip(.25, [3]int{12, 6, -3}))
	if abs(c.tick(1)-.25) > 1e-6 {
		t.Fatal("first sample changed EQ abruptly")
	}
	c.set(flat)
	for range 500 {
		if !finite(c.tick(.3)) {
			t.Fatal("nonfinite signal during EQ change")
		}
	}
	if !c.bypass() || c.tick(.1) != .1 {
		t.Fatal("EQ reset did not settle to flat")
	}
	c.snap(NewStrip(1, [3]int{9, 9, 9}))
	if !finite(c.tick(float32(math.Inf(1)))) || !finite(c.tick(1)) {
		t.Fatal("nonfinite sample corrupted filters")
	}
}

func TestReplacedTail(t *testing.T) {
	samples := make([]float32, 500)
	for i := range samples {
		samples[i] = .5
	}
	p := testPlan(testPart(1, samples))
	q := testPlan(testPart(1, []float32{.9}))
	var m Mixer
	m.Start(&p)
	var first [1]float32
	m.Render(first[:])
	m.Update(&q)
	out := make([]float32, 160)
	m.Render(out[:33])
	// A second swap removes the row. Its already fading samples survive.
	empty := testPlan()
	m.Update(&empty)
	m.Render(out[33:73])
	m.Render(out[73:])
	for i, v := range out {
		if want := float32(max(0, 144-i)) / 144 * .5; v != want {
			t.Fatalf("fade at frame %d was %v, want %v", i, v, want)
		}
	}
}

func TestChokeUsesHeardStrikesOnly(t *testing.T) {
	samples := make([]float32, 1000)
	for i := range samples {
		samples[i] = .5
	}
	wash := testPart(1, samples)
	wash.Hat = instrument.Open
	wash.Cell = "X..."
	closer := testPart(2, []float32{.1})
	closer.Hat = instrument.Closed
	closer.Cell = ".X.."
	wash.Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
	closer.Grid = wash.Grid
	for _, gain := range []float32{0, 1} {
		closer.Strip = NewStrip(gain, [3]int{})
		p := testPlan(wash, closer)
		p.BPM = 400
		var m Mixer
		m.Start(&p)
		buf := make([]float32, 450)
		m.Render(buf[:225])
		m.Render(buf[225:])
		if buf[224] != .5 {
			t.Fatal("early choke")
		}
		if gain == 0 {
			if buf[400] != .5 {
				t.Fatal("zero gain pedal choked the open hat")
			}
		} else if buf[225] != .6 || buf[297] != .25 || buf[369] != 0 {
			t.Fatal("choke is not a three ms fade", buf[225], buf[297], buf[369])
		}
	}
}

func TestBusyBufferSplits(t *testing.T) {
	base := busy()
	next := base
	next.Parts = slices.Clone(base.Parts)
	next.Parts[0].Strip = NewStrip(1, [3]int{})
	next.Parts[2].Strip = NewStrip(0, [3]int{})
	next.Parts[4].Sound = base.Parts[2].Sound
	next.BPM = 299
	slices.Reverse(next.Parts)
	render := func(single bool) []float32 {
		var m Mixer
		m.Start(&base)
		m.Render(make([]float32, 40017))
		m.Update(&next)
		buf := make([]float32, 10000)
		if single {
			for i := range buf {
				m.Render(buf[i : i+1])
			}
		} else {
			m.Render(buf)
		}
		return buf
	}
	a, b := render(true), render(false)
	for i, x := range a {
		if x != b[i] {
			t.Fatalf("render split changed frame %d by %.9g", i, x-b[i])
		}
	}
}
