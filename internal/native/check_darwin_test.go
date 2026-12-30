//go:build darwin && cgo && !ios && appkitcheck

package native

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gio "gioui.org/app"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

const appKitTestName = "SYZYGO_APPKIT_TEST"

// Each command has one window and its own AppKit loop on the initial
// thread. Once the view detaches the command exits. Gio can still be
// flushing that event and cannot start another window on the same thread.
func TestMain(m *testing.M) {
	if os.Getenv(appKitTestName) == "" {
		os.Exit(m.Run())
	}
	go func() { os.Exit(m.Run()) }()
	gio.Main()
}

func inAppKit(t *testing.T) bool {
	t.Helper()
	if os.Getenv(appKitTestName) == t.Name() {
		return true
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^"+t.Name()+"$", "-test.timeout=2m", "-test.v")
	cmd.Env = append(os.Environ(), appKitTestName+"="+t.Name())
	output, err := cmd.CombinedOutput()
	t.Logf("%s", output)
	if err != nil {
		t.Fatalf("%s failed: %v", t.Name(), err)
	}
	return false
}

// Exercise the actual Gio and AppKit event loop. Only the opt-in playback
// checks use the normal renderer and open a sound device.
type macWindow struct {
	t *testing.T
	*Window
	ops        op.Ops
	handle     uintptr
	look       appearance
	title      string
	destroyed  bool
	outputLost <-chan error
	frames     playbackFrames
	sheet      func(*message)
}

func showWindow(t *testing.T, w *gio.Window, v *ui.View, kit instrument.Kit) *macWindow {
	t.Helper()
	if current.Load() != nil {
		t.Fatal("previous AppKit window did not detach")
	}
	d := &macWindow{t: t, Window: New(w, v, kit), title: v.Title()}
	w.Option(gio.Title(d.title), gio.Size(2400, 1600), gio.MinSize(ui.MinWidth, ui.MinHeight), gio.CustomRenderer(true))
	t.Cleanup(func() {
		v.Stop()
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	})
	return d
}

func (d *macWindow) event() bool {
	switch e := d.NextEvent().(type) {
	case gio.AppKitViewEvent:
		d.handle = e.View
	case *gio.ClosingEvent:
		d.t.Logf("AppKit close request, approved %t", d.editor.CloseApproved)
		if !d.requestClose() {
			e.Abort()
		}
	case gio.DestroyEvent:
		if e.Err != nil || !d.editor.CloseApproved || d.active || current.Load() != nil {
			d.t.Fatalf("unexpected AppKit close, error %v, approved %t, active %t", e.Err, d.editor.CloseApproved, d.active)
		}
		d.destroyed = true
	case gio.FrameEvent:
		select {
		case err := <-d.outputLost:
			d.t.Fatal(err)
		default:
		}
		timing := &d.frames
		timing.end(&timing.between)
		gtx := gio.NewContext(&d.ops, e)
		items := d.take()
		for i, m := range items {
			if m.look != 0 {
				d.look = m.look
			}
			if m.panel != 0 {
				if d.sheet == nil || m.path != "" || m.replace != nil {
					d.t.Fatalf("expected a cancelled sheet, got %+v", m)
				}
				d.sheet(&items[i])
				d.sheet = nil
			}
		}
		d.apply(items)
		d.editor.Layout(gtx)
		// During the clock check the editor must schedule its own
		// frames as the output advances.
		if !d.editor.CloseApproved && !(d.outputLost != nil && d.editor.Menu().Playing) {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(35 * time.Millisecond)})
		}
		timing.end(&timing.layout)
		e.Frame(&d.ops)
		timing.end(&timing.draw)
		if title := d.editor.Title(); title != d.title {
			d.title = title
			d.window.Option(gio.Title(title))
		}
		d.AfterFrame()
		timing.end(&timing.native)
		return true
	}
	return false
}

// Give input, edits and accessibility publication separate frames. Slow
// file workers and AppKit animations may need additional events.
func (d *macWindow) wait(step string, ready func() bool) {
	d.t.Helper()
	d.waitFrames(step, 3, ready)
}

func (d *macWindow) waitFrames(step string, minimum int, ready func() bool) {
	d.t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	frames := 0
	for !d.destroyed {
		frame := d.event()
		if frame {
			frames++
		}
		if frame && frames >= minimum && d.handle != 0 && ready() {
			return
		}
		if time.Now().After(deadline) {
			d.t.Fatalf("no progress during %s, state %+v, approved %t", step, d.editor.Menu(), d.editor.CloseApproved)
		}
	}
	d.t.Fatalf("closed during %s", step)
}

func (d *macWindow) check(action, expected string) string {
	d.t.Helper()
	var result, proposed string
	d.wait(action, func() bool {
		d.window.Run(func() {
			result, proposed = checkWindow(d.handle, action, expected)
			if result != "" {
				return
			}
			// Check the proposal on the AppKit thread before the queued
			// cancellation consumes it. Only Beat 7.json already exists.
			switch action {
			case "sheet cancel":
				if d.proposal.id == 0 || d.proposal.existing == nil || d.proposal.existing.Path() != filepath.Join(expected, "Beat 7.json") {
					result = "missing the existing file behind an extensionless proposal"
				}
			case "sheet mid":
				if d.proposal.id == 0 || d.proposal.existing != nil || filepath.Base(d.proposal.path) != "Beat 7.MIDI" {
					result = "did not preserve the alternate MIDI extension"
				}
			}
		})
		return result != "wait"
	})
	if result != "" {
		d.t.Fatalf("%s %q: %s", action, expected, result)
	}
	d.t.Logf("AppKit %s %s", action, expected)
	return proposed
}

func (d *macWindow) perform(action string) {
	d.t.Helper()
	d.check(action, "")
}

