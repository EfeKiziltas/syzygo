//go:build darwin && cgo && !ios && appkitcheck

package native

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gio "gioui.org/app"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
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
	var sheet, proposed, writing string
	var frames int
	steps := []string{
		"window", "controls", "reset tempo", "move track", "move back", "check position", "light", "dark",
		"open", "sheet open", "saveAs", "sheet cancel", "saveAs", "sheet json", "midi", "sheet mid",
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
			items := adapter.take()
			for i, m := range items {
				if m.look != 0 {
					last = m.look
				}
				if m.panel != 0 {
					if m.path != "" || m.replace {
						t.Fatalf("expected a cancelled sheet, got %+v", m)
					}
					// Simulate choosing the name from the cancelled system
					// sheet only after checking that it is new and isolated.
					checkDestination(t, dir, sheet, proposed)
					items[i].path, writing = proposed, proposed
					sheet, proposed = "", ""
				}
			}
			adapter.apply(items)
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
			if sheet != "" {
				continue
			}
			if writing != "" {
				if !state.Files {
					continue
				}
				checkExport(t, s, writing)
				writing = ""
			}
			expected := dir
			switch step {
			case "reset tempo":
				if s.Editor.Pattern().BPM != 101 {
					continue
				}
			case "move track", "check position", "light":
				if s.Dirty() {
					continue
				}
			case "move back":
				if s.Editor.Pattern().Index(1) != 1 {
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
			w.Run(func() { result, proposed = checkWindow(view, step, expected) })
			if result == "wait" {
				continue
			}
			if result != "" {
				t.Fatalf("%s: %s", step, result)
			}
			if ext, ok := strings.CutPrefix(step, "sheet "); ok {
				sheet = ext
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

func checkDestination(t *testing.T, dir, sheet, path string) {
	t.Helper()
	if sheet == "open" || sheet == "cancel" {
		if path != "" {
			t.Fatalf("unexpected suggestion %q", path)
		}
		return
	}
	folder, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil || sheet == "" || folder != dir || filepath.Base(path) != "Beat 7."+sheet {
		t.Fatalf("unexpected %s destination %q in %q: %v", sheet, path, dir, err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected an unused temporary name, got %v", err)
	}
}

func checkExport(t *testing.T, s *app.Session, path string) {
	t.Helper()
	ext := filepath.Ext(path)
	if ext == ".json" {
		p, err := storage.Load(path, s.Kit)
		if err != nil || !p.Equal(s.Editor.Pattern()) || s.Path != path || s.Dirty() {
			t.Fatalf("saved pattern did not round-trip: %v", err)
		}
	} else {
		b, err := os.ReadFile(path)
		sig := map[string]string{".mid": "MThd", ".wav": "WAVEfmt ", ".svg": "100 bpm, realigns every "}[ext]
		if err != nil || sig == "" || len(b) < 44 || !bytes.Contains(b[:min(512, len(b))], []byte(sig)) {
			t.Fatalf("invalid %s export: %v", ext, err)
		}
	}
	t.Logf("AppKit wrote %s", filepath.Base(path))
}
