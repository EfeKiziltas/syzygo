package audio

import (
	"math/bits"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestHatPairsAndOrder(t *testing.T) {
	a, b := testPart(1, []float32{.125}), testPart(2, []float32{.25})
	for _, x := range []instrument.Hat{instrument.Closed, instrument.Splash, instrument.HalfOpen, instrument.Open} {
		for _, y := range []instrument.Hat{instrument.Closed, instrument.Splash, instrument.HalfOpen, instrument.Open} {
			a.Hat, b.Hat = x, y
			for _, order := range [][]Part{{a, b}, {b, a}} {
				p := testPlan(order...)
				var m Mixer
				m.Start(&p)
				buf := [1]float32{}
				m.Render(buf[:])
				var want float32
				if x <= y {
					want += .125
				}
				if y <= x {
					want += .25
				}
				if buf[0] != want {
					t.Fatal(x, y, order[0].ID, buf[0], want)
				}
			}
		}
	}
}

func TestSplashAndSilentCloses(t *testing.T) {
	a := testPart(1, slices.Repeat([]float32{.5}, 10000))
	a.Hat = instrument.Splash
	a.Cell = "X..."
	b := testPart(2, []float32{.1})
	b.Cell = ".X"
	b.Hat = instrument.HalfOpen
	for _, audible := range []bool{false, true} {
		b.Audible = audible
		p := testPlan(a, b)
		p.Strips[0] = NewStrip(.5, [3]int{})
		var m Mixer
		m.Start(&p)
		buf := make([]float32, 7600)
		m.Render(buf[:7200])
		if buf[7199] != .25 {
			t.Fatal("splash did not ring open")
		}
		m.Render(buf[7200:])
		if !audible && buf[7500] != .25 {
			t.Fatal("excluded half-open hit choked the splash")
		}
		if audible && (buf[7200] != .35 || buf[7272] != .125 || buf[7344] != 0) {
			t.Fatal("closure skipped splash or source strip", buf[7200], buf[7272], buf[7344])
		}
	}
}

func TestScheduledCloseUnderPressure(t *testing.T) {
	p := testPlan()
	for i := range music.MaxTracks {
		part := testPart(uint64(i+1), slices.Repeat([]float32{.01}, 1024))
		part.Cell = "."
		p.Parts = append(p.Parts, part)
	}
	p.Parts[0].Cell = "X."
	p.Parts[0].Hat = instrument.Closed
	p.Parts[1].Hat = instrument.Open
	var m Mixer
	m.Start(&p)
	for i := range maxVoices {
		// Preserve the quiet, unrelated sustained voice on lane 2.
		lane := 3
		if i == 0 {
			lane = 2
		}
		m.voices.start(voice{lane: lane, pos: i + 1, samples: p.Parts[lane].Sound.Accent.Samples, gain: .05})
	}
	m.Preview(0xffff, false)
	var buf [128]float32
	m.Render(buf[:1])
	if bits.OnesCount64(m.voices.live) != 64 || m.voices.active[0].gain != .05 {
		t.Fatal("tail stolen from quiet track")
	}
	fresh := 0
	for _, v := range m.voices.active {
		if v.pos == 1 {
			fresh |= 1 << v.lane
		}
	}
	if fresh != 0xfffd {
		t.Fatalf("missing scheduled close or surviving looser preview: %016b", fresh)
	}
	if n := testing.AllocsPerRun(100, func() { m.Preview(0xffff, false); m.Render(buf[:]) }); n != 0 {
		t.Fatal("preview pressure allocated", n)
	}
}

func TestMutedClock(t *testing.T) {
	row := testPart(1, []float32{.25})
	row.Cell = "X.gx"
	p := testPlan(row)
	p.Strips[0] = NewStrip(0, [3]int{})
	var m Mixer
	m.Start(&p)
	buf := make([]float32, 14400)
	m.Render(buf[:7300])
	if slices.Max(buf) != 0 || m.voices.live != 0 || m.lanes[0].contacts[2] != 0 {
		t.Fatal("silent lane started voices")
	}
	q := testPlan(row)
	q.Strips[0] = NewStrip(1, [3]int{})
	m.Update(&q)
	m.Render(buf)
	if buf[7100] != .25*music.Ghost.Gain() || buf[14300] != .25*music.Stroke.Gain() {
		t.Fatal("unmute restarted clock")
	}
}