// The accessibility client can wait for AppKit to answer. Keep taking
// events whilst it reads the controls and makes edits.
func (d *macWindow) checkClient(action, expected string) bool {
	d.t.Helper()
	done := make(chan struct{})
	var problem string
	var unavailable, notice int
	go func() {
		problem, unavailable, notice = checkClient(action, expected)
		close(done)
	}()
	d.wait("accessibility client "+action, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
	if unavailable != 0 {
		d.t.Logf("Accessibility client unavailable (AX error %d)", unavailable)
		return false
	}
	if problem != "" {
		d.t.Fatalf("accessibility %s at %q: %s", action, expected, problem)
	}
	if notice == 1 {
		d.t.Log("Accessibility client received change notification for", action)
	} else if notice != 0 {
		d.t.Logf("Accessibility observer unavailable for %s (AX error %d)", action, notice)
	}
	switch action {
	case "press stop":
		d.t.Log("Accessibility client found focus on Stop and pressed it")
	case "retired stop":
		d.t.Log("Accessibility client found focus on Play and tried the retired Stop")
	case "page down", "page back", "page restored":
		d.t.Log("Accessibility client checked the compact scrollbar and first step for", action)
	case "increment":
		d.t.Log("Accessibility client read", expected, "and increased the tempo")
	case "undo":
		d.t.Log("Accessibility client read", expected, "found the selected accent and pressed Undo")
	case "press step":
		d.t.Log("Accessibility client read and pressed Track 1 step 1", expected)
	case "open volume":
		d.t.Log("Accessibility client read the volume fader and pressed its editable number at", expected)
	case "type volume":
		d.t.Log("Accessibility client replaced the selected volume", expected, "with 51")
	case "undo volume":
		d.t.Log("Accessibility client read the new volume", expected, "and pressed Undo")
	case "move down", "move up", "position":
		d.t.Log("Accessibility client read track position", expected, "for", action)
	case "focus notation":
		d.t.Log("Accessibility client requested focus on Track 1 notation")
	case "notation help":
		d.t.Log("Accessibility client read the focused field's help", expected)
	case "replace stroke":
		d.t.Log("Accessibility client located the selected x on screen in", expected, "and replaced it with g")
	case "select ghost":
		d.t.Log("Accessibility client found the caret after the g in", expected, "and selected the ghost note")
	case "repair draft":
		d.t.Log("Accessibility client located both pasted characters in", expected, "and replaced them with a rest")
	case "overview":
		d.t.Log("Accessibility client followed the overview link")
	case "limb notice":
		d.t.Log("Accessibility client followed", expected, "to the overview")
	case "Next beats", "Follow playhead":
		d.t.Log("Accessibility client read", expected, "and pressed", action)
	case "next conflict":
		d.t.Log("Accessibility client read Beats 1–14 of 42 and Conflict 1 of 9", expected)
	case "conflict":
		d.t.Log("Accessibility client read Conflict 2 of 9", expected)
	case "conflict after cancel":
		d.t.Log("Accessibility client returned to Next conflict after Cancel and tried the retired button")
	case "closed warning":
		d.t.Log("Accessibility client read", expected)
	}
	return true
}

func (d *macWindow) close() {
	d.t.Helper()
	d.perform("close")
	d.waitClosed()
}

func (d *macWindow) waitClosed() {
	d.t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for !d.destroyed {
		d.event()
		if time.Now().After(deadline) {
			d.t.Fatalf("failed to close, state %+v", d.editor.Menu())
		}
	}
}

// Start with an AppKit press on Play. The replacement button must
// already have focus when the accessibility client looks for Stop.
func (d *macWindow) stopFromReader() {
	d.t.Helper()
	if !d.checkClient("press stop", "Stop") {
		d.perform("stop")
		return
	}
	d.wait("reader Stop", func() bool { return !d.editor.Menu().Playing })
	if !d.checkClient("retired stop", "Play") {
		d.t.Fatal("lost access to the replacement transport button")
	}
	d.wait("old Stop", func() bool {
		if d.editor.Menu().Playing {
			d.t.Fatal("a second press on the old Stop restarted playback")
		}
		return true
	})
}

func (d *macWindow) file(s *app.Session, dir, command, ext string) string {
	d.t.Helper()
	d.perform(command)
	proposed := d.check("sheet "+ext, dir)
	// AppKit requires a person to confirm. Simulate choosing the name from
	// the cancelled sheet only after checking that it is new and isolated.
	checkDestination(d.t, dir, ext, proposed)
	const earlier = "Another file arrived after the sheet opened."
	if ext == "mid" {
		err := storage.WriteNew(proposed, func(w io.Writer) error {
			_, err := io.WriteString(w, earlier)
			return err
		})
		if err != nil {
			d.t.Fatal(err)
		}
	}
	d.sheet = func(m *message) { m.path = proposed }
	if ext == "mid" {
		d.check("replace question", proposed)
		if content, err := os.ReadFile(proposed); err != nil || string(content) != earlier {
			d.t.Fatal("file replaced before confirmation", err)
		}
		d.check("press", "Replace")
	}
	d.wait(command+" result", func() bool { return d.sheet == nil && d.editor.Menu().Files })
	if proposed != "" {
		checkExport(d.t, s, proposed)
	}
	return proposed
}

// Change a name through accessibility and immediately click where
// Replace was. Only the next, deliberate Export may write a new file.
func (d *macWindow) cancelExport(dir string) {
	d.t.Helper()
	d.perform("midi")
	checkDestination(d.t, dir, "mid", d.check("sheet mid", dir))
	// As in file, AppKit has cancelled. Supply a temporary name that
	// needs a separate decision in Syzygo.
	original := filepath.Join(dir, "Existing.mid")
	copyPath := filepath.Join(dir, "Étoile.mid")
	cancelled := filepath.Join(dir, "Cancel.mid")
	const prior = "Keep this file"
	if err := storage.WriteNew(original, func(w io.Writer) error {
		_, err := io.WriteString(w, prior)
		return err
	}); err != nil {
		d.t.Fatal(err)
	}
	d.sheet = func(m *message) { m.path = original }
	d.check("replace question", original)
	d.check("rename and click", copyPath)
	d.check("renamed export", copyPath)
	d.check("rename and escape", cancelled)
	d.wait("cancelled export", func() bool { return d.editor.Menu().Files })
	for _, item := range d.editor.AccessItems() {
		if strings.HasPrefix(item.Label, "Read Export error") {
			d.t.Fatal("cancelled replacement left an error", item.Label)
		}
	}
	if content, err := os.ReadFile(original); err != nil || string(content) != prior {
		d.t.Fatal("old Replace overwrote the earlier file", err)
	}
	for _, path := range []string{copyPath, cancelled} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			d.t.Fatalf("unexpected export to %q after renaming: %v", filepath.Base(path), err)
		}
	}
	d.t.Log("Replace and Escape preserved the original without a copy or export error")
}

