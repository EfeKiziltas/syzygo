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

func TestCoreAudioRoute(t *testing.T) {
	var d Device
	d.format.device = 1
	d.format.rate = 48000
	d.format.channels = 2
	d.format.period = 512
	d.format.hasSource = 1
	d.format.source = 4
	current := d.format
	current.period = 256
	if !d.sameRoute(current) {
		t.Fatal("buffer negotiation changed the route")
	}
	current.source = 5
	if d.sameRoute(current) {
		t.Fatal("missed a new output on the same device")
	}
	current.hasSource = 0
	if !d.sameRoute(current) {
		t.Fatal("a missing optional source interrupted playback")
	}
	current.channels = 6
	if d.sameRoute(current) {
		t.Fatal("missed a change from stereo to six channels")
	}
	current = d.format
	current.rate = 44100
	if d.sameRoute(current) {
		t.Fatal("missed a rate change")
	}
	current = d.format
	current.device = 2
	if d.sameRoute(current) {
		t.Fatal("missed a new device with the same format")
	}
}

// A format failure can be followed by a well-formed buffer before the
// control worker closes the unit. It must not restart the player's clock.
func TestFailedOutputUnit(t *testing.T) {
	p := new(player.Player)
	if err := p.Configure(audio.Rate); err != nil {
		t.Fatal(err)
	}
	p.Play(&audio.Plan{Rate: p.Rate(), BPM: 100})
	d := Device{player: p}
	d.format.channels = 2
	var out [512]float32
	if d.renderUnit(out[:], 2, 0, time.Millisecond, 0, 0) == 0 || !p.State().Playing {
		t.Fatal("missing initial buffer")
	}
	last := p.State()
	for _, channels := range []int{1, 2} {
		for i := range out {
			out[i] = 1
		}
		if d.renderUnit(out[:], channels, 256, time.Millisecond, 0, 0) != 0 ||
			out != [512]float32{} || p.State() != last || d.clock.frames != 256 {
			t.Fatal("accepted a buffer after a format error", channels, p.State())
		}
		d.status.Store(-99) // The native callback reports the failure.
	}
}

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
			d.submitQueue(456, false)
			if s := p.State(); !s.Playing || s.Timing.LatencyFrames != 456 {
				t.Fatal("first buffer never arrived", s)
			}
		}
		last, stats := p.State(), p.Measurements()
		if d.prepareQueue(out[:]) != 256 {
			t.Fatal("failed to fill the queue")
		}
		d.status.Store(-99)
		// If the running-state listener reported the failure first, even
		// a delayed timing report cannot advance the output.
		d.submitQueue(456, true)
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
				if err != nil || !d.sameRoute(f) {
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
			if err != nil || !d.sameRoute(f) || int(f.channels) != active.Channels {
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
