//go:build darwin && cgo && !ios && appkitcheck

package native

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	gio "gioui.org/app"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// AppKit runs on the initial thread, as in cmd/syzygo.
func TestMain(m *testing.M) {
	go func() { os.Exit(m.Run()) }()
	gio.Main()
}

func TestAppKitWindow(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	s.Attach(new(app.Library))
	s.Open(s.Editor.Pattern(), filepath.Join(dir, "Beat 7.json"))
	w := new(gio.Window)
	v := ui.New(s, w.Invalidate)
	v.Output(nil)
	adapter := New(w, v, kit)
	defer v.Close()
	// Hosted Macs need no GPU, permissions to control other apps or
	// physical audio output for this test.
	w.Option(gio.Title(s.WindowTitle()), gio.Size(2400, 1600), gio.MinSize(ui.MinWidth, ui.MinHeight), gio.CustomRenderer(true))

	var ops op.Ops
	var view uintptr
	var last appearance
	var frames int
	steps := []string{
		"window", "controls", "reset tempo", "light", "dark",
		"open", "sheet open", "saveAs", "sheet json", "midi", "sheet mid",
		"wav", "sheet wav", "svg", "sheet svg", "play", "overview", "focus", "conflict", "next conflict",
		"stop", "new", "undo", "redo", "quit", "locked", "escape",
		"minimise and quit", "locked", "escape", "clean", "close",
	}
	deadline := time.Now().Add(25 * time.Second)
	for {
		switch e := adapter.NextEvent().(type) {
		case gio.AppKitViewEvent:
			view = e.View
		case *gio.ClosingEvent:
			t.Logf("AppKit close request, approved %t, dirty %t", v.CloseApproved, s.Dirty())
			if !adapter.requestClose() {
				e.Abort()
			}
		case gio.DestroyEvent:
			if adapter.active || current.Load() != nil {
				t.Fatal("AppKit retained the native bridge after closing")
			}
			if e.Err != nil || len(steps) > 0 || !v.CloseApproved {
				t.Fatalf("early close, %v remaining, %v", steps, e.Err)
			}
			return
		case gio.FrameEvent:
			gtx := gio.NewContext(&ops, e)
			adapter.mu.Lock()
			for _, m := range adapter.pending {
				if m.look != 0 {
					last = m.look
				}
			}
			adapter.mu.Unlock()
			adapter.BeforeFrame()
			v.Layout(gtx)
			if !v.CloseApproved {
				gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(35 * time.Millisecond)})
			}
			e.Frame(&ops)
			adapter.AfterFrame()
			frames++
			if time.Now().After(deadline) {
				t.Fatalf("no progress at %v, state %+v, approved %t", steps, v.Menu(), v.CloseApproved)
			}
			if len(steps) == 0 {
				continue
			}
			if view == 0 || frames < 3 {
				continue
			}
			step := steps[0]
			state := v.Menu()
			expected := dir
			switch step {
			case "reset tempo":
				if s.Editor.Pattern().BPM != 101 {
					continue
				}
			case "light":
				if s.Dirty() {
					continue
				}
			case "dark":
				if last != light {
					continue
				}
			case "open":
				if last != dark {
					continue
				}
			case "saveAs", "midi", "wav", "svg", "play", "minimise and quit", "clean":
				if state.Locked {
					continue
				}
			case "conflict", "next conflict":
				if step == "next conflict" && s.Conflict != 1 {
					continue
				}
				if s.Advice.Reason == "" || s.Advice.Steps == "" || s.Advice.Suggestion == "" {
					t.Fatal("missing advice for the two hand cymbals and snare")
				}
				expected = s.Advice.Reason + " " + s.Advice.Steps + " " + s.Advice.Suggestion
			case "overview":
				if !state.Playing {
					continue
				}
			case "stop":
				if !state.Playing || s.Dirty() {
					continue
				}
			case "new":
				if state.Playing {
					continue
				}
			case "undo", "quit":
				if len(s.Editor.Pattern().Tracks) != 5 || !s.Dirty() {
					continue
				}
			case "redo", "close":
				if s.Dirty() || len(s.Editor.Pattern().Tracks) != 4 {
					continue
				}
			case "locked", "escape":
				if !state.Locked || v.CloseApproved {
					continue
				}
			}
			var result string
			w.Run(func() { result = checkWindow(view, step, expected) })
			if result == "wait" {
				continue
			}
			if result != "" {
				t.Fatalf("%s: %s", step, result)
			}
			if step == "focus" {
				// Replace the pedal by a hand stroke while the overview
				// is in view. The next step checks the complete AX text.
				s.Editor.EditTrack(2, func(row *document.Track) { row.Select(kit[instrument.HiHat][2]) })
			}
			t.Logf("AppKit %s", step)
			frames = 0
			steps = steps[1:]
			deadline = time.Now().Add(25 * time.Second)
		}
	}
}