// Inspect AppKit in the first frame without Close. Waiting for focus
// to settle would miss a frame in which VoiceOver can leave the track.
func (d *macWindow) closeSettingsByKey() {
	d.t.Helper()
	d.check("set focus", "Close track settings")
	d.check("focus", "Close track settings")
	d.perform("Return")
	d.waitFrames("close settings", 1, func() bool {
		for _, item := range d.editor.AccessItems() {
			if item.Label == "Close track settings" {
				return false
			}
		}
		var result string
		d.window.Run(func() { result, _ = checkWindow(d.handle, "focus", "Track 1 settings") })
		if result != "" {
			d.t.Fatal("Track 1 settings lacked focus on closing", result)
		}
		return true
	})
	d.t.Log("First focus after Return on Close was Track 1 settings")
}

// Use only files just written by this test. Cancel the real Open sheets,
// then supply their replies to the window like the Save sheets above.
func (d *macWindow) recording(s *app.Session, dir, pattern, wav string) {
	d.t.Helper()
	before := s.Editor.Pattern()
	d.check("press", "Track 1 settings")
	d.check("press", "Track 1 load WAV")
	d.check("sheet sample", dir)
	d.sheet = func(m *message) { m.path = wav }
	d.wait("recording", func() bool {
		return d.sheet == nil && d.editor.Menu().Files && !s.Loading()
	})
	row := s.Editor.Pattern().Tracks[0]
	if !s.Dirty() || row.File != wav || row.Sound != before.Tracks[0].Sound {
		d.t.Fatal("lost the recording or changed the playing technique")
	}
	d.check("press", "Close track settings")
	for _, action := range []string{"Cancel", "Discard and open"} {
		d.perform("open")
		d.check("sheet open", dir)
		d.sheet = func(m *message) { m.path = pattern }
		d.check("open question", pattern)
		if !s.Dirty() || s.Editor.Pattern().Tracks[0].File != wav {
			d.t.Fatal("selection discarded the recording before confirmation")
		}
		d.check("press", action)
		d.wait(action+" result", func() bool { return d.editor.Menu().Files && !s.Loading() })
	}
	if s.Dirty() || s.Path != pattern || !s.Editor.Pattern().Equal(before) {
		d.t.Fatal("reopening the saved pattern did not restore the kit")
	}
}

// Inspect the very first set of controls sent back to AppKit. A later
// redraw could hide one frame without a focused control.
func (d *macWindow) cancelSheet(focus string) {
	d.t.Helper()
	d.sheet = func(*message) {}
	d.waitFrames("Cancel "+focus, 1, func() bool { return d.sheet == nil })
	if !d.editor.Menu().Files {
		d.t.Fatal("file commands still locked after Cancel")
	}
	var focused []string
	for _, item := range d.editor.AccessItems() {
		if item.Focused {
			focused = append(focused, item.Label)
		}
	}
	if focus == "" && len(focused) == 0 {
		d.t.Log("No control retained focus after clicking Open and cancelling")
		return
	}
	if len(focused) != 1 || focused[0] != focus {
		d.t.Fatalf("first focus after Cancel was %q, wanted %q", focused, focus)
	}
	d.t.Log("First focus after Cancel", focus)
}

// The first pair runs against drawing order. The second pair should
// undo only its own first tap. Read back the saved pattern before
// restoring the starter for the file and text checks.
func (d *macWindow) tapOrder(s *app.Session, path string) {
	d.t.Helper()
	notes := func() string { return s.Editor.Pattern().Tracks[0].Notation() }
	d.check("between pads", "Save")
	d.wait("Save between taps", func() bool {
		return d.editor.Menu().Files && s.Dirty() && notes() == "gxx.x.." &&
			s.SavePoint().Tracks[0].Notation() == "Xxx.x.."
	})
	d.check("between pads", "Undo")
	d.wait("Undo between taps", func() bool { return notes() == "gXx.x.." })
	for _, want := range []string{"gxx.x..", "Xxx.x.."} {
		d.perform("undo")
		d.wait("restore "+want, func() bool { return notes() == want })
	}
	checkExport(d.t, s, path)
	d.perform("undo")
	d.wait("restore the first rest", func() bool { return notes() == "X.x.x.." })
	d.perform("save")
	d.wait("save the starter", func() bool { return d.editor.Menu().Files && !s.Dirty() })
	checkExport(d.t, s, path)
}

// Send both arrow presses and the menu command on the same AppKit turn.
// Undo the second change to compare the live pattern with the file.
func (d *macWindow) volumeKeys(s *app.Session, path string) {
	d.t.Helper()
	d.check("set focus", "Track 1 volume")
	d.check("focus", "Track 1 volume")
	d.perform("save between volume keys")
	d.wait("save at 79% and continue to 78%", func() bool {
		return d.editor.Menu().Files && s.Dirty() && s.SavePoint().Tracks[0].Volume == 79 &&
			s.Editor.Pattern().Tracks[0].Volume == 78
	})
	d.perform("undo")
	d.wait("undo just the second arrow", func() bool { return !s.Dirty() })
	checkExport(d.t, s, path)
	d.perform("undo")
	d.wait("restore the volume", func() bool { return s.Editor.Pattern().Tracks[0].Volume == 80 })
	// With the tempo still selected, move to the fader and lower
	// it through accessibility. Undo and Up both belong to volume.
	d.check("press", "Master tempo")
	d.perform("undo fader then adjust")
	d.wait("save the arrow after Undo", func() bool {
		p := s.Editor.Pattern()
		return d.editor.Menu().Files && !s.Dirty() && p.BPM == 100 && p.Tracks[0].Volume == 81
	})
	checkExport(d.t, s, path)
	d.check("focus", "Track 1 volume")
	d.perform("undo")
	d.wait("reverse just the Up arrow", func() bool { return s.Editor.Pattern().Tracks[0].Volume == 80 })
	d.perform("save")
	d.wait("save the original volume", func() bool { return d.editor.Menu().Files && !s.Dirty() })
	checkExport(d.t, s, path)
}

