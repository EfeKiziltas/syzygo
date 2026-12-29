//go:build darwin && cgo

package device

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Exercise the queue writer without opening a device. A failed enqueue
// can leave one or two further callbacks from the three primed buffers.
func TestRejectedQueueBuffer(t *testing.T) {
	for _, acceptFirst := range []bool{false, true} {
		p := player.NewMeasured()
		if err := p.Configure(audio.Rate); err != nil {
			t.Fatal(err)
		}
		p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100})
		d := Device{player: p}
		d.format.channels = 2
		var out [512]float32
		if acceptFirst {
			if d.prepareQueue(out[:]) != 256 {
				t.Fatal("wrong number of frames")
			}
			d.pending.Submit(456)
			if s := p.State(); !s.Playing || s.Timing.LatencyFrames != 456 {
				t.Fatal("first buffer never arrived", s)
			}
		}
		last, stats := p.State(), p.Measurements()
		if d.prepareQueue(out[:]) != 256 {
			t.Fatal("failed to fill the queue")
		}
		d.status.Store(-99) // AudioQueueEnqueueBufferWithParameters failed
		if d.Err() == nil || d.prepareQueue(out[:]) != 0 || p.State() != last || p.Measurements() != stats ||
			len(p.MeasuredMix()) != int(stats.Buffers)*256 {
			t.Fatal("reported progress on a failed queue", acceptFirst, p.State(), p.Measurements())
		}
	}
}

// Exercise the actual Core Audio callbacks on build hosts with an output.
// Empty arrangements and the dense edit test both play silence.
func TestCoreAudioClock(t *testing.T) {
	if os.Getenv("SYZYGO_TEST_SILENCE") != "1" {
		t.Skip("set SYZYGO_TEST_SILENCE=1 to open the default output with silence")
	}
	for _, name := range []string{"open", "reopen", "16 tracks", "queue fallback"} {
		t.Run(name, func(t *testing.T) {
			p := player.NewMeasured()
			d, err := openCoreAudio(p, name != "queue fallback")
			if errors.Is(err, ErrNoDevice) {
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
			active := d.Info()
			t.Logf("%+v, primed with %d underruns", active, initial.Timing.Underruns)
			f, err := defaultFormat()
			if err != nil || f.device != d.format.device || f.rate != d.format.rate {
				t.Fatal("output changed during opening", err)
			}
			t.Logf("device buffer while open %d, renderer received %d", f.period, initial.Timing.Frames)
			if active.HasHardwareTiming && active.BufferFrames != int(f.period) {
				t.Fatal("hardware timing used a different period", active.BufferFrames, f.period)
			}
			if initial.Requested || initial.Playing {
				t.Fatal("output started playing")
			}
			var s player.State
			if name == "16 tracks" {
				playSilentEdits(t, p, wait)
			}
			if name == "16 tracks" || name == "queue fallback" {
				s, _ = playSilentTempo(t, p, wait)
			} else {
				p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100, Master: audio.NewStripAt(1, [3]int{}, p.Rate())})
				s = wait("play", func(s player.State) bool { return s.Playing && s.Position.Beat > .8 })
			}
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
				if info.Callbacks.FirstNative < 0 || info.Callbacks.FirstNative > info.Callbacks.FirstEntry ||
					info.Callbacks.FirstEntry <= 0 || info.Callbacks.FirstEntry > info.Callbacks.FirstSilent {
					t.Fatal("first callback entry outside its measured duration")
				}
				cost := info.Callbacks
				if cost.LongestEntry <= 0 || cost.LongestMix <= 0 || cost.LateBeforeMix > cost.LateDuringRender ||
					max(cost.LongestEntry, cost.LongestMix) > cost.Longest || cost.LongestEntry+cost.LongestMix < cost.Longest {
					t.Fatal("inconsistent time before and after the mixer started")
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
