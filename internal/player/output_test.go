package player

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func TestIrregularOutput(t *testing.T) {
	a := plan()
	a.BPM = 399
	a.Parts[0].Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
	a.Parts[0].Sound.Accent.Samples = []float32{.1, .2, .3, .4}
	var mono, multi Player
	mono.Play(a)
	multi.Play(a)
	for _, n := range []int{1, 37, 255, 256, 257, 10003, 3, 11111} {
		for _, channels := range []int{1, 2, 6} {
			out, want := make([]float32, n*channels), make([]float32, n)
			mono.Render(want)
			multi.RenderChannels(out, channels)
			for i, x := range out {
				if x != want[i/channels] {
					t.Fatalf("%d frames, channel %d frame %d", n, i%channels, i/channels)
				}
			}
			if mono.State().Position != multi.State().Position {
				t.Fatal("channel count changed the transport")
			}
		}
	}
	bad := []float32{1, 2, 3}
	multi.RenderChannels(bad, 2)
	if slices.Max(bad) != 0 {
		t.Fatal("incomplete frame not cleared")
	}
	buf := make([]float32, 1024)
	if n := testing.AllocsPerRun(100, func() { multi.RenderChannels(buf, 2); multi.ReportOutput(512, 1024) }); n != 0 {
		t.Fatal("callback allocated", n)
	}
}

func TestBlockingWrite(t *testing.T) {
	p := NewMeasured()
	if err := p.Configure(audio.Rate); err != nil {
		t.Fatal(err)
	}
	a, b := plan(), plan()
	b.BPM = 200
	var out [512]float32
	p.Play(a)
	first := p.PrepareChannels(out[:], 2)
	if out[0] != .25 || out[1] != .25 || len(p.MeasuredMix()) != 0 {
		t.Fatal("first hit missing from the writer's buffer")
	}
	if s := p.State(); !s.Requested || s.Playing || s.Timing.Measured || p.TakePeak() != 0 || p.MeasuringPlayback() {
		t.Fatal("reported before the write finished", s)
	}
	if n, due := p.OutputReports(); n != 0 || !due {
		t.Fatal("premature transport report", n, due)
	}
	// A control can change while the writer is waiting for space.
	p.Update(b)
	first.Submit(96)
	heard := p.AudibleState()
	if heard.Plan != a || !p.Awaiting(heard) || heard.Timing.Frames != 256 ||
		math.Abs(heard.Position.Beat-160.0/28800) > 1e-12 || p.TakePeak() != .25 {
		t.Fatal("first submission", heard)
	}
	next := p.PrepareChannels(out[:], 2)
	if mix := p.MeasuredMix(); len(mix) != 256 || cap(mix) != 256 || mix[0] != .25 || mix[1] != 0 {
		t.Fatal("wanted only the first accepted mono buffer")
	}
	if s := p.AudibleState(); s != heard || p.Measurements().Buffers != 1 {
		t.Fatal("playhead ran ahead of the driver", s)
	}
	p.Stop()
	next.Submit(-1)
	if s := p.State(); s.Requested || !s.Playing || s.Plan != b || s.Timing.Measured || !p.Awaiting(s) {
		t.Fatal("Stop hid the last delivered buffer", s)
	}
	stopped := p.PrepareChannels(out[:], 2)
	if !p.State().Playing || !p.MeasuringPlayback() {
		t.Fatal("reported Stop too early")
	}
	stopped.Submit(0)
	if len(p.MeasuredMix()) != 512 {
		t.Fatal("included Stop or missed the final playing buffer")
	}
	if n, due := p.OutputReports(); n != 3 || due || p.State().Playing || p.MeasuringPlayback() {
		t.Fatal("missing Stop report", n, due)
	}
	if m := p.Measurements(); m.Buffers != 2 || m.Missing != 1 || !m.Signal || m.Longest != 2*time.Millisecond {
		t.Fatal(m)
	}
	p.Play(a)
	if n := testing.AllocsPerRun(100, func() { p.PrepareChannels(out[:], 2).Submit(384) }); n != 0 {
		t.Fatal("blocking output allocated", n)
	}
}