// The same two edits in either order. The click takes effect on release.
func (d *macWindow) muteSaves(s *app.Session, path string) {
	d.t.Helper()
	for _, trial := range []struct {
		action string
		volume int
		muted  bool
	}{
		{"save with Mute held", 79, false},
		{"click Save after fader", 79, false},
		{"click Save before fader", 80, true},
	} {
		d.perform(trial.action)
		d.wait(trial.action, func() bool {
			saved, live := s.SavePoint().Tracks[0], s.Editor.Pattern().Tracks[0]
			return d.editor.Menu().Files && s.Dirty() && saved.Volume == trial.volume &&
				saved.Muted == trial.muted && live.Volume == 79 && live.Muted
		})
		d.perform("undo")
		d.wait("undo just the second edit", func() bool { return !s.Dirty() })
		checkExport(d.t, s, path)
		d.perform("undo")
		d.wait("restore the first track", func() bool {
			track := s.Editor.Pattern().Tracks[0]
			return track.Volume == 80 && !track.Muted
		})
		d.perform("save")
		d.wait("save the unmuted starter", func() bool { return d.editor.Menu().Files && !s.Dirty() })
		checkExport(d.t, s, path)
	}
}

// Save at the left end of the fader, then release at the right.
// The drag is one edit after the reader's decrease.
func (d *macWindow) volumeDrag(s *app.Session, path string) {
	d.t.Helper()
	d.perform("save during volume drag")
	d.wait("save at 0% and release at 100%", func() bool {
		return d.editor.Menu().Files && s.Dirty() && s.SavePoint().Tracks[0].Volume == 0 &&
			s.Editor.Pattern().Tracks[0].Volume == 100
	})
	disk, err := storage.Load(path, s.Kit)
	if err != nil || !disk.Equal(s.SavePoint()) {
		d.t.Fatal("file missed the position during the drag", err)
	}
	d.perform("undo")
	d.wait("undo the whole drag", func() bool { return s.Editor.Pattern().Tracks[0].Volume == 79 })
	d.perform("undo")
	d.wait("restore the original volume", func() bool { return s.Editor.Pattern().Tracks[0].Volume == 80 })
	d.perform("save")
	d.wait("save the original volume", func() bool { return d.editor.Menu().Files && !s.Dirty() })
	checkExport(d.t, s, path)
}

// The g belongs to the selected part. The x arrives after the menu
// command, before AppKit can display the sheet. Cancel every sheet.
func TestAppKitFileInput(t *testing.T) {
	if !inAppKit(t) {
		return
	}
	d, s := showPattern(t)
	dir := filepath.Dir(s.Path)
	d.perform("window")
	path := d.file(s, dir, "saveAs", "json")
	d.tapOrder(s, path)
	d.volumeKeys(s, path)
	d.muteSaves(s, path)
	d.volumeDrag(s, path)
	d.perform("open between fader changes")
	checkDestination(t, dir, "open", d.check("sheet open", dir))
	d.cancelSheet("")
	if ride := s.Editor.Pattern().Tracks[0]; ride.Volume != 79 || ride.Muted {
		t.Fatalf("wanted only the change before Open, got %d%%, muted %v", ride.Volume, ride.Muted)
	}
	d.perform("undo")
	d.wait("restore the volume after Cancel", func() bool { return !s.Dirty() })
	checkExport(t, s, path)
	d.check("press", "Track 1 settings")
	// The click, the ghost and Open may all arrive while the
	// menu still describes the previous, unfocused part.
	d.perform("click type and open")
	checkDestination(t, dir, "open", d.check("sheet open", dir))
	d.cancelSheet("Track 1 notation")
	d.check("notation after Cancel", "X.x.x..g")
	d.check("field history", "Undo")
	d.wait("undo the click and edit", func() bool { return !s.Dirty() })
	d.perform("select all by key")
	d.perform("all steps selected")
	d.check("type after reader selection", "then Open")
	checkDestination(t, dir, "open", d.check("sheet open", dir))
	d.cancelSheet("Track 1 notation")
	d.check("selected step after Cancel", "X.g.x..")
	d.check("field history", "Undo")
	d.wait("undo the selected stroke", func() bool { return !s.Dirty() })
	d.check("selected notation", "x")
	// The next keyboard check starts with a caret after the last rest.
	d.perform("click notation margin")
	d.perform("select all by key")
	d.perform("all steps selected")
	for _, step := range []struct{ title, sheet string }{
		{"Open…", "open"}, {"Save As…", "json"}, {"Export MIDI…", "mid"},
		{"Export WAV…", "wav"}, {"Export Overview…", "svg"},
	} {
		d.check("file whilst typing", step.title)
		d.check("sheet "+step.sheet, dir)
		d.cancelSheet("Track 1 notation")
		if got := s.Editor.Pattern().Tracks[0].Notation(); got != "g" {
			t.Fatalf("notation after cancelling %s was %q", step.title, got)
		}
		d.check("notation after Cancel", "g")
		d.check("field history", "Undo")
		d.wait("restore seven steps", func() bool { return !s.Dirty() })
		d.perform("all steps selected")
	}
	// Return before the first change of focus has reached the window.
	// The next key must still replace the selected part.
	d.perform("return to notation via Mute")
	d.perform("all steps selected")
	// Save on a named pattern leaves the field active. Check both the
	// last stroke and its Undo on disk in the temporary folder.
	for _, step := range []struct{ action, notes string }{
		{"file whilst typing", "g"}, {"undo before Save", "X.x.x.."},
	} {
		d.check(step.action, "Save")
		d.wait("save "+step.notes, func() bool {
			return d.editor.Menu().Files && !s.Dirty() && s.Editor.Pattern().Tracks[0].Notation() == step.notes
		})
		checkExport(t, s, path)
	}
	d.perform("all steps selected")
	d.readerSaves(s, path, "notation", 127)
	d.readerSaves(s, path, "mute", 123)
	d.check("undo after Save", "Save")
	d.wait("Undo after saving the ghost", func() bool {
		return d.editor.Menu().Files && s.Dirty() && s.SavePoint().Tracks[0].Notation() == "g" &&
			s.Editor.Pattern().Tracks[0].Notation() == "X.x.x.."
	})
	d.perform("all steps selected")
	d.check("field history", "Redo")
	d.wait("redo the saved ghost", func() bool { return !s.Dirty() })
	checkExport(t, s, path)
	t.Log("Save kept the ghost on disk through an immediate Undo and Redo")
	// Cycle the single ghost to a rest, then the rest to a stroke.
	// In both cases the next typed ghost must stay out of the file.
	for _, step := range []struct{ focus, saved string }{
		{"focused", "."}, {"unfocused", "x"},
	} {
		if step.focus == "unfocused" {
			d.check("press", "Track 1 settings")
			d.check("press", "Track 1 settings")
		}
		d.check("pad save and type", step.focus)
		d.wait("Save before typing "+step.saved+"g", func() bool {
			return d.editor.Menu().Files && s.Dirty() && s.SavePoint().Tracks[0].Notation() == step.saved &&
				s.Editor.Pattern().Tracks[0].Notation() == step.saved+"g"
		})
		d.check("notation after Save", step.saved+"g")
		d.check("field history", "Undo")
		d.wait("undo just the typed ghost", func() bool { return !s.Dirty() })
		checkExport(t, s, path)
	}
	d.check("press", "Track 1 mute")
	d.wait("mute before Save", func() bool { return s.Dirty() && s.Editor.Pattern().Tracks[0].Muted })
	d.perform("save before reader replacement")
	d.wait("save the mute before the ghost", func() bool {
		saved := s.SavePoint().Tracks[0]
		return d.editor.Menu().Files && s.Dirty() && saved.Muted && saved.Notation() == "x" &&
			s.Editor.Pattern().Tracks[0].Notation() == "g"
	})
	d.check("field history", "Undo")
	d.wait("undo just the reader replacement", func() bool { return !s.Dirty() })
	checkExport(t, s, path)
	d.perform("save before unmute")
	d.wait("save the ghost before unmuting", func() bool {
		saved, live := s.SavePoint().Tracks[0], s.Editor.Pattern().Tracks[0]
		return d.editor.Menu().Files && s.Dirty() && saved.Muted && saved.Notation() == "g" &&
			!live.Muted && live.Notation() == "g"
	})
	d.check("focus", "Track 1 mute")
	d.perform("undo")
	d.wait("undo just the unmute", func() bool { return !s.Dirty() })
	checkExport(t, s, path)
	// Command-S while typing into a knob must include both digits,
	// even without a Return or a separate press on Apply.
	d.check("press", "Track 1 Make my own")
	d.check("press", "Track 1 Bright Stick 96 %")
	d.perform("save typed Stick")
	d.wait("save 40% Stick", func() bool {
		return d.editor.Menu().Files && !s.Dirty() && s.Editor.Pattern().Tracks[0].Sound.Knobs.Stick == 0.4
	})
	checkExport(t, s, path)
	d.close()
}

