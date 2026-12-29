package audio

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func testPart(id uint64, samples []float32) Part {
	h := synth.Hit{Samples: samples}
	return Part{ID: id, Cell: "X", Grid: music.Sixteenth, Sound: &synth.Sound{Ghost: h, Stroke: h, Accent: h},
		Audible: true}
}

const (
	ticksPerBeat = 60 * Rate
	fadeFrames   = 3 * Rate / 1000
)

func testPlan(parts ...Part) Plan {
	p := Plan{Rate: Rate, Master: NewStrip(1, [3]int{}), BPM: 100, Parts: parts}
	for i := range p.Strips {
		p.Strips[i] = p.Master
	}
	return p
}

func TestExactClockAcrossBuffers(t *testing.T) {
	row := testPart(1, []float32{.5})
	row.Grid = music.Grid{Steps: 7, Beats: 2, Tuplet: true}
	p := testPlan(row)
	p.BPM = 191
	var m Mixer
	m.Start(&p)
	buf := make([]float32, Rate*30)
	m.Render(buf)
	n := 0
	for i, x := range buf {
		if x == 0 {
			continue
		}
		want := math.Round(float64(n) * 2 * 60 * Rate / (191 * 7))
		if x != .5 || i != int(want) {
			t.Fatalf("attack %d at %d, want %.0f", n, i, want)
		}
		n++
	}
	if n != 335 {
		t.Fatal(n)
	}
	other := make([]float32, len(buf))
	m.Start(&p)
	for i := 0; i < len(buf); {
		end := min(len(buf), i+1+i%739)
		m.Render(other[i:end])
		i = end
	}
	if !slices.Equal(buf, other) {
		t.Fatal("buffer boundaries changed hits")
	}
}

func TestIndependentClockThroughSwap(t *testing.T) {
	a := testPart(1, []float32{.25})
	b := testPart(2, []float32{.5})
	b.OwnBPM = 120
	p := testPlan(a, b)
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 3600)
	m.Render(buf)
	if buf[0] != .75 {
		t.Fatal("missing initial hit")
	}
	q := testPlan(b, a)
	q.BPM = 200
	m.Update(&q)
	m.Render(buf)
	if buf[1800] != .25 || buf[2400] != .5 || buf[0] != 0 {
		t.Fatal("reorder or tempo reset the clocks")
	}
	if m.Position().Lanes != [music.MaxTracks]float64{.3, .375} {
		t.Fatal(m.Position())
	}
	m.Stop()
	m.Render(buf)
	if slices.Max(buf) != 0 {
		t.Fatal("stop left audio")
	}
}

func TestCountAndEdit(t *testing.T) {
	p := testPlan(testPart(1, []float32{.5}))
	p.BPM = 120
	p.Click = Click{On: true, BeatsPerBar: 2, CountBars: 1, Gain: 1, Sounds: &[2]synth.Hit{{Samples: []float32{.1}}, {Samples: []float32{.2}}}}
	var m Mixer
	m.Start(&p)
	buf := make([]float32, Rate/2)
	m.Render(buf)
	if buf[0] != .1 || m.Position().CountLeft != 1 || m.Position().Lanes[0] != 0 {
		t.Fatal(m.Position())
	}
	q := p
	q.Parts = slices.Clone(p.Parts)
	q.Parts[0].Cell = ".X"
	m.Update(&q)
	m.Render(buf)
	if buf[0] != .2*music.Stroke.Gain() {
		t.Fatal(buf[0])
	}
	m.Render(buf)
	if buf[0] != 0 || buf[6000] != .5 || m.Position().CountLeft != 0 {
		t.Fatal("count length or edit")
	}
	m.Start(&p)
	m.Render(buf[:23])
	q.Click.On = false
	m.Update(&q)
	m.Render(buf)
	if buf[6000] != .5 || m.Position().CountLeft != 0 {
		t.Fatal("metronome disabled")
	}
}

func TestHatPriority(t *testing.T) {
	open, closed := testPart(1, []float32{.3}), testPart(2, []float32{.2})
	open.Hat = instrument.Open
	closed.Hat = instrument.Closed
	for _, order := range [][]Part{{open, closed}, {closed, open}} {
		p := testPlan(order...)
		var m Mixer
		m.Start(&p)
		buf := make([]float32, 1)
		m.Render(buf)
		if buf[0] != .2 {
			t.Fatal("looser hat sounded", buf)
		}
	}
	closed.Audible = false
	p := testPlan(open, closed)
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 1)
	m.Render(buf)
	if buf[0] != .3 {
		t.Fatal("inaudible hat choked the open one")
	}
}

func TestSpanBeforeFrameRounding(t *testing.T) {
	p := testPlan(testPart(1, []float32{.1}))
	// At 100 BPM, the second attack is exactly on frame 7200.
	for _, tc := range []struct {
		span music.Beat
		last float32
	}{
		{music.Beats(1, 4), 0}, {music.Beats(250001, 1000000), .1},
	} {
		plan, _ := p.ForExport(tc.span)
		var m Mixer
		m.Start(&plan)
		buf := make([]float32, 14401)
		m.Render(buf)
		if tc.span.Frames(100, Rate) != 7200 || buf[7200] != tc.last || buf[14400] != 0 {
			t.Fatal(tc.span, buf[7200], buf[14400])
		}
	}
}