// With every submitted frame still queued, both playheads must stay
// at zero even if a reader samples the middle of a submission.
func TestPositionAndDelayMoveTogether(t *testing.T) {
	var p Player
	p.Play(plan())
	done := make(chan struct{})
	go func() {
		defer close(done)
		var out [32]float32
		for i := 1; i <= 1024; i++ {
			p.PrepareChannels(out[:], 1).Submit(i * len(out))
		}
	}()
	for range 1024 {
		s := p.AudibleState()
		if s.Position.Beat != 0 || s.Position.Lanes[0] != 0 {
			t.Errorf("clock and queue disagree: %+v", s)
			break
		}
	}
	<-done
	if s := p.State(); s.Position.Beat <= 1 || s.Timing.LatencyFrames != 32768 {
		t.Fatal("writer stalled", s)
	}
}

// A stopped device gets silence without changing the first hit or its time.
func TestSilenceBeforePlay(t *testing.T) {
	for _, channels := range []int{1, 2, 6, 256} {
		p := NewMeasured()
		if err := p.Configure(audio.Rate); err != nil {
			t.Fatal(err)
		}
		scratch := make([]float32, channels)
		for i := range scratch {
			scratch[i] = 1
		}
		before := p.State()
		p.RenderChannels(scratch, channels)
		if slices.Min(scratch) != 0 || slices.Max(scratch) != 0 || p.State() != before || p.Measurements() != (OutputStats{}) {
			t.Fatal("silent render affected playback or timing", channels, p.State())
		}
		if reports, due := p.OutputReports(); reports != 0 || due {
			t.Fatal("reported playback before Play")
		}
		var cold Player
		a := plan()
		p.Play(a)
		cold.Play(a)
		got, want := make([]float32, 256*channels), make([]float32, 256*channels)
		p.RenderChannels(got, channels)
		cold.RenderChannels(want, channels)
		if !slices.Equal(got, want) || p.State().Position != cold.State().Position || p.State().Peak == 0 {
			t.Fatal("first hit changed after a stopped render", channels)
		}
	}
}

func TestLatencyAndReorder(t *testing.T) {
	a := plan()
	row := a.Parts[0]
	row.ID = 10
	row.OwnBPM = 200
	a.Parts = append(a.Parts, row)
	var p Player
	if stamp := p.Timing(); stamp.Measured || stamp.Frames != 0 {
		t.Fatal("invented startup delay")
	}
	p.Play(a)
	buf := make([]float32, 14400)
	p.Render(buf)
	p.ReportOutput(256, -1)
	if s := p.State(); s.Timing.Measured || s.Position != p.AudibleState().Position {
		t.Fatal("estimated unavailable latency")
	}
	p.ReportOutput(240, 480)
	p.Underrun()
	stamp := p.Timing()
	if !stamp.Measured || stamp.Buffer() != 5*time.Millisecond || stamp.Latency() != 10*time.Millisecond || stamp.Underruns != 1 {
		t.Fatal(stamp)
	}
	pos := p.AudibleState().Position
	if math.Abs(pos.Beat-29.0/60) > 1e-10 || pos.Lanes[0] != pos.Beat || pos.Lanes[1] != 2*pos.Beat {
		t.Fatal(pos)
	}
	b := *a
	b.Parts = slices.Clone(a.Parts)
	slices.Reverse(b.Parts)
	p.Update(&b)
	if p.State().Plan != a {
		t.Fatal("reported order too soon")
	}
	p.Render(buf[:240])
	if s := p.State(); s.Plan != &b || s.Position.Lanes[0] != 2*s.Position.Lanes[1] {
		t.Fatal("wrong reported order", s)
	}
	p.Stop()
	p.Render(buf[:1])
	if s := p.State(); s.Playing || p.AudibleState().Position != (audio.Position{}) {
		t.Fatal("stale stopped position")
	}
	p.ReportOutput(256, 0)
	if !p.Timing().Measured || p.Timing().Latency() != 0 {
		t.Fatal("a measured zero delay is valid")
	}
}

