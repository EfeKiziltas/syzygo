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

// The Core Audio opener renders one private frame on its own thread
// before the device starts. Playback and device timing must start fresh.
func TestStoppedRenderBeforeOpening(t *testing.T) {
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
			t.Fatal("warm-up affected playback or timing", channels, p.State())
		}
		if reports, due := p.TransportReports(); reports != 0 || due {
			t.Fatal("reported a private frame")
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
	if s := p.State(); s.Timing.Measured || s.Position != s.AudiblePosition() {
		t.Fatal("estimated unavailable latency")
	}
	p.ReportOutput(240, 480)
	p.Underrun()
	stamp := p.Timing()
	if !stamp.Measured || stamp.Buffer() != 5*time.Millisecond || stamp.Latency() != 10*time.Millisecond || stamp.Underruns != 1 {
		t.Fatal(stamp)
	}
	pos := p.State().AudiblePosition()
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
	if s := p.State(); s.Playing || s.AudiblePosition() != (audio.Position{}) {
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
	if s.Position.CountLeft != 2 || s.AudiblePosition().CountLeft != 3 || s.AudiblePosition().Lanes[0] != 0 {
		t.Fatal(s.Position, s.AudiblePosition())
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
	if got.Timing.Buffer() != 10*time.Millisecond || got.Timing.Latency() != 20*time.Millisecond || math.Abs(got.AudiblePosition().Beat-.16) > 1e-10 {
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
	p.Play(a)
	if n := testing.AllocsPerRun(1000, func() {
		send(1024)
		send(-1)
	}); n != 0 {
		t.Fatal("allocations during the output check", n)
	}
	// The editor uses a zero Player. It reports current latency only.
	p = new(Player)
	p.Play(plan())
	send(480)
	if p.Measuring() || p.MeasuringPlayback() || p.Timing().Latency() != 10*time.Millisecond || p.Measurements() != (OutputStats{}) {
		t.Fatal("ordinary playback recorded extra measurements")
	}
}
