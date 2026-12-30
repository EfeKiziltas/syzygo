//go:build darwin && cgo && !ios && appkitcheck

package native

import (
	"errors"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	gio "gioui.org/app"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Sample the output counter on the window thread only. Each change
// locates the interval in which the device reported a jump. Time between
// frames includes waiting for events and the test's AppKit commands.
type playbackFrames struct {
	player    *player.Player
	last      time.Time
	underruns uint64

	between, layout, draw, native, device frameCost
}

type frameCost struct {
	Calls          int
	Total, Longest time.Duration
	Underruns      uint64
}

func (m *playbackFrames) end(stage *frameCost) {
	if m.player == nil {
		return
	}
	now, count := time.Now(), m.player.Timing().Underruns
	elapsed := now.Sub(m.last)
	stage.Calls++
	stage.Total += elapsed
	stage.Longest = max(stage.Longest, elapsed)
	stage.Underruns += count - m.underruns
	m.last, m.underruns = now, count
}

// Follow the default output in the rendered editor. Keep the starter
// rhythms for the playheads, but silence both the parts and the master.
func TestAppKitCoreAudio(t *testing.T) {
	if os.Getenv("SYZYGO_TEST_SILENCE") != "1" {
		t.Skip("set SYZYGO_TEST_SILENCE=1 to run the window with silent Core Audio")
	}
	checkEditorPlayback(t, false)
}

func TestAppKitThreeLimbs(t *testing.T) {
	if os.Getenv("SYZYGO_TEST_AUDIO") != "1" || os.Getenv("SYZYGO_TEST_SILENCE") == "1" {
		t.Skip("set only SYZYGO_TEST_AUDIO=1 to hear three parts in the editor")
	}
	checkEditorPlayback(t, true)
}

func checkEditorPlayback(t *testing.T, audible bool) {
	t.Helper()
	if !inAppKit(t) {
		return
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	pattern := document.ThreeLimbs(kit)
	size := gio.Size(1200, 820)
	// All three parts meet again after 15 beats, one beat before
	// the next bar. Follow both boundaries.
	beats := 16
	if !audible {
		pattern = s.Editor.Pattern().Clone()
		pattern.Master.Volume = 0
		for i := range pattern.Tracks {
			pattern.Tracks[i].Muted = true
		}
		size = gio.Size(1000, 736)
		beats = 2
	}
	s.Open(pattern, "")

	p := player.NewMeasured()
	output, err := device.Open(p)
	if errors.Is(err, device.ErrNoDevice) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(output.Close)
	w := new(gio.Window)
	v := ui.New(s, w.Invalidate)
	v.Connect(p, false)
	d := showWindow(t, w, v, kit)
	w.Option(gio.CustomRenderer(false), size)
	d.liveClock = true
	d.check("press", "Play")
	// AppKit has queued the command. The first draw and device startup
	// can already have cost several periods before the editor sees Play.
	before := p.Timing().Underruns
	d.frames = playbackFrames{player: p, last: time.Now(), underruns: before}
	m := &d.frames
	var reports []player.State
	for elapsed := 1; elapsed <= beats; elapsed++ {
		label := fmt.Sprintf("Beat %d", elapsed%s.BarLength()+1)
		// Check every frame. On a slow display an entire beat can
		// pass during the usual wait for an input to take effect.
		d.waitFrames(label, 1, func() bool {
			if err := output.Err(); err != nil {
				t.Fatal(err)
			}
			m.end(&m.device)
			state := v.DisplayedPlayback()
			pos := state.Position.Beat
			if !state.Playing || pos < float64(elapsed) {
				return false
			}
			if int(pos) > elapsed {
				info := output.Info()
				t.Fatalf("missed %s at %d beats, frame at %.3f, output %+v, callbacks %+v, clock changes %+v",
					label, elapsed, pos, state.Timing, info.Callbacks, info.ClockJumps)
			}
			plan := state.Plan
			if plan == nil || plan.BPM != pattern.BPM || len(plan.Parts) != len(pattern.Tracks) || plan.Click.On {
				t.Fatal("unexpected playback plan")
			}
			for i, part := range plan.Parts {
				track := pattern.Tracks[i]
				if state.Position.Lanes[i] != pos {
					t.Fatalf("track %d at %.3f beats, master at %.3f", i+1, state.Position.Lanes[i], pos)
				}
				if part.Cell != track.Cell || part.Grid != track.Grid || plan.CanStrike(i) != audible {
					t.Fatalf("wrong rhythm or level on track %d", i+1)
				}
				if audible && (part.Sound == nil || len(part.Sound.Accent.Samples) == 0) {
					t.Fatalf("missing accent on track %d", i+1)
				}
			}
			var result string
			w.Run(func() { result, _ = checkWindow(d.handle, "live beat", label) })
			if result != "" {
				t.Fatalf("%s at %.3f beats: %s", label, pos, result)
			}
			reports = append(reports, state)
			t.Logf("AppKit %s at %.3f beats, output %+v", label, pos, state.Timing)
			return true
		})
	}
	d.stopFromReader()
	d.wait("Core Audio stop", func() bool {
		state := p.State()
		return !v.Menu().Playing && !state.Requested && !state.Playing
	})
	d.perform("stopped beat")
	m.end(&m.between)
	m.player = nil
	if err := output.Err(); err != nil {
		t.Fatal(err)
	}
	stats := p.Measurements()
	t.Logf("Core Audio in the editor: %+v", stats)
	info := output.Info()
	t.Logf("%s in the editor: %d underruns at Play, %d after Stop", info.Backend, before, m.underruns)
	t.Logf("Editor frames between %+v, layout %+v, draw %+v, native %+v, device check %+v",
		m.between, m.layout, m.draw, m.native, m.device)
	jumps := m.between.Underruns + m.layout.Underruns + m.draw.Underruns + m.native.Underruns + m.device.Underruns
	if jumps != m.underruns-before {
		t.Fatal("frame counts do not account for all reported underruns")
	}
	t.Logf("Editor callbacks %+v, clock changes %+v", info.Callbacks, info.ClockJumps)
	if info.Callbacks.Buffers != 0 && info.Callbacks.Buffers != stats.Buffers {
		t.Fatal("callback count differs from the number of playing buffers")
	}
	if stats.Buffers == 0 || stats.Signal != audible || s.Dirty() {
		t.Fatalf("expected playback with Signal:%t and no edits", audible)
	}
	if audible {
		result, err := app.CheckThreeLimbs(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Log(result)
		checkBeatLevels(t, pattern, reports)
	} else {
		d.editDuringPlayback(s)
	}
	d.close()
}

// Keep the first run's timing and Stop focus check separate. Play the
// muted starter again and wait for each edit to reach the output and
// the displayed clock before sending the next one.
func (d *macWindow) editDuringPlayback(s *app.Session) {
	d.t.Helper()
	p := s.Player
	d.check("press", "Play")
	d.waitFrames("restart the muted starter", 1, func() bool {
		frame := d.editor.DisplayedPlayback()
		return frame.Playing && frame.Position.Beat >= 1
	})
	last := p.State().Position.Beat
	expect := func(bpm int, ride music.Cell, dirty bool) {
		d.t.Helper()
		d.waitFrames(fmt.Sprintf("live %s at %d BPM", ride, bpm), 1, func() bool {
			// Compare submitted beats. The display also accounts for
			// output delay, which can vary from one buffer to the next.
			live := p.State()
			if !live.Requested || !live.Playing || live.Position.Beat < last {
				d.t.Fatalf("playback interrupted after beat %.3f, now %+v", last, live.Position)
			}
			frame := d.editor.DisplayedPlayback()
			if !frame.Playing || frame.ClockPending || frame.Plan != live.Plan || p.Awaiting(frame) {
				return false
			}
			part := frame.Plan.Parts[0]
			if frame.Plan.BPM != bpm || part.Cell != ride || live.Position.Beat == last {
				return false
			}
			pattern := s.Editor.Pattern()
			if pattern.BPM != bpm || pattern.Tracks[0].Cell != ride || s.Dirty() != dirty ||
				frame.Position.Lanes[0] != frame.Position.Beat || frame.Plan.CanStrike(0) {
				d.t.Fatalf("editor and output disagree at %d BPM, ride %s, position %+v", bpm, ride, frame.Position)
			}
			last = live.Position.Beat
			d.t.Logf("Live edit at beat %.3f, %d BPM, ride %s, modified %t", last, bpm, ride, dirty)
			return true
		})
	}
	d.perform("controls") // AppKit increments the master tempo.
	expect(101, "X.x.x..", true)
	d.check("press", "Track 1 step 1: accent · Change to ghost")
	expect(101, "g.x.x..", true)
	d.perform("undo")
	expect(101, "X.x.x..", true)
	d.perform("undo")
	expect(100, "X.x.x..", false)
	d.check("press", "Stop")
	d.wait("stop after live edits", func() bool { return !s.WantPlay && !p.State().Playing })
	if p.Measurements().Signal {
		d.t.Fatal("muted edit produced a signal")
	}
	d.perform("stopped beat")
}

// Each meter reading describes one submitted buffer. AudibleState has
// backed up its position to follow the speakers. Add the delay back to
// find that buffer in an uninterrupted render of the same pattern.
func checkBeatLevels(t *testing.T, pattern document.Pattern, reports []player.State) {
	t.Helper()
	rate := reports[0].Timing.Rate
	plan := app.NewLibrary(rate).Prepare(pattern, app.DefaultPractice())
	var reference audio.Mixer
	reference.Start(plan)
	samples := make([]float32, 11*rate) // 16 beats at 100 BPM take 9.6 seconds.
	reference.Render(samples)
	for _, report := range reports {
		timing := report.Timing
		beat := report.Position.Beat
		end := int(math.Round(beat*float64(60*rate)/float64(pattern.BPM))) + timing.LatencyFrames
		start := end - timing.Frames
		if timing.Frames <= 0 || start < 0 || end > len(samples) {
			t.Fatalf("unexpected buffer at %.3f beats: %+v", beat, timing)
		}
		var peak float32
		for _, x := range samples[start:end] {
			peak = max(peak, x, -x)
		}
		if peak != report.Peak {
			t.Fatalf("at %.3f beats, frames [%d, %d): peak %v, want %v", beat, start, end, report.Peak, peak)
		}
	}
	t.Log("Live peaks matched the in-memory render at", len(reports), "beats")
}
