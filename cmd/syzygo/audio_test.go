package main

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func TestAudioPattern(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.ThreeLimbs(kit)
	if len(p.Tracks) != 3 || p.BPM != 100 || p.Master.Gain() != 1 {
		t.Fatal(p)
	}
	for i, part := range p.Tracks {
		if part.Sound.Stroke != []string{"kick", "hat_pedal", "ride_bell"}[i] ||
			part.Cell != []music.Cell{"X...", "X..", "X.xx."}[i] || part.Grid != music.Sixteenth ||
			part.Gain() != 1 || part.Recording() != "" || !p.Audible(i) {
			t.Fatal("wrong smoke pattern", i, part)
		}
	}
}

// Syzygy v2.1.0 rendered its smoke arrangement for three seconds in
// 256-frame buffers. Check the live float32 samples before any conversion
// to WAV, with changing callback lengths and interleaved output channels.
func TestAudioCheckSamples(t *testing.T) {
	if testing.Short() {
		t.Skip("six-rate smoke comparison")
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ rate, channels int }{
		{44100, 2}, {48000, 2}, {88200, 1}, {96000, 6}, {176400, 1}, {192000, 2},
	} {
		t.Run(fmt.Sprint(tc.rate), func(t *testing.T) {
			p := player.NewMeasured()
			if err := p.Configure(tc.rate); err != nil {
				t.Fatal(err)
			}
			plan := app.NewLibrary(tc.rate).Prepare(document.ThreeLimbs(kit), app.DefaultPractice())
			p.Play(plan)
			sizes := [...]int{256, 1, 511, 127, 2049}
			var out [2049 * 6]float32
			for i, left := 0, 3*tc.rate; left > 0; i++ {
				n := min(left, sizes[i%len(sizes)])
				p.PrepareChannels(out[:n*tc.channels], tc.channels).Submit(n)
				mix := p.MeasuredMix()
				start := 3*tc.rate - left
				if len(mix) != start+n {
					t.Fatalf("received %d of %d frames", len(mix), start+n)
				}
				for frame := range n {
					bits := math.Float32bits(mix[start+frame])
					for j := range tc.channels {
						if math.Float32bits(out[frame*tc.channels+j]) != bits {
							t.Fatalf("channel %d differs at frame %d", j, start+frame)
						}
					}
				}
				left -= n
			}
			if s := p.State(); !s.Playing || math.Abs(s.Position.Beat-5) > 1e-10 {
				t.Fatal("expected five beats", s.Position)
			}
			if result, err := app.CheckThreeLimbs(p); err != nil || !strings.Contains(result, "matched Syzygy") {
				t.Fatal(result, err)
			}
		})
	}
}

func TestAudioCheckReferenceLimits(t *testing.T) {
	p := player.NewMeasured()
	const rate = 32000
	if err := p.Configure(rate); err != nil {
		t.Fatal(err)
	}
	p.Play(&audio.Plan{Rate: rate, BPM: 100})
	p.PrepareChannels(make([]float32, 3*rate-1), 1).Submit(0)
	if _, err := app.CheckThreeLimbs(p); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatal("expected an incomplete output", err)
	}
	p.PrepareChannels(make([]float32, 2), 1).Submit(0)
	if result, err := app.CheckThreeLimbs(p); err != nil || !strings.Contains(result, "No reference mix at 32000 Hz") {
		t.Fatal("claimed a reference comparison at an untested rate", result, err)
	}
}

type testOutput struct {
	info  func() device.Info
	close func()
}

func (o testOutput) Info() device.Info { return o.info() }
func (o testOutput) Close()            { o.close() }

