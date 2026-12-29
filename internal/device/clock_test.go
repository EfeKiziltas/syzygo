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
	var out [512]float32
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
		c.report(&p, p.PrepareChannels(out[:tc.frames], 1), tc.position, tc.untilFirst)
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
		c.report(&p, p.PrepareChannels(out[:], 2), next, 5*time.Millisecond)
		next += 256
	}); n != 0 || p.Timing().Underruns != 2 {
		t.Fatal(n, p.Timing())
	}
}

func TestAudibleUnitClock(t *testing.T) {
	p := player.NewMeasured()
	p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100})
	var c renderClock
	var out [512]float32
	for i := range 12 {
		before := p.State()
		buffer := p.PrepareChannels(out[:], 2)
		if p.State() != before {
			t.Fatal("new clock exposed with old delay")
		}
		// At 48 kHz, alternate between 0 and 48 frames until the
		// first sample in this buffer. The buffer itself adds 256.
		c.report(p, buffer, float64(i*256), time.Duration(i%2)*time.Millisecond)
		s := p.AudibleState()
		want := float64(i*256-i%2*48) / 28800
		if !s.Playing || s.Timing.LatencyFrames != 256+i%2*48 || s.Position.Beat != want {
			t.Fatalf("buffer %d: %+v, want beat %v", i, s, want)
		}
	}
	if stats := p.Measurements(); stats.Buffers != 12 || stats.Missing != 0 || stats.Signal {
		t.Fatal(stats)
	}
}

func TestPrimeAfterInitialClockJump(t *testing.T) {
	var p player.Player
	var c renderClock
	var out [512]float32
	// The hosted Intel device skipped 1,840 frames after the first 256.
	// Two contiguous intervals must follow. A later jump stays visible
	// without parking a running device or concealing the initial gap.
	for i, pos := range []float64{0, 2096, 2352, 2608, 3200} {
		c.report(&p, p.PrepareChannels(out[:], 2), pos, 5*time.Millisecond)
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
	var out [512]float32
	var before uint64
	p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100})
	if n := testing.AllocsPerRun(1000, func() {
		before = p.Timing().Underruns
		c = renderClock{}
		for i := range 11 {
			c.report(&p, p.PrepareChannels(out[:], 2), float64(512*i), time.Millisecond)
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

func TestCallbackTiming(t *testing.T) {
	const period = 5 * time.Millisecond
	var meter callbackMeter
	meter.record(true, renderCost{native: 4 * time.Millisecond, entry: 10 * time.Millisecond, total: 11 * time.Millisecond}, period, -time.Nanosecond)
	record := func(entry, total, lead time.Duration) {
		meter.record(false, renderCost{entry: entry, total: total}, period, lead)
	}
	// The driver may provide more or less than a full period's notice.
	record(time.Millisecond, 2*time.Millisecond, noHostTime)
	record(time.Millisecond, time.Millisecond, -time.Nanosecond)
	record(time.Millisecond, period, period)
	record(time.Millisecond, period+1, period+2)
	record(time.Millisecond/2, time.Millisecond, time.Millisecond-1)
	record(7*time.Millisecond, 2*period, period)
	want := CallbackTiming{
		FirstNative: 4 * time.Millisecond, FirstEntry: 10 * time.Millisecond, FirstSilent: 11 * time.Millisecond,
		Buffers: 6, OverPeriod: 2,
		Longest: 2 * period, LongestEntry: 7 * time.Millisecond, LongestMix: 4*time.Millisecond + 1,
		LateAtEntry: 1, LateDuringRender: 2, LateBeforeMix: 1,
	}
	if got := meter.timing(); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if n := testing.AllocsPerRun(1000, func() {
		record(period+1, period+1, period)
		record(0, period, -time.Millisecond)
	}); n != 0 {
		t.Fatal("allocations on delayed buffers", n)
	}
}

func TestReadCallbackTimingDuringPlayback(t *testing.T) {
	var meter callbackMeter
	done := make(chan struct{})
	go func() {
		defer close(done)
		for n := time.Duration(1); n <= 5000; n++ {
			meter.record(false, renderCost{entry: n / 2, total: n}, 100, 200)
		}
	}()
	for i := 0; i < 5000; i++ {
		got := meter.timing()
		if got.Buffers > 5000 || got.Longest > 5000 || got.LateAtEntry != 0 {
			t.Fatal(got)
		}
	}
	<-done
	if got := meter.timing(); got.Buffers != 5000 || got.OverPeriod != 4900 ||
		got.LateDuringRender != 4800 || got.LateBeforeMix != 4599 ||
		got.Longest != 5000 || got.LongestEntry != 2500 || got.LongestMix != 2500 {
		t.Fatal(got)
	}
}