func TestDelayedCount(t *testing.T) {
	a := plan()
	a.Click = audio.Click{On: true, CountBars: 1, BeatsPerBar: 3, Sounds: &[2]synth.Hit{}}
	var p Player
	p.Play(a)
	p.Render(make([]float32, 28801))
	p.ReportOutput(256, 512)
	s := p.State()
	heard := p.AudibleState().Position
	if s.Position.CountLeft != 2 || heard.CountLeft != 3 || heard.Lanes[0] != 0 {
		t.Fatal(s.Position, heard)
	}
}

func TestCountAcrossQueuedDownbeat(t *testing.T) {
	const beat = 60 * audio.Rate / 100
	a := plan()
	a.Click = audio.Click{On: true, CountBars: 1, BeatsPerBar: 3, Sounds: &[2]synth.Hit{}}
	a.Parts[0].OwnBPM = 200
	var p Player
	p.Play(a)
	buf := make([]float32, 3*beat)
	p.Render(buf[:beat])
	// A count length chosen during playback only applies on the next Play.
	b := *a
	b.Click.CountBars = 2
	p.Update(&b)
	p.Render(buf[:2*beat])
	p.ReportOutput(256, 512)
	check := func(left int, beat float64) {
		t.Helper()
		pos := p.AudibleState().Position
		if pos.CountLeft != left || math.Abs(pos.Beat-beat) > 1e-12 || pos.Lanes[0] != 0 {
			t.Errorf("audible %v, want %d left at %.9f with stationary tracks", pos, left, beat)
		}
	}
	check(1, 3-512.0/beat)
	p.Render(buf[:256])
	check(1, 3-256.0/beat)
	p.ReportOutput(256, 4*beat)
	check(3, 0)
	p.ReportOutput(256, 512)
	p.Render(buf[:256])
	check(0, 0)
	p.Render(buf[:256])
	if pos := p.AudibleState().Position; pos.CountLeft != 0 || math.Abs(pos.Lanes[0]-512.0/beat) > 1e-12 {
		t.Fatal("own tempo did not start with the groove", pos)
	}
	p.Play(&b)
	p.Render(buf[:1])
	check(6, 0)
	noClick := b
	noClick.Click = audio.Click{}
	p.Update(&noClick)
	p.Render(buf[:1])
	check(0, 0)
}

func TestExactAudibleBoundary(t *testing.T) {
	const beat = 60 * audio.Rate / 100
	a := plan()
	var p Player
	out := make([]float32, 4*beat+256)
	p.Play(a)
	p.Render(out)
	p.ReportOutput(256, 256)
	if pos := p.AudibleState().Position; pos.Beat != 4 || pos.Lanes[0] != 4 {
		t.Errorf("missed the bar line: %+v", pos)
	}
	if n := testing.AllocsPerRun(100, func() { _ = p.AudibleState() }); n != 0 {
		t.Fatal("allocated while reading the playhead", n)
	}
	b := *a
	b.Click = audio.Click{On: true, CountBars: 2, BeatsPerBar: 4, Sounds: &[2]synth.Hit{}}
	p.Play(&b)
	p.Render(out)
	if pos := p.AudibleState().Position; pos.Beat != 4 || pos.CountLeft != 4 {
		t.Errorf("missed the second bar of the count-in: %+v", pos)
	}
}