// Render through the real player, with a controllable device clock and
// buffer reports. Never open an output in the portable suite.
func TestAudioCheck(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	plan := app.NewLibrary(audio.Rate).Prepare(document.ThreeLimbs(kit), app.DefaultPractice())
	for _, tc := range []struct{ name, want string }{
		{"limit", ""}, {"zero delay", ""}, {"Virtual", ""}, {"Aggregate", ""},
		{"no timestamp", "unavailable for 564 of 564"},
		{"brief spike", "exceeds"}, {"brief gap", "unavailable for 1 of 564"},
		{"no reports", "no output buffers"},
		{"slow queue", "exceeds"}, {"slow device", "exceeds"}, {"wireless", "wired output"},
		{"period spike", "exceeds"}, {"first device reading late", "exceeds"},
		{"changed route", "route changed"}, {"same total", ""},
		{"underrun", "underrun"}, {"silent", "no signal"}, {"lost", "device changed"},
		{"opening hit only", "no signal at reading 2"},
		{"missing kick", "three-part mix differs"}, {"pedal alone", "three-part mix differs"},
		{"startup", "output underrun count 1 (1 before Play)"},
		{"final callback", "output underrun count 1 (0 before Play)"},
		{"frozen", "stopped advancing"}, {"unpaced", "clock differs"}, {"ignores stop", "still playing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := device.Info{Channels: 2, HasHardwareTiming: true, BufferFrames: 256, LatencyFrames: 512, SafetyFrames: 192}
			info.Wireless = tc.name == "wireless"
			indirect := tc.name == "Virtual" || tc.name == "Aggregate"
			if indirect {
				info.Route = tc.name
			}
			if tc.name == "slow device" {
				info.LatencyFrames++
			}
			q := *plan
			if tc.name == "silent" {
				q.Master = audio.NewStrip(0, [3]int{})
			}
			if tc.name == "missing kick" || tc.name == "pedal alone" {
				q.Strips[0] = q.Strips[0].WithGain(0)
				if tc.name == "pedal alone" {
					q.Strips[2] = q.Strips[2].WithGain(0)
				}
			}
			if tc.name == "opening hit only" {
				// The output clock keeps running for the full check.
				q.Parts = []audio.Part{{
					ID: 1, Cell: "X.......................", Grid: music.Sixteenth, Audible: true,
					Sound: &synth.Sound{Accent: synth.Hit{Samples: []float32{.5}}},
				}}
			}
			p := player.NewMeasured()
			if err := p.Configure(audio.Rate); err != nil {
				t.Fatal(err)
			}
			if tc.name == "startup" {
				p.Underrun()
			}
			var log bytes.Buffer
			var out [512]float32
			var elapsed time.Duration
			var reads int
			closed := false
			output := func() device.Info {
				if closed {
					t.Fatal("queried a closed output")
				}
				current := info
				switch tc.name {
				case "period spike":
					if reads == 2 {
						current.BufferFrames++
					}
				case "first device reading late":
					current.HasHardwareTiming = reads == 6
					current.SafetyFrames++
				case "changed route":
					if reads == 3 {
						current.Route, current.Wireless = "Bluetooth", true
					}
				case "same total":
					// Taking the maxima of the separate properties
					// would incorrectly report over 20 ms.
					current.LatencyFrames -= reads
					current.BufferFrames += reads
				}
				return current
			}
			closeOutput := func() {
				if closed || p.Requested() {
					t.Fatal("expected a single close after Stop")
				}
				if tc.name == "final callback" {
					// The driver waits for the last callback to return.
					p.Underrun()
				}
				closed = true
			}
			err := playCheck(&log, p, &q, testOutput{output, closeOutput}, func(interval time.Duration) (time.Duration, error) {
				reads++
				elapsed += interval
				if reads == 3 && tc.name == "lost" {
					return elapsed, errors.New("device changed")
				}
				if reads == 3 && tc.name == "frozen" || reads == 7 && tc.name == "ignores stop" {
					return elapsed, nil
				}
				n := int(interval * audio.Rate / time.Second)
				if tc.name == "unpaced" {
					n *= 2
				}
				for i := 0; n > 0; i++ {
					frames := min(n, len(out)/2)
					p.RenderChannels(out[:frames*2], 2)
					n -= frames
					delay := 960 // exactly 20 ms
					switch tc.name {
					case "no reports":
						continue
					case "brief spike":
						if reads == 2 && i == 1 {
							delay++
						}
					case "brief gap":
						if reads == 2 && i == 1 {
							delay = -1
						}
					case "no timestamp":
						delay = -1
					case "slow queue":
						delay++
					case "zero delay":
						delay = 0
					case "underrun":
						if reads == 2 && i == 1 {
							p.Underrun()
						}
					}
					p.ReportOutput(frames, delay)
				}
				return elapsed, nil
			})
			if !closed || p.Requested() {
				t.Fatal("check left the output open or Play requested")
			}
			if tc.name == "final callback" && strings.Contains(log.String(), "Clock advanced and Stop worked.") {
				t.Fatal("reported success before counting the final underrun")
			}
			if strings.Contains(log.String(), "hide the final device delay") != indirect {
				t.Fatal("wrong advice for this route", info.Route, log.String())
			}
			if tc.name == "period spike" && !strings.Contains(log.String(),
				"Device buffer 257 + latency 512 + safety 192 frames = 20.020833ms") {
				t.Fatal("lost the largest device delay", log.String())
			}
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected %q, got %v\n%s", tc.want, err, &log)
				}
				if tc.name == "opening hit only" && (!strings.Contains(log.String(), "peak -6.0 dBFS") ||
					strings.Count(log.String(), "peak silent") != 5 || !strings.Contains(log.String(), "Stopped")) {
					t.Fatal("wanted one audible hit, five silent readings and Stop", log.String())
				}
				return
			}
			if err != nil || elapsed != 3300*time.Millisecond || reads != 7 || strings.Count(log.String(), " beats · ") != 6 ||
				strings.Count(log.String(), " dBFS") != 6 ||
				!strings.Contains(log.String(), "564 playback buffers") ||
				!strings.Contains(log.String(), "Three-part mix matched Syzygy v2.1.0 for the first 144000 frames.") ||
				!strings.Contains(log.String(), "5.000 beats") || !strings.Contains(log.String(), "Stopped") || p.State().Playing {
				t.Fatalf("check failed: %v\n%s", err, &log)
			}
		})
	}
}

