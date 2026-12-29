package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

func TestAudioPattern(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := audioPattern(kit)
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

// Render through the real player, with a controllable device clock and
// buffer reports. Never open an output in the portable suite.
func TestAudioCheck(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	plan := app.NewLibrary(audio.Rate).Prepare(audioPattern(kit), app.DefaultPractice())
	for _, tc := range []struct{ name, want string }{
		{"limit", ""}, {"zero delay", ""}, {"no timestamp", "unavailable for 1 of 6"},
		{"slow queue", "exceeds"}, {"slow device", "exceeds"}, {"wireless", "wired output"},
		{"underrun", "underrun"}, {"silent", "no signal"}, {"lost", "device changed"},
		{"startup", "output underrun count 1 (1 before Play)"},
		{"frozen", "stopped advancing"}, {"unpaced", "clock differs"}, {"ignores stop", "still playing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := device.Info{Channels: 2, HasHardwareTiming: true, BufferFrames: 256, LatencyFrames: 512, SafetyFrames: 192}
			info.Wireless = tc.name == "wireless"
			if tc.name == "slow device" {
				info.LatencyFrames++
			}
			q := *plan
			if tc.name == "silent" {
				q.Master = audio.NewStrip(0, [3]int{})
			}
			p := new(player.Player)
			if tc.name == "startup" {
				p.Underrun()
			}
			var log bytes.Buffer
			var out [512]float32
			var elapsed time.Duration
			var reads int
			err := playCheck(&log, p, &q, info, func(interval time.Duration) (time.Duration, error) {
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
				for n > 0 {
					frames := min(n, len(out)/2)
					p.RenderChannels(out[:frames*2], 2)
					n -= frames
				}
				delay := 960 // exactly 20 ms
				if reads == 2 {
					switch tc.name {
					case "no timestamp":
						delay = -1
					case "slow queue":
						delay++
					case "zero delay":
						delay = 0
					case "underrun":
						p.Underrun()
					}
				}
				p.ReportOutput(256, delay)
				return elapsed, nil
			})
			if p.Requested() {
				t.Fatal("check left Play requested")
			}
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected %q, got %v\n%s", tc.want, err, &log)
				}
				return
			}
			if err != nil || elapsed != 3300*time.Millisecond || reads != 7 || strings.Count(log.String(), " beats · ") != 6 ||
				!strings.Contains(log.String(), "5.000 beats") || !strings.Contains(log.String(), "Stopped") || p.State().Playing {
				t.Fatalf("check failed: %v\n%s", err, &log)
			}
		})
	}
}