// A change of selection can still be waiting for Gio when the drummer
// types and saves. Check both a focused field and a button as the source.
func (d *macWindow) readerSaves(s *app.Session, path, start string, bpm int) {
	t := d.t
	t.Helper()
	focus := func() {
		if start == "mute" {
			d.check("set focus", "Track 1 mute")
			d.check("focus", "Track 1 mute")
		}
	}
	focus()
	d.check("save between reader selections", start)
	d.wait("save step five before the next selection", func() bool {
		return d.editor.Menu().Files && s.Dirty() && s.SavePoint().Tracks[0].Notation() == "X.x.g.." &&
			s.Editor.Pattern().Tracks[0].Notation() == "X.x.gx.."
	})
	d.check("field history", "Undo")
	d.wait("undo just the stroke after Save", func() bool { return !s.Dirty() })
	checkExport(t, s, path)
	d.check("undo before Save", "Save")
	d.wait("restore the original seven steps", func() bool {
		return d.editor.Menu().Files && !s.Dirty() && s.Editor.Pattern().Tracks[0].Notation() == "X.x.x.."
	})
	checkExport(t, s, path)
	d.check("select all by key", "step five")
	d.perform("all steps selected")
	focus()
	d.check("save tempo and return to notation", start)
	d.wait("save tempo before the ghost", func() bool {
		saved := s.SavePoint()
		return d.editor.Menu().Files && s.Dirty() && saved.BPM == bpm && saved.Tracks[0].Notation() == "X.x.x.." &&
			s.Editor.Pattern().Tracks[0].Notation() == "X.g.x.."
	})
	d.perform("notation caret")
	d.check("field history", "Undo")
	d.wait("keep the saved tempo", func() bool { return !s.Dirty() && s.Editor.Pattern().BPM == bpm })
	checkExport(t, s, path)
	d.check("select all by key", "step three")
	d.perform("all steps selected")
}

func showPattern(t *testing.T) (*macWindow, *app.Session) {
	t.Helper()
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
	return showWindow(t, w, v, kit), s
}

