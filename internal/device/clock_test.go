package device

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

func TestRenderClock(t *testing.T) {
	var p player.Player
	if err := p.Configure(44100); err != nil {
		t.Fatal(err)
	}
	var c renderClock
	for i, tc := range []struct {
		position   float64
		frames     int
		untilFirst time.Duration
		delay      int
		jumps      uint64
	}{
		{0, 256, 5 * time.Millisecond, 477, 0},
		{256, 128, 10 * time.Millisecond, 569, 0},
		{384, 512, 0, 512, 0},
		{1408, 128, 1, 129, 1},     // one buffer skipped
		{1536, 64, -1, -1, 1},      // missing host time
		{math.NaN(), 64, 1, 65, 1}, // missing sample time
		{2000, 64, time.Minute, -1, 1},
		{2064, 64, 2 * time.Millisecond, 153, 1},
		{0, 256, 0, 256, 2}, // reset
	} {
		c.report(&p, tc.frames, tc.position, tc.untilFirst)
		s := p.Timing()
		if s.Frames != tc.frames || s.Measured != (tc.delay >= 0) || s.LatencyFrames != max(0, tc.delay) || s.Underruns != tc.jumps {
			t.Fatal("buffer", i, s)
		}
	}
	if got := c.changes(); !slices.Equal(got, []ClockJump{
		{AfterFrames: 896, Delta: 512},
		{AfterFrames: 1280, Delta: -2128},
	}) {
		t.Fatal(got)
	}
	var next float64 = 256
	if n := testing.AllocsPerRun(1000, func() {
		c.report(&p, 256, next, 5*time.Millisecond)
		next += 256
	}); n != 0 || p.Timing().Underruns != 2 {
		t.Fatal(n, p.Timing())
	}
}

func TestPrimeAfterInitialClockJump(t *testing.T) {
	var p player.Player
	var c renderClock
	// The hosted Intel device skipped 1,840 frames after the first 256.
	// Two contiguous intervals must follow. A later jump stays visible
	// without parking a running device or concealing the initial gap.
	for i, pos := range []float64{0, 2096, 2352, 2608, 3200} {
		c.report(&p, 256, pos, 5*time.Millisecond)
		if c.primed.Load() != (i >= 3) || p.Requested() != (i > 3) {
			t.Fatal("priming at callback", i, p.Timing())
		}
		if i == 3 {
			p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100})
		}
	}
	if got := c.changes(); !slices.Equal(got, []ClockJump{
		{AfterFrames: 256, Delta: 1840},
		{AfterFrames: 1024, Delta: 336, Requested: true},
	}) || p.Timing().Underruns != 2 {
		t.Fatal(got)
	}
}

func TestClockJumpLimit(t *testing.T) {
	var p player.Player
	var c renderClock
	var before uint64
	p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100})
	if n := testing.AllocsPerRun(1000, func() {
		before = p.Timing().Underruns
		c = renderClock{}
		for i := range 11 {
			c.report(&p, 256, float64(512*i), time.Millisecond)
		}
	}); n != 0 {
		t.Fatal("allocations during clock changes", n)
	}
	got := c.changes()
	if len(got) != 4 || p.Timing().Underruns-before != 10 {
		t.Fatal("lost count or unbounded trace", got, p.Timing())
	}
	for i, event := range got {
		if !event.Requested || event.Delta != 256 || event.AfterFrames != uint64(256*(i+1)) {
			t.Fatal("wrong skipped frames", event)
		}
	}
	got[0].Delta = 1
	if c.changes()[0].Delta != 256 {
		t.Fatal("exposed the live buffer")
	}
}
