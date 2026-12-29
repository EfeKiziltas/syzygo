//go:build darwin && cgo && !ios && appkitcheck

package native

import (
	"errors"
	"fmt"
	"os"
	"testing"

	gio "gioui.org/app"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Follow the default output in the rendered editor. Keep the starter
// rhythms for the playheads, but silence both the parts and the master.
func TestAppKitCoreAudio(t *testing.T) {
	if os.Getenv("SYZYGO_TEST_SILENCE") != "1" {
		t.Skip("set SYZYGO_TEST_SILENCE=1 to run the window with silent Core Audio")
	}
	if !inAppKit(t) {
		return
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	pattern := s.Editor.Pattern().Clone()
	pattern.Master.Volume = 0
	for i := range pattern.Tracks {
		pattern.Tracks[i].Muted = true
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
	w.Option(gio.CustomRenderer(false), gio.Size(1000, 736))
	d.liveClock = true
	d.check("press", "Play")
	// AppKit has queued the command. The first draw and device startup
	// can already have cost several periods before the editor sees Play.
	before := p.Timing().Underruns
	var last float64
	for _, beat := range []int{2, 3} {
		label := fmt.Sprintf("Beat %d", beat)
		d.wait(label, func() bool {
			if err := output.Err(); err != nil {
				t.Fatal(err)
			}
			state := p.AudibleState()
			pos := state.Position.Beat
			if !state.Playing || pos <= last || int(pos)%s.BarLength()+1 != beat {
				return false
			}
			// A callback can cross a beat boundary just after layout.
			// Compare a published beat with a matching clock reading.
			var result string
			w.Run(func() { result, _ = checkWindow(d.handle, "live beat", label) })
			if result == "wait" {
				return false
			}
			if result != "" {
				t.Fatal(result)
			}
			last = pos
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
	if err := output.Err(); err != nil {
		t.Fatal(err)
	}
	stats := p.Measurements()
	t.Logf("Core Audio in the editor: %+v", stats)
	info := output.Info()
	t.Logf("%s in the editor: %d underruns at Play, %d after Stop", info.Backend, before, p.Timing().Underruns)
	t.Logf("Editor callbacks %+v, clock changes %+v", info.Callbacks, info.ClockJumps)
	if info.Callbacks.Buffers != 0 && info.Callbacks.Buffers != stats.Buffers {
		t.Fatal("callback count differs from the number of playing buffers")
	}
	if stats.Buffers == 0 || stats.Signal || s.Dirty() {
		t.Fatal("expected silent playback without edits")
	}
	d.close()
}
