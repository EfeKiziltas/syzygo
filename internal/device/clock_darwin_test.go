//go:build darwin && cgo

package device

import (
	"errors"
	"os"
	"runtime/cgo"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Exercise the real C thread entry without opening an audio output.
func TestPrepareUnit(t *testing.T) {
	p := player.NewMeasured()
	if err := p.Configure(44100); err != nil {
		t.Fatal(err)
	}
	d := Device{player: p}
	d.token = cgo.NewHandle(&d)
	defer d.token.Delete()
	before := p.State()
	d.format.channels = 2
	d.prepareUnit()
	if d.prepared <= 0 {
		t.Fatal("no preparation on the opening worker")
	}
	if p.State() != before || d.clock.frames != 0 || d.clock.primed.Load() || d.clock.cost.timing() != (CallbackTiming{}) {
		t.Fatal("private render advanced the device or player")
	}
	d.format.channels = 257
	d.prepareUnit()
	if d.prepared != 0 {
		t.Fatal("accepted too many channels")
	}
}

// Exercise the actual Core Audio callbacks on build hosts with an output.
// An empty arrangement has a running clock but cannot produce any sound.
func TestCoreAudioClock(t *testing.T) {
	if os.Getenv("SYZYGO_TEST_SILENCE") != "1" {
		t.Skip("set SYZYGO_TEST_SILENCE=1 to open the default output with silence")
	}
	for _, name := range []string{"open", "reopen", "queue fallback"} {
		t.Run(name, func(t *testing.T) {
			p := player.NewMeasured()
			d, err := openCoreAudio(p, name != "queue fallback")
			if errors.Is(err, errNoDevice) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				d.Close()
				f, err := defaultFormat()
				if err != nil || f.device != d.format.device || f.rate != d.format.rate {
					t.Log("output changed during check", err)
					return
				}
				t.Logf("device buffer before open %d, after close %d", d.format.period, f.period)
				if f.period != d.format.period {
					t.Error("device buffer changed after Close")
				}
			}()
			deadline := time.Now().Add(5 * time.Second)
			wait := func(stage string, done func(player.State) bool) player.State {
				t.Helper()
				for {
					if err := d.Err(); err != nil {
						t.Fatal(stage, err)
					}
					s := p.State()
					if s.Peak != 0 {
						t.Fatal("unexpected output", s.Peak)
					}
					if done(s) {
						return s
					}
					if time.Now().After(deadline) {
						t.Fatal(stage, s)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
			initial := wait("priming", func(s player.State) bool { return s.Timing.Frames > 0 })
			t.Logf("%+v, primed with %d underruns", d.Info(), initial.Timing.Underruns)
			if initial.Requested || initial.Playing {
				t.Fatal("output started playing")
			}
			p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100, Master: audio.NewStripAt(1, [3]int{}, p.Rate())})
			s := wait("play", func(s player.State) bool { return s.Playing && s.Position.Beat > .8 })
			t.Logf("clock %.3f beats, timing %+v, delay %s", s.Position.Beat, s.Timing, s.Timing.Latency())
			p.Stop()
			wait("stop", func(s player.State) bool { return !s.Requested && !s.Playing })
			stats := p.Measurements()
			t.Logf("playback buffers %+v", stats)
			if stats.Buffers == 0 || stats.Signal {
				t.Fatal("expected reports for silent buffers")
			}
			info := d.Info()
			if d.unit != nil {
				t.Logf("timed callbacks %+v", info.Callbacks)
				if info.Callbacks.Buffers != stats.Buffers || info.Callbacks.Longest <= 0 || info.Callbacks.FirstSilent <= 0 {
					t.Fatal("missing direct callback timing")
				}
				if info.Callbacks.FirstEntry <= 0 || info.Callbacks.FirstEntry > info.Callbacks.FirstSilent {
					t.Fatal("first callback entry outside its measured duration")
				}
			} else if info.Callbacks != (CallbackTiming{}) {
				t.Fatal("reported direct callback timing for the queue")
			}
			if changes := info.ClockJumps; len(changes) > 0 {
				t.Logf("sample clock changes %+v", changes)
			}
		})
	}
}