// The busy arrangement from Syzygy v2.1.0 with independent step durations
// converted at 290 BPM. The player test covers both the raw fixture and
// this musical interpretation.
func busy() Plan {
	p := testPlan()
	p.BPM = 300
	p.Master = NewStrip(.8, [3]int{6, -4, 8})
	for i := range music.MaxTracks {
		samples := make([]float32, Rate)
		for j := range samples {
			samples[j] = float32((j+7*i)%100)/100 - .5
		}
		row := testPart(uint64(i+1), samples)
		row.Cell = "XxXxXxXx"
		p.Strips[i] = NewStrip(.9, [3]int{3, i - 8, -4})
		if i%2 == 0 {
			row.OwnBPM = 290
		}
		p.Parts = append(p.Parts, row)
	}
	return p
}

func TestNoRenderOrUpdateAllocations(t *testing.T) {
	p := busy()
	q := p
	q.Parts = slices.Clone(p.Parts)
	slices.Reverse(q.Parts)
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 256)
	for range 200 {
		m.Render(buf)
	}
	if m.voices.live != ^uint64(0) {
		t.Fatal("workload failed to fill pool")
	}
	if n := testing.AllocsPerRun(100, func() {
		m.Update(&q)
		m.Render(buf)
		m.Update(&p)
		m.Render(buf)
	}); n != 0 {
		t.Fatal(n)
	}
}

func BenchmarkBusy(b *testing.B) {
	p := busy()
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 256)
	for range 200 {
		m.Render(buf)
	}
	b.ReportAllocs()
	for b.Loop() {
		m.Render(buf)
	}
}

// Timing is for local release builds. Never gate correctness on the
// scheduler of a shared host, a race build or an emulated CPU.
func TestBufferTiming(t *testing.T) {
	if os.Getenv("SYZYGO_MEASURE_BUFFERS") != "1" {
		t.Skip("set SYZYGO_MEASURE_BUFFERS=1 for mixer timing")
	}
	p := busy()
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 256)
	for range 200 {
		m.Render(buf)
	}
	times := make([]time.Duration, 2000)
	deadline := time.Second * time.Duration(len(buf)) / Rate
	missed := 0
	for i := range times {
		at := time.Now()
		m.Render(buf)
		times[i] = time.Since(at)
		if times[i] >= deadline {
			missed++
		}
	}
	if m.voices.live != ^uint64(0) || slices.Max(buf) == 0 {
		t.Fatal("workload no longer fills the voice pool")
	}
	slices.Sort(times)
	t.Logf("256 frames, %d buffers, median %s, p99 %s, worst %s, %d over %s", len(times), times[len(times)/2], times[len(times)*99/100-1], times[len(times)-1], missed, deadline)
}

func TestRejoinMasterAndKeepOtherClocks(t *testing.T) {
	a, b := testPart(1, []float32{.25}), testPart(2, []float32{.125})
	b.OwnBPM = 50
	p := testPlan(a, b)
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 7200)
	m.Render(buf)
	a.OwnBPM = 100
	q := testPlan(a, b)
	m.Update(&q)
	m.Render(buf)
	q2 := q
	q2.BPM = 200
	m.Update(&q2)
	m.Render(buf)
	if pos := m.Position(); pos.Beat != 1 || pos.Lanes[0] != .75 || pos.Lanes[1] != .375 {
		t.Fatal(pos)
	}
	a.OwnBPM = 0
	r := testPlan(a, b)
	r.BPM = 200
	m.Update(&r)
	m.Render(buf)
	if pos := m.Position(); pos.Beat != 1.5 || pos.Lanes[0] != 1.5 || pos.Lanes[1] != .5 {
		t.Fatal(pos)
	}
	if buf[0] != .25 || buf[3600] != .25 {
		t.Fatal("lost boundary when rejoining")
	}
}

func TestOwnTempoAtRoundedBoundary(t *testing.T) {
	// At 139 BPM the second sixteenth falls at frame 5179.856. By
	// frame 5180 the master is just past it, even though a continuing
	// track will play the stroke on this frame.
	for _, tc := range []struct {
		before, after int
		want          float32
	}{
		{139, 0, .125},   // Rejoin the master and leave the old hit behind.
		{0, 139, .375},   // Keep the hit when taking a copy of the master.
		{139, 173, .375}, // Keep the hit through a change in own tempo.
	} {
		a, b := testPart(1, []float32{.25}), testPart(2, []float32{.125})
		a.OwnBPM = tc.before
		p := testPlan(a, b)
		p.BPM = 139
		var m Mixer
		m.Start(&p)
		buf := make([]float32, 5180)
		m.Render(buf)
		a.OwnBPM = tc.after
		q := testPlan(a, b)
		q.BPM = 139
		m.Update(&q)
		m.Render(buf[:1])
		if buf[0] != tc.want {
			t.Errorf("own tempo %d to %d: got %g, want %g", tc.before, tc.after, buf[0], tc.want)
		}
	}
}

func TestFarIntoFastTuplet(t *testing.T) {
	row := testPart(1, []float32{.5})
	row.Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
	row.Cell = "X.X"
	p := testPlan(row)
	p.BPM = 400
	var m Mixer
	m.Start(&p)
	const beats = uint64(1<<32) + 11
	m.ticks = beats * ticksPerBeat
	m.nextBeat = beats
	m.lanes[0].align(row, &p, m.ticks, false)
	buf := make([]float32, 32*225*5)
	for i := 0; i < len(buf); {
		end := min(len(buf), i+1+(i%225))
		m.Render(buf[i:end])
		i = end
	}
	for frame, x := range buf {
		index := beats*32 + uint64(frame/225)
		hit := frame%225 == 0 && index%3 != 1
		if (x == .5) != hit {
			t.Fatalf("frame %d step %d value %v", frame, index, x)
		}
	}
}