// A 256-frame output at 48 kHz is half-way through its last buffer
// at three seconds. The command should give it time to arrive once.
func TestAudioCheckLastBuffer(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	plan := app.NewLibrary(audio.Rate).Prepare(document.ThreeLimbs(kit), app.DefaultPractice())
	quiet := *plan
	quiet.Strips[0] = quiet.Strips[0].WithGain(0)
	for _, tc := range []struct{ name, want string }{
		{"complete", ""}, {"stall", "incomplete three-part mix"},
		{"lost", "device lost"}, {"late dropout", "three-part mix differs"}, {"late period change", "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := player.NewMeasured()
			if err := p.Configure(audio.Rate); err != nil {
				t.Fatal(err)
			}
			var log bytes.Buffer
			var clock time.Duration
			var out [256]float32
			var frames, waits int
			var info device.Info
			output := testOutput{func() device.Info { return info }, func() {}}
			err := playCheck(&log, p, plan, output, func(d time.Duration) (time.Duration, error) {
				clock += d
				if clock > 3*time.Second && p.Requested() {
					waits++
					if waits > 1 || d > 10*time.Millisecond {
						t.Fatal("unbounded final wait", waits, d)
					}
					switch tc.name {
					case "stall":
						return clock, nil
					case "lost":
						return clock, errors.New("device lost")
					case "late period change":
						info.HasHardwareTiming = true
						info.BufferFrames = 961
					}
				}
				for frames+len(out) <= int(clock*audio.Rate/time.Second) {
					// Briefly drop the kick in the last second. Restore
					// it before the next level and position reading.
					if tc.name == "late dropout" {
						switch frames {
						case 2 * audio.Rate:
							p.Update(&quiet)
						case 2*audio.Rate + 84*len(out): // just past the kick at 2.4 s
							p.Update(plan)
						}
					}
					p.PrepareChannels(out[:], 1).Submit(256)
					frames += len(out)
				}
				return clock, nil
			})
			if waits != 1 || p.Requested() {
				t.Fatal("expected one final wait followed by Stop", waits, p.Requested())
			}
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("expected %q, got %v\n%s", tc.want, err, &log)
			}
		})
	}
}

func TestCallbackReport(t *testing.T) {
	var buf bytes.Buffer
	if err := callbackReport(&buf, device.Info{}); err != nil || buf.Len() != 0 {
		t.Fatal("no direct unit", err, buf.String())
	}
	info := device.Info{
		Callbacks: device.CallbackTiming{
			FirstNative: time.Millisecond, FirstEntry: 2 * time.Millisecond, FirstSilent: 3 * time.Millisecond, Buffers: 513,
			OverPeriod: 1, Longest: 6 * time.Millisecond, LateAtEntry: 2,
			LongestEntry: 5 * time.Millisecond, LongestMix: 4 * time.Millisecond,
		},
		ClockJumps: []device.ClockJump{{AfterFrames: 256, Delta: 1868}},
	}
	if err := callbackReport(&buf, info); err != nil {
		t.Fatal("a long render can still finish on time", err)
	}
	for _, s := range []string{"First silent render 3ms · including 2ms before mixing (1ms before calling Go)",
		"Timed 513 playing callbacks", "longest render 6ms", "over one buffer period 1",
		"Longest wait before mixing 5ms · longest mix and report 4ms",
		"late at entry 2 · late during render 0", "moved by +1868 frames after 256", "Play requested false"} {
		if !strings.Contains(buf.String(), s) {
			t.Fatal("missing", s, buf.String())
		}
	}
	info.Callbacks.LateDuringRender = 1
	info.Callbacks.LateBeforeMix = 1
	if err := callbackReport(&buf, info); err == nil || !strings.Contains(err.Error(), "missed the presentation time") {
		t.Fatal("missed deadline", err)
	}
	if !strings.Contains(buf.String(), "late during render 1 (1 before mixing)") {
		t.Fatal("lost late mixer start", buf.String())
	}
}
