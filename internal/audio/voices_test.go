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
		pool := voices{tails: tails{length: fadeFrames}}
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

func TestUnheardPreviewYieldsToWrittenHit(t *testing.T) {
	pool := voices{tails: tails{length: fadeFrames}}
	for i := range maxVoices {
		pool.start(voice{lane: i % music.MaxTracks})
	}
	// With every other slot reserved for a scheduled attack, a new preview
	// is still replaceable and has yet to play anything that could fade.
	pool.active[0].preview = true
	pool.start(voice{lane: 2})
	if pool.active[0].lane != 2 || pool.active[0].preview || pool.fading[0].left != 0 {
		t.Fatal("scheduled hit failed to take the silent preview slot")
	}
	pool.start(voice{lane: 3, preview: true})
	for _, v := range pool.active {
		if v.preview {
			t.Fatal("preview stole a scheduled hit on its first sample")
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

func TestLimiterRounding(t *testing.T) {
	// Syzygy v2.1.0, crates/audio/src/limiter.rs. Rounding the
	// multiplication separately changes the least significant bit.
	for _, tc := range []struct {
		level float32
		want  uint32
	}{
		{.963, 0x3f74afa7}, {.974, 0x3f768191}, {.983, 0x3f77d1f7},
		{.997, 0x3f79911b}, {1.02, 0x3f7bbdd7},
	} {
		if got := math.Float32bits(limit(tc.level)); got != tc.want {
			t.Errorf("limit(%g) = %08x, want %08x", tc.level, got, tc.want)
		}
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
		if want := max(.25, 1-float32(i)/240); abs(got-want) > 1e-5 {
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

func TestFaderReversal(t *testing.T) {
	// Sixteenth steps are exact at this sample rate. Each move should
	// use one step per frame even if it reverses before settling.
	unity := NewStripAt(1, [3]int{}, 3200)
	var c channel
	c.snap(unity)
	c.set(unity.WithGain(.5))
	if c.bypass() || c.tick(1) != 15./16 || c.tick(1) != 14./16 {
		t.Fatal("gain did not decrease at the full-scale rate", c.gain)
	}
	c.set(unity)
	if c.bypass() || c.tick(1) != 15./16 || c.bypass() || c.tick(1) != 1 || !c.bypass() {
		t.Fatal("ramp did not reverse from its current value", c.gain)
	}
	c.set(unity.WithGain(.98))
	if got := c.tick(1); got != .98 {
		t.Fatal("overshot a small change", got)
	}
	if unity.WithGain(2) != unity || unity.WithGain(float32(math.NaN())) != unity ||
		unity.WithGain(-1).gain != 0 {
		t.Fatal("gain outside the playable range")
	}
}

func TestZeroStripReturnsToSilence(t *testing.T) {
	var c channel
	c.snap(NewStripAt(1, [3]int{3, 0, 0}, 48000))
	c.set(Strip{})
	if c.target.smooth < 1 || c.target.step <= 0 {
		t.Fatal("an unset strip would stall rendering")
	}
	for range 241 {
		c.tick(1)
	}
	if c.gain != 0 || !c.flat || c.pending || c.tick(1) != 0 {
		t.Fatal("an unset strip did not settle to silence")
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
		p := testPlan(wash, closer)
		p.Strips[1] = NewStrip(gain, [3]int{})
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

// Preview voices continue ringing during a fader or EQ reset, before
// playback and during a count-in. Both use the same strips as the song.
func TestPreviewBufferSplits(t *testing.T) {
	for _, initial := range []Strip{NewStrip(.9, [3]int{}), NewStrip(1, [3]int{4, 1, -3})} {
		for _, count := range []bool{false, true} {
			p := testPlan()
			for i, x := range []float32{.5, .15, -.6} {
				p.Parts = append(p.Parts, testPart(uint64(i+1), slices.Repeat([]float32{x}, 400)))
			}
			p.Strips[0] = initial
			if count {
				p.Click = clicks(4, 1)
			}
			q := p
			q.Strips[0] = p.Master
			run := func(size int) [300]float32 {
				var m Mixer
				m.Start(&p)
				render := m.RenderPreviews
				if count {
					render = m.Render
				}
				m.Preview(7, false)
				var out [300]float32
				render(out[:1])
				m.Update(&q)
				for chunk := range slices.Chunk(out[1:], size) {
					render(chunk)
				}
				return out
			}
			want, got := run(1), run(300)
			for i, x := range want {
				if got[i] != x {
					t.Errorf("gain %v, count %t, frame %d: block gave %v, want %v", initial.gain, count, i, got[i], x)
					break
				}
			}
		}
	}
}

func TestBusyBufferSplits(t *testing.T) {
	base := busy()
	next := base
	next.Parts = slices.Clone(base.Parts)
	next.Strips[0] = NewStrip(1, [3]int{})
	next.Strips[2] = NewStrip(0, [3]int{})
	next.Parts[4].Sound = base.Parts[2].Sound
	next.BPM = 299
	slices.Reverse(next.Parts)
	slices.Reverse(next.Strips[:len(next.Parts)])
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

func TestSameSourceMovedAndAdded(t *testing.T) {
	a := testPart(1, make([]float32, 40000))
	for i := range a.Sound.Accent.Samples {
		a.Sound.Accent.Samples[i] = float32(i%93-40) / 120
	}
	a.Cell = "Xgx"

	a.OwnBPM = 173
	silence := testPart(2, []float32{0})
	p := testPlan(a, silence)
	q := testPlan(silence, a)
	p.Strips[0] = NewStrip(.4, [3]int{4, -7, 8})
	q.Strips[1] = p.Strips[0]
	var moving, still Mixer
	moving.Start(&p)
	still.Start(&p)
	before := make([]float32, 17933)
	moving.Render(before)
	still.Render(before)
	moving.Update(&q)
	want, out := make([]float32, 22007), make([]float32, 22007)
	still.Render(want)
	moving.Render(out[:7])
	moving.Render(out[7:])
	if !slices.Equal(want, out) || moving.Position().Lanes[1] != still.Position().Lanes[0] {
		t.Fatal("moved track lost filter history, timing or voices")
	}
	var added Mixer
	empty := testPlan()
	added.Start(&empty)
	next := testPart(55, []float32{.5})
	plan := testPlan(next)
	plan.Strips[0] = NewStrip(.25, [3]int{})
	added.Update(&plan)
	added.Render(out[:1])
	if out[0] != .125 {
		t.Fatal("new track faded in from wrong level", out[0])
	}
}

func TestFadeAcrossMoveMuteAndStop(t *testing.T) {
	a := testPart(1, slices.Repeat([]float32{.5}, 10000))

	b := testPart(2, []float32{0})
	p := testPlan(a, b)
	replacement := testPart(1, []float32{.1})
	p.Strips[0] = NewStrip(.5, [3]int{})
	changed := testPlan(replacement, b)
	changed.Strips[0] = p.Strips[0]
	replacement.Audible = false
	moved := testPlan(b, replacement)
	moved.Strips[1] = NewStrip(0, [3]int{})
	run := func(single bool) []float32 {
		var m Mixer
		var start [7]float32
		m.Start(&p)
		m.Render(start[:])
		m.Update(&changed)
		out := make([]float32, 200)
		m.Render(out[:20])
		m.Update(&moved)
		if single {
			for i := 20; i < len(out); i++ {
				m.Render(out[i : i+1])
			}
		} else {
			m.Render(out[20:])
		}
		m.Stop()
		m.Render(start[:])
		if slices.Max(start[:]) != 0 {
			t.Fatal("old track audible after Stop")
		}
		return out
	}
	a1, a2 := run(false), run(true)
	if !slices.Equal(a1, a2) || a1[0] != .25 || a1[70] <= 0 || a1[144] != 0 {
		t.Fatal("fade skipped strip, lost move or extended beyond three milliseconds")
	}
}