func TestAppKitWindow(t *testing.T) {
	if !inAppKit(t) {
		return
	}
	d, s := showPattern(t)
	dir, v, kit := filepath.Dir(s.Path), d.editor, s.Kit
	clean := func() bool { return !s.Dirty() && len(s.Editor.Pattern().Tracks) == 4 }
	added := func() bool { return s.Dirty() && len(s.Editor.Pattern().Tracks) == 5 }

	d.perform("window")
	d.perform("delay unknown")
	s.Player.ReportOutput(256, 256)
	d.perform("delay known")
	s.Player.ReportOutput(256, -1)
	d.perform("delay unknown")
	d.check("press", "Metronome")
	d.perform("count only")
	for _, length := range []string{"1 bar", "2 bars", "Off"} {
		if length == "Off" {
			d.perform("always click")
		}
		d.check("press", "Count-in length · "+length)
	}
	d.perform("restore click")
	// Advance the in-memory output by a beat at a time. AppKit should
	// count with the click, then keep numbering past the first bar.
	d.check("press", "Play")
	beat := make([]float32, 60*s.Player.Rate()/s.Editor.Pattern().BPM)
	d.wait("first count-in click", func() bool {
		s.Player.Render(beat[:256])
		return s.Player.State().Playing
	})
	for _, place := range []string{
		"Count-in 1", "Count-in 2", "Count-in 3", "Count-in 4",
		"Beat 1", "Beat 2", "Beat 3", "Beat 4", "Beat 5",
	} {
		d.check("live beat", place)
		s.Player.Render(beat)
	}
	d.perform("stop")
	d.wait("stop after count-in", func() bool { return !v.Menu().Playing && clean() })
	s.Player.Render(beat[:256])
	d.check("press", "Metronome")
	d.wait("restore metronome", func() bool { return s.Practice == app.DefaultPractice() && clean() })
	d.check("press", "Play")
	d.wait("reader Play", func() bool { return v.Menu().Playing })
	d.stopFromReader()
	d.wait("stop before editing", func() bool { return !v.Menu().Playing && clean() })
	d.check("set focus", "Track 1 mute")
	d.check("focus", "Track 1 mute")
	d.perform("hold Space")
	d.perform("Tab")
	d.check("focus", "Track 1 solo")
	d.perform("repeat Space")
	d.wait("held Space over Solo", func() bool {
		if !clean() || v.Menu().Playing {
			t.Fatal("held Space followed focus from Mute to Solo or started playback")
		}
		return true
	})
	d.perform("fresh Space")
	d.wait("Solo after release", func() bool {
		track := s.Editor.Pattern().Tracks[0]
		return track.Solo && !track.Muted && !v.Menu().Playing
	})
	d.perform("undo")
	d.wait("undo Solo", clean)
	d.perform("controls")
	d.wait("tempo adjustment", func() bool { return s.Editor.Pattern().BPM == 101 })
	d.perform("reset tempo")
	d.wait("undo tempo", clean)
	// Command-Z leaves the slider focused. Repeat the change and Undo
	// entirely through the public accessibility client.
	if d.checkClient("increment", "100 BPM") {
		d.wait("accessibility increment", func() bool { return s.Editor.Pattern().BPM == 101 })
		if !d.checkClient("undo", "101 BPM") {
			t.Fatal("lost access to the tempo after the first client action")
		}
		d.wait("accessibility Undo", func() bool { return clean() && s.Editor.Pattern().BPM == 100 })
		d.check("set focus", "Track 1 step 1:")
		for _, step := range []music.Step{music.Accent, music.Ghost, music.Rest, music.Stroke} {
			next := step.Next()
			d.check("focus", "Track 1 step 1: "+step.Name())
			if !d.checkClient("press step", step.Name()+" · Change to "+next.Name()) {
				t.Fatal("lost access to the first step")
			}
			d.wait("cycle first step", func() bool { return s.Editor.Pattern().Tracks[0].Cell.At(0) == next })
		}
		d.check("focus", "Track 1 step 1: accent")
		if !clean() {
			t.Fatal("four pad presses did not restore the starter")
		}
	}
	d.perform("move track")
	d.wait("move down", func() bool { return s.Editor.Pattern().Index(1) == 1 })
	d.perform("move back")
	d.wait("move up", clean)
	d.perform("check position")
	if d.checkClient("move down", "1 of 4") {
		d.wait("move down through accessibility", func() bool { return s.Editor.Pattern().Index(1) == 1 })
		if !d.checkClient("move up", "2 of 4") {
			t.Fatal("lost access to the moved track")
		}
		d.wait("move up through accessibility", clean)
		if !d.checkClient("position", "1 of 4") {
			t.Fatal("lost access to the restored track")
		}
		if !d.checkClient("open volume", "80 %") {
			t.Fatal("lost access to track volume")
		}
		d.wait("volume field", func() bool {
			for _, item := range v.AccessItems() {
				if item.Focused && item.Role == "editor" && item.Label == "Edit Track 1 volume" {
					return true
				}
			}
			return false
		})
		d.perform("insert volume")
		d.wait("filter volume through text input", func() bool { return s.Editor.Pattern().Tracks[0].Volume == 73 })
		d.perform("undo inserted volume")
		d.wait("restore selected volume", clean)
		if !d.checkClient("type volume", "80") {
			t.Fatal("lost access to the selected volume")
		}
		d.wait("replace volume", func() bool { return s.Editor.Pattern().Tracks[0].Volume == 51 })
		if !d.checkClient("undo volume", "51") {
			t.Fatal("lost access to the edited volume")
		}
		d.wait("undo volume", clean)
	}
	d.check("press", "Track 1 settings")
	// Click past the last rest and type before the next redraw, both
	// on entering notation and with all seven steps already selected.
	clickAndType := func() {
		t.Helper()
		d.perform("click and type ghost")
		d.wait("ghost note after the last rest", func() bool {
			row := s.Editor.Pattern().Tracks[0]
			return row.Cell == "X.x.x..g" && row.Error == ""
		})
		d.check("field history", "Undo")
		d.wait("undo the eighth step", clean)
	}
	clickAndType()
	d.perform("select all by key")
	d.perform("all steps selected")
	d.check("field history", "Undo")
	d.perform("all steps selected")
	d.perform("type ghost")
	d.wait("replace by key", func() bool {
		row := s.Editor.Pattern().Tracks[0]
		return row.Cell == "g" && row.Error == ""
	})
	for _, trial := range []struct {
		action string
		cell   music.Cell
	}{
		{"undo and type accent", "X"},
		{"left and type accent", "X.x.x.X."},
		{"select rest and type accent", "X.x.x.X"},
		{"select all and type accent", "X"},
	} {
		if trial.action != "undo and type accent" {
			d.perform("click notation margin")
		}
		d.perform(trial.action)
		d.wait(trial.action, func() bool {
			row := s.Editor.Pattern().Tracks[0]
			return row.Cell == trial.cell && row.Error == ""
		})
		d.check("field history", "Undo")
		d.wait("restore seven steps", clean)
		if trial.cell == "X" {
			d.perform("all steps selected")
		}
	}
	clickAndType()
	d.perform("select all by key")
	d.perform("all steps selected")
	selectedTempo := func() bool {
		for _, item := range v.AccessItems() {
			if item.Focused && item.Role == "editor" && item.Label == "Master tempo" {
				return clean() && item.Value == "100" && item.Selection == (ui.TextRange{Start: 0, End: 3})
			}
		}
		return false
	}
	for _, action := range []string{"click and type tempo", "finish notation and type tempo", "press and type tempo"} {
		switch action {
		case "finish notation and type tempo":
			// A ghost and Undo belong to the notation. Only the
			// digits after the reader press should reach tempo.
			d.perform("click notation margin")
			d.perform("select all by key")
			d.perform("all steps selected")
		case "press and type tempo":
			// Leave the text field, then press the number through
			// accessibility and type before the next redraw.
			d.check("set focus", "Track 1 mute")
			d.check("focus", "Track 1 mute")
			d.check("set focus", "Master tempo")
			d.check("focus", "Master tempo")
		}
		d.perform(action)
		d.wait(action, func() bool {
			p := s.Editor.Pattern()
			return p.BPM == 127 && p.Tracks[0].Notation() == "X.x.x.."
		})
		d.check("undo typed tempo", "127")
		d.wait("restore selected tempo", selectedTempo)
	}
	d.perform("type after reader tempo")
	d.wait("add a zero to the reader's tempo", func() bool { return s.Editor.Pattern().BPM == 200 })
	d.check("undo typed tempo", "200")
	d.wait("undo just the zero", func() bool { return s.Editor.Pattern().BPM == 20 })
	d.check("undo typed tempo", "20")
	d.wait("undo the reader's tempo", selectedTempo)
	d.check("type after reader selection", "from tempo")
	d.wait("leave incomplete tempo and type a ghost", func() bool {
		p := s.Editor.Pattern()
		return p.BPM == 100 && p.Tracks[0].Notation() == "X.g.x.."
	})
	d.perform("notation caret")
	d.check("field history", "Undo")
	d.wait("undo the ghost after leaving tempo", clean)
	d.check("selected notation", "x")
	d.perform("type notation")
	d.wait("notation error", func() bool {
		row := s.Editor.Pattern().Tracks[0]
		return row.Notation() == "x?x" && row.Cell == "X.x.x.." && row.Error != ""
	})
	issue := s.Editor.Pattern().Tracks[0].Error
	d.check("notation error", issue)
	d.closeSettingsByKey()
	d.perform("retired notation")
	d.checkClient("closed warning", "Track 1 notation · "+issue)
	d.perform("undo")
	d.wait("undo notation", clean)
	d.check("press", "Track 1 settings")
	d.check("reopened notation", "X.x.x..")
	if d.checkClient("focus notation", "") {
		d.wait("notation keyboard focus", func() bool { return v.Menu().Text && clean() })
		if !d.checkClient("notation help", music.SpokenNotationKey) {
			t.Fatal("lost access after requesting focus on notation")
		}
	}
	d.perform("select notation")
	d.check("selected notation", "x")
	client := d.checkClient("replace stroke", "X.x.x..")
	if !client {
		d.perform("replace notation")
	}
	d.wait("ghost note", func() bool { return s.Editor.Pattern().Tracks[0].Cell == "X.g.x.." })
	d.perform("notation caret")
	if client {
		if !d.checkClient("select ghost", "X.g.x..") {
			t.Fatal("lost access to notation after replacing the selected stroke")
		}
		d.check("selected notation", "g")
	}
	d.perform("close then edit")
	d.check("press", "Track 1 settings")
	d.check("reopened notation", "X.g.x..")
	d.perform("retired notation")
	d.check("reopened notation", "X.g.x..")
	d.closeSettingsByKey()
	d.perform("undo")
	d.wait("undo ghost note", clean)

	d.check("press", "Track 1 settings")
	for _, start := range []string{"button", "all steps", "via mute"} {
		if start != "button" {
			d.perform("click notation margin")
			d.perform("select all by key")
			d.perform("all steps selected")
		}
		d.check("type after reader selection", start)
		d.wait("keyboard replacement of the selected stroke", func() bool {
			return s.Editor.Pattern().Tracks[0].Notation() == "X.g.x.."
		})
		d.perform("notation caret")
		d.check("field history", "Undo")
		d.wait("undo keyboard replacement", clean)
		d.check("selected notation", "x")
	}
	d.check("press", "Close track settings")

	const draft = "x🥁e\u0301X"
	d.check("press", "Track 1 settings")
	d.check("paste draft", draft)
	d.wait("pasted draft", func() bool {
		row := s.Editor.Pattern().Tracks[0]
		return row.Notation() == draft && row.Cell == "X.x.x.." && row.Error != ""
	})
	d.perform("select draft")
	d.check("selected draft", "🥁e\u0301")
	if !d.checkClient("repair draft", draft) {
		d.perform("repair draft")
	}
	repaired := func() bool {
		row := s.Editor.Pattern().Tracks[0]
		return row.Cell == "x.X" && row.Error == ""
	}
	d.wait("repair pasted draft", repaired)
	d.check("field history", "Undo")
	d.wait("undo in focused field", func() bool {
		row := s.Editor.Pattern().Tracks[0]
		return row.Notation() == draft && row.Cell == "x.X" && row.Error != ""
	})
	d.check("selected draft", "🥁e\u0301")
	d.check("field history", "Redo")
	d.wait("redo in focused field", repaired)
	d.check("press", "Close track settings")
	d.perform("retired notation")
	d.perform("undo")
	d.wait("undo repair", clean)

	// A full field releases Gio's copy of the input. The reader must
	// still be able to select the final character, including after Redo.
	d.check("press", "Track 1 settings")
	full := strings.Repeat("x", 255) + "🥁"
	fullDraft := func() bool {
		row := s.Editor.Pattern().Tracks[0]
		return row.Notation() == full && row.Cell == "X.x.x.." && row.Error != ""
	}
	d.perform("fill notation")
	d.wait("clipped draft", fullDraft)
	d.perform("select last character")
	d.perform("last character visible")
	d.check("field history", "Undo")
	d.wait("undo full draft", clean)
	d.check("field history", "Redo")
	d.wait("redo full draft", fullDraft)
	d.perform("last character visible")
	d.check("field history", "Undo")
	d.wait("original steps", clean)

	// Preserve both sides of a null character on paste and replacement.
	// Deleting just that character restores the original seven steps.
	for _, step := range []struct{ action, draft string }{
		{"paste null", "X.\x00x.."}, {"replace null", "X.x\x00.x.."},
	} {
		d.perform(step.action)
		d.wait(step.action, func() bool {
			row := s.Editor.Pattern().Tracks[0]
			return row.Notation() == step.draft && row.Cell == "X.x.x.." && row.Error != ""
		})
	}
	d.perform("delete null")
	d.wait("original steps", clean)
	d.check("press", "Close track settings")
	d.perform("retired notation")

	d.perform("light")
	d.wait("light appearance", func() bool { return d.look == light })
	d.perform("dark")
	d.wait("dark appearance", func() bool { return d.look == dark })
	d.file(s, dir, "open", "open")
	pattern := d.file(s, dir, "saveAs", "json")
	d.file(s, dir, "saveAs", "cancel")
	wav := d.file(s, dir, "wav", "wav")
	d.recording(s, dir, pattern, wav)
	d.cancelExport(dir)
	d.file(s, dir, "midi", "mid")
	d.file(s, dir, "svg", "svg")

	d.perform("play")
	d.wait("playback", func() bool { return v.Menu().Playing })
	d.perform("overview link")
	// setAccessibilityFocused queues a Gio action. Let the window
	// publish its new focus before the client asks which item has it.
	d.check("focus", "Show the overview")
	if !d.checkClient("overview", "") {
		d.perform("overview")
	}
	d.check("focus", "Cycle overview")
	d.check("overview summary", "42 beats, 4 tracks, 52 limb meetings, no limb conflicts.")
	// Advance the in-memory player to its first beat. Press Follow
	// directly from the second page, without first focusing it by Tab.
	block := make([]float32, 256)
	d.wait("first beat", func() bool {
		s.Player.Render(block)
		return s.Player.State().Playing
	})
	for _, step := range []struct{ button, before string }{
		{"Next beats", "Beats 1–14 of 42"},
		{"Follow playhead", "Beats 15–28 of 42"},
	} {
		d.check("beat range", step.before)
		if !d.checkClient(step.button, step.before) {
			d.check("press", step.button)
		}
		d.check("focus", "Next beats")
	}
	d.check("beat range", "Beats 1–14 of 42")
	// Both warnings lead to the same heading. Only a checked score
	// can show a conflict count and the steps behind it.
	showLimbs := func(label, heading string) {
		t.Helper()
		d.check("set focus", label)
		d.check("focus", label)
		if !d.checkClient("limb notice", label) {
			d.check("press", label)
		}
		d.check("focus", heading)
		if !v.Menu().Playing {
			t.Fatal("following the limb warning stopped playback")
		}
	}
	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 103 })
	showLimbs("Limbs not checked", "Cycle overview · A track has its own tempo.")
	d.check("cycle time", "Tempo changed while playing. Realigns every 1050 beats after the next Play.")
	d.perform("undo")
	d.wait("undo independent tempo", func() bool { return v.Menu().Playing && clean() })

	// Replace the pedal by a hand stroke and check the complete AX text.
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(kit[instrument.HiHat][2]) })
	showLimbs("9 limb conflicts", "Cycle overview")
	d.check("cycle time", "42 beats")
	d.check("overview summary", "42 beats, 4 tracks, 52 limb meetings, 9 limb conflicts.")
	for i, step := range []string{"conflict", "next conflict"} {
		d.wait(step, func() bool {
			return s.Conflict == i && s.Advice.Reason != "" && s.Advice.Steps != "" && s.Advice.Suggestion != ""
		})
		text := s.Advice.Reason + " " + s.Advice.Steps + " " + s.Advice.Suggestion
		d.check("conflict", text)
		if i == 0 {
			if !d.checkClient("next conflict", text) {
				d.check("press", "Next conflict")
			}
		} else {
			d.check("focus", "Next conflict")
			client := d.checkClient("conflict", text)
			d.perform("open")
			checkDestination(t, dir, "open", d.check("sheet open", dir))
			d.cancelSheet("Next conflict")
			d.check("focus", "Next conflict")
			if client && !d.checkClient("conflict after cancel", text) {
				t.Fatal("lost access to Next conflict after Cancel")
			}
			d.wait("retired Next conflict", func() bool {
				if s.Conflict != i || s.Advice.Text != text || s.Editor.Pattern().BPM != 100 || !v.Menu().Playing {
					t.Fatal("opening the sheet or pressing the retired button changed the editor")
				}
				return true
			})
		}
	}
	d.perform("undo")
	d.wait("undo conflict", func() bool { return v.Menu().Playing && clean() })
	d.perform("stop")
	d.wait("stop playback", func() bool {
		s.Player.Render(block)
		return !v.Menu().Playing && !s.Player.State().Playing
	})
	d.perform("new")
	d.wait("new instrument", added)
	d.perform("undo")
	d.wait("undo instrument", clean)
	d.perform("redo")
	d.wait("redo instrument", added)
	for _, action := range []string{"quit", "minimise and quit"} {
		d.perform(action)
		d.wait("quit question", func() bool { return v.Menu().Locked && !v.CloseApproved })
		d.perform("locked")
		d.perform("escape")
		d.wait("keep editing", func() bool { return !v.Menu().Locked && added() })
	}
	d.perform("undo")
	d.wait("undo before close", clean)
	d.window.Option(gio.Size(ui.MinWidth, ui.MinHeight))
	d.perform("scroll top")
	d.perform("scroll down")
	d.perform("scroll back")
	d.perform("scroll restored")
	if d.checkClient("page down", "") {
		if !d.checkClient("page back", "") || !d.checkClient("page restored", "") {
			t.Fatal("lost access to the compact scrollbar")
		}
	}
	d.wait("clean after scrolling", clean)
	// At capacity, Add and New Instrument are disabled. The last track
	// and the overview can be in separate layouts on either side of them.
	s.Editor.Begin()
	for i := len(s.Editor.Pattern().Tracks); i < document.MaxTracks; i++ {
		if !s.Editor.Add(kit) {
			t.Fatal("could not fill the last track")
		}
	}
	s.Editor.End()
	d.check("set focus", "Open pattern")
	d.check("focus", "Open pattern")
	d.perform("Shift-Tab")
	d.check("focus", "Next conflict")
	d.check("set focus", "Cycle overview")
	d.check("focus", "Cycle overview")
	d.perform("Shift-Tab")
	d.check("focus", "Track 16 settings")
	d.perform("Tab")
	d.check("focus", "Cycle overview")
	d.perform("undo")
	d.wait("undo extra tracks", clean)
	if s.Path != pattern || s.Editor.Pattern().BPM != 100 || v.Menu().Playing {
		t.Fatal("expected the stopped, saved 100 BPM pattern")
	}
	d.perform("play adjust save and close")
	d.waitClosed()
	if s.Editor.Pattern().BPM != 101 {
		t.Fatal("closing lost the tempo change")
	}
	checkExport(t, s, pattern)
	t.Log("Read back 101 BPM after requesting Save and close together through AppKit")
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