// Compare the projected position with the same renderer just before
// it fills the queued frames. No estimate of the elapsed time is needed.
func TestQueuedFramesAtEveryRate(t *testing.T) {
	for _, rate := range synth.ReferenceRates() {
		a := plan()
		a.Rate, a.BPM = rate, 137
		b := a.Parts[0]
		b.ID, b.OwnBPM = 8, 217
		b.Grid = music.Grid{Steps: 7, Beats: 5, Tuplet: true}
		a.Parts = append(a.Parts, b)
		a.Click = audio.Click{On: true, CountBars: 1, BeatsPerBar: 2, Sounds: &[2]synth.Hit{}}
		var p Player
		if err := p.Configure(rate); err != nil {
			t.Fatal(err)
		}
		p.Play(a)
		var buf [1024]float32
		p.Render(buf[:1])
		for i := 1; i < 500; i++ {
			earlier := p.State().Position
			n := 1 + i*251%len(buf)
			p.Render(buf[:n])
			p.ReportOutput(n, n)
			if got := p.AudibleState().Position; got != earlier {
				t.Fatalf("%d Hz, buffer %d: got %+v, want %+v", rate, i, got, earlier)
			}
		}
	}
}

func TestConfiguredOutput(t *testing.T) {
	var p Player
	for _, rate := range []int{-1, 0, 50, audio.MaxRate + 1} {
		if err := p.Configure(rate); err == nil {
			t.Fatal("accepted rate", rate)
		}
	}
	if err := p.Configure(44100); err != nil {
		t.Fatal(err)
	}
	if p.Configure(48000) == nil || p.Rate() != 44100 {
		t.Fatal("changed a running device's rate")
	}
	a := plan()
	a.Rate = p.Rate()
	a.BPM = 120
	p.Play(a)
	p.Render(make([]float32, 4410))
	p.ReportOutput(441, 882)
	got := p.State()
	if got.Timing.Buffer() != 10*time.Millisecond || got.Timing.Latency() != 20*time.Millisecond || math.Abs(p.AudibleState().Position.Beat-.16) > 1e-10 {
		t.Fatal(got)
	}
}

func TestOutputMeasurements(t *testing.T) {
	p := NewMeasured()
	if err := p.Configure(44100); err != nil {
		t.Fatal(err)
	}
	a := plan()
	a.Rate = p.Rate()
	var out [512]float32
	send := func(queued int) {
		p.RenderChannels(out[:], 2)
		p.ReportOutput(len(out)/2, queued)
	}
	send(-1) // silent priming
	p.Play(a)
	if !p.Measuring() || p.MeasuringPlayback() {
		t.Fatal("measured a pending Play")
	}
	send(0) // the only signal, with a measured zero delay
	send(882)
	send(-1)
	send(441)
	if p.State().Peak != 0 || p.Timing().Latency() != 10*time.Millisecond {
		t.Fatal("wanted a quiet final callback at 10 ms")
	}
	p.Stop()
	if !p.MeasuringPlayback() {
		t.Fatal("lost the final playing buffer")
	}
	send(44100) // outside playback
	if p.MeasuringPlayback() {
		t.Fatal("measured the stopped output")
	}
	if got, want := p.Measurements(), (OutputStats{Buffers: 4, Missing: 1, Longest: 20 * time.Millisecond, Signal: true}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	first := p.MeasuredMix()
	if len(first) != 4*256 || first[0] != .25 {
		t.Fatal("expected to start at Play and end before Stop")
	}
	snapshot := slices.Clone(first)
	p.Play(a)
	if n := testing.AllocsPerRun(1000, func() {
		send(1024)
		send(-1)
	}); n != 0 {
		t.Fatal("allocations during the output check", n)
	}
	if mix := p.MeasuredMix(); len(mix) != 132300 || !slices.Equal(mix[:len(first)], snapshot) {
		t.Fatal("expected at most three seconds, with a stable first buffer")
	}
	// The editor uses a zero Player. It reports current latency only.
	p = new(Player)
	if err := p.Configure(audio.Rate); err != nil {
		t.Fatal(err)
	}
	p.Play(plan())
	send(480)
	if p.Measuring() || p.MeasuringPlayback() || p.MeasuredMix() != nil || p.Timing().Latency() != 10*time.Millisecond || p.Measurements() != (OutputStats{}) {
		t.Fatal("ordinary playback recorded extra measurements")
	}
}
