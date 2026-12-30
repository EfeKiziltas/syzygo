package ui

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/lab"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

func labWindow(t *testing.T) *testWindow {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile("../instrument/kit.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "kit.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "instruments.json"), []byte(`{"version":1,"instruments":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := lab.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := &testWindow{size: image.Pt(1080, 690), now: time.Unix(1, 0), wake: make(chan struct{}, 1)}
	w.View = NewLab(s, func() {
		select {
		case w.wake <- struct{}{}:
		default:
		}
	})
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	w.Connect(new(player.Player), false)
	w.frame()
	w.frame()
	return w
}

func TestLabTypeAfterReaderPress(t *testing.T) {
	for _, when := range []string{"immediately", "after delivery"} {
		t.Run(when, func(t *testing.T) {
			w := labWindow(t)
			w.EnableAccess(true)
			w.frame()
			name := w.accessItem(t, "button", "Sound Lab rename sound Bright")
			w.QueueAccess(AccessAction{ID: name.ID, Action: "press"})
			if when == "after delivery" {
				w.frame()
			}
			w.router.Queue(key.EditEvent{Text: "Soft"}, key.SelectionEvent{Start: 4, End: 4})
			w.queueShortcut(key.NameReturn, 0)
			for range 3 {
				w.frame()
			}
			s := w.lab.work
			if w.chooser != nil || s.Current.Row().Sound.Name != "Soft" || !s.Current.Dirty() {
				t.Fatal("did not apply the new name", s.Current.Row().Sound.Name)
			}
			w.frame()
			w.wantFocus(t, "lab/rename")
			w.shortcut("Z", key.ModShortcut)
			if s.Current.Row().Sound.Name != "Bright" || s.Current.Dirty() {
				t.Fatal("Undo did not restore the clean sound")
			}
		})
	}
}

func TestLabBrowseAndPark(t *testing.T) {
	w := labWindow(t)
	s := w.lab.work
	if w.Title() != "My Ride — Sound Lab" || w.Menu().Locked || !w.Menu().SoundLab {
		t.Fatal(w.Title(), w.Menu())
	}
	if w.controls["lab/load"] != nil {
		t.Fatal("personal WAV controls in lab")
	}
	w.activate(t, "lab/new")
	w.activate(t, "choice/hi_hat")
	w.activate(t, "choice/hi_hat/9")
	if s.Current.Row().Sound.Note != 44 || s.Unsaved() != 0 {
		t.Fatal(s.Current.Row())
	}
	w.activate(t, "lab/add")
	w.activate(t, "choice/hi_hat/1")
	w.activate(t, "lab/name")
	w.inputChoice(t, "Soft Hats")
	first := s.Current
	if first.Row().Sound.Slot != 1 || !first.Dirty() {
		t.Fatal("no change")
	}
	w.shortcut("O", key.ModShortcut)
	w.activate(t, "lab/open/kick")
	if s.Current.Family != instrument.Kick || len(s.Parked) != 1 {
		t.Fatal("missing hat draft")
	}
	for _, id := range []string{"load", "name", "note", "add", "rename", "remove", "stroke"} {
		if w.controls["lab/"+id] != nil {
			t.Fatal("unexpected kit edit", id)
		}
	}
	old := s.Current.Row().Sound
	w.activate(t, "lab/preset")
	w.activate(t, "choice/ride")
	w.activate(t, "choice/ride/0")
	p := s.Current.Row().Sound
	if p.Name != old.Name || p.Note != old.Note || p.Stroke != old.Stroke || p.Design != s.Kit[instrument.Ride][0].Design {
		t.Fatal(p)
	}
	w.activate(t, "lab/duplicate")
	w.activate(t, "lab/stroke")
	if w.controls["choice/other"] != nil || w.controls["choice/ride"] != nil || w.controls["choice/kick/0"] == nil {
		t.Fatal("incompatible technique offered")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "lab/remove")
	w.activate(t, "lab/open")
	w.activate(t, fmt.Sprintf("lab/open/%d", first.Row().Made.ID))
	if s.Current != first || s.Current.Row().Name() != "Soft Hats" || s.Current.Row().Sound.Slot != 1 || s.Unsaved() != 2 {
		t.Fatal("wrong draft resumed")
	}
	w.WindowClose()
	w.frame()
	w.frame()
	if !w.confirmClose || w.CloseApproved || !w.Menu().Locked {
		t.Fatal("drafts lost without asking")
	}
	w.activate(t, "quit.cancel")
	if w.confirmClose || s.Unsaved() != 2 {
		t.Fatal("did not keep drafts")
	}
	w.shortcut("Q", key.ModShortcut)
	w.activate(t, "quit.discard")
	if !w.CloseApproved {
		t.Fatal("could not discard")
	}
}

func TestLabComparisonAndClipboard(t *testing.T) {
	w := labWindow(t)
	s := w.lab.work
	w.activate(t, "lab/groove")
	w.activate(t, "lab/kit")
	w.activate(t, "choice/hi_hat")
	w.activate(t, "choice/hi_hat/2")
	if !s.Groove || s.Heard().Hat != instrument.Open || !s.Side.Kit {
		t.Fatal(s.Side)
	}
	other := s.Side
	w.activate(t, "lab/note")
	w.activate(t, "choice/note/36")
	if s.Side != other {
		t.Fatal("MIDI changed comparison")
	}
	w.activate(t, "lab/code")
	mime, data, ok := w.router.WriteClipboard()
	if !ok || mime != "text/plain" || string(data) != lab.Code(s.Current.Row().Sound.Design) {
		t.Fatal("copied wrong sound", mime, string(data))
	}
	w.activate(t, "lab/own")
	if s.Side.Kit || s.Side.Family != instrument.HiHat {
		t.Fatal("changed backing")
	}
	w.activate(t, "lab/kit")
	if s.Side != other || w.chooser != nil {
		t.Fatal("lost A/B target")
	}
	w.activate(t, "lab/alone")
	w.shortcut(key.NameSpace, 0)
	if !w.Menu().Playing || s.Groove {
		t.Fatal("keyboard did not start pattern")
	}
	w.shortcut(key.NameSpace, 0)
	if w.Menu().Playing {
		t.Fatal("Space failed to stop")
	}
	w.Output(errors.New("disconnected"))
	w.frame()
	for _, id := range []string{"play", "lab/listen", "lab/groove", "lab/kit"} {
		if w.controls[id].enabled {
			t.Fatal("available without output", id)
		}
	}
	w.activate(t, "lab/name")
	w.inputChoice(t, "Test")
	if s.Current.Row().Name() != "Test" || !s.Current.Dirty() {
		t.Fatal("cannot edit offline")
	}
	w.Connect(new(player.Player), false)
	w.frame()
	if w.lab.audio.Playing() || w.session.Player.State().Requested {
		t.Fatal("reconnected playing")
	}
}

func TestLabLastDigitAndStaleDiscard(t *testing.T) {
	w := labWindow(t)
	s := w.lab.work
	id := fmt.Sprintf("lab/%d/seconds/value", s.Current.Row().Sound.ID)
	w.activate(t, id)
	w.router.Queue(key.EditEvent{Range: key.Range{End: w.chooser.field.Len()}, Text: "1.738"})
	w.WindowClose()
	w.frame()
	w.frame()
	if !w.confirmClose || w.CloseApproved || s.Current.Row().Sound.Knobs.Seconds != 1.738 {
		t.Fatal("lost final digit", s.Current.Row().Sound)
	}
	w.controls["quit.discard"].Click()
	s.Compare(lab.Comparison{Family: instrument.HiHat, Kit: true, Slot: 9})
	w.frame()
	if w.CloseApproved {
		t.Fatal("stale discard crossed a comparison")
	}
	w.frame()
	w.activate(t, id)
	w.typeText(t, &w.chooser.field, "invalid")
	w.WindowClose()
	w.frame()
	if w.chooser == nil || w.chooser.message == "" || w.CloseApproved {
		t.Fatal("invalid draft dropped")
	}
}

func TestLabSaveBeforeClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := labWindow(t)
		w.EnableAccess(true)
		w.frame()
		length := w.accessItem(t, "slider", "Sound Lab Bright Length")
		w.QueueAccess(AccessAction{ID: length.ID, Action: "decrement"})
		w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "save"})
		w.WindowClose()
		for range 3 {
			w.frame()
		}
		w.finishFile(t)
		s := w.lab.work
		if !w.CloseApproved || w.confirmClose || len(s.Supplied) != 1 || s.Current.Dirty() {
			t.Fatal("close overtook Save", w.CloseApproved, w.confirmClose, len(s.Supplied))
		}
		if got := s.Supplied[0].Sounds[0].Knobs.Seconds; got != 3.30 {
			t.Fatal("saved the wrong length", got)
		}
	})
}

func TestLabSaveDuringComparisonChange(t *testing.T) {
	w := labWindow(t)
	w.controls["lab/groove"].Click()
	w.menu("save")
	w.finishFile(t)
	s := w.lab.work
	if !s.Groove || len(s.Supplied) != 0 || !strings.Contains(w.alerts.text("Instruments"), lab.ErrChanged.Error()) {
		t.Fatal("Save crossed a change of comparison", w.alerts)
	}
}

func TestLabUndoAfterQuickEdit(t *testing.T) {
	for _, from := range []string{"menu", "button"} {
		t.Run(from, func(t *testing.T) {
			w := labWindow(t)
			d := w.lab.work.Current
			w.activate(t, "lab/duplicate")
			before := d.Row().Made
			w.controls["lab/duplicate"].Click()
			if from == "menu" {
				w.menu("undo")
			} else {
				w.activate(t, "undo")
			}
			if !d.Row().Made.Equal(before) || !d.Editor.CanRedo() {
				t.Fatal("Undo did not reverse just the second duplication")
			}
		})
	}
}

func TestLabParkDuringDrag(t *testing.T) {
	w := labWindow(t)
	a := w.lab.work.Current
	id := fmt.Sprintf("lab/%d/seconds", a.Row().Sound.ID)
	var b box
	for _, site := range w.nav.sites {
		if site.id == id {
			b = site.b
		}
	}
	if b.w == 0 {
		t.Fatal("missing knob")
	}
	point := func(x int) f32.Point { return f32.Pt(float32(x), float32(174+b.mid())) }
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: point(b.x + 14)})
	w.frame()
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: point(b.x + b.w - 20)})
	w.frame()
	if w.drag == nil {
		t.Fatal("not held")
	}
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: point(b.centre())})
	w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "open"})
	w.frame()
	w.frame()
	value := a.Row().Sound.Knobs.Seconds
	if value < 2.9 || value > 3.1 {
		t.Fatal("missed last drag", value)
	}
	w.activate(t, "lab/open/kick")
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: point(b.x + b.w - 4)})
	w.frame()
	if w.lab.work.Unsaved() != 1 || w.lab.work.Current.Dirty() {
		t.Fatal("late pointer edited another draft")
	}
	w.activate(t, "lab/open")
	w.activate(t, fmt.Sprintf("lab/open/%d", a.Row().Made.ID))
	if w.lab.work.Current != a || a.Row().Sound.Knobs.Seconds != value {
		t.Fatal("held value lost")
	}
}

// The save worker synthesises six sample rates. Use virtual time so
// a missing notification still times out, however long synthesis takes.
func TestLabStopAtSaveCompletion(t *testing.T) {
	for _, delivery := range []string{"same frame", "next frame"} {
		t.Run(delivery, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				stopAtSaveCompletion(t, delivery)
			})
		})
	}
}

func stopAtSaveCompletion(t *testing.T, delivery string) {
	w := labWindow(t)
	w.activate(t, "lab/new")
	w.activate(t, "choice/kick")
	w.activate(t, "choice/kick/0")
	w.menu("play")
	if !w.Menu().Playing {
		t.Fatal("playback was not requested")
	}
	// Wait for the worker's own notification, without collecting
	// the result or advancing the window yet.
	done := make(chan struct{}, 1)
	w.invalidate = func() {
		select {
		case done <- struct{}{}:
		default:
		}
	}
	w.controls["lab/save"].Click()
	w.frame()
	during := w.Menu()
	if !w.busy || !during.Playback || !during.Playing || during.Files {
		t.Fatal("missing Stop during save", during)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("no save result")
	}
	stop := MenuAction{Name: "play", Version: during.Version}
	if delivery == "next frame" {
		w.frame()
	}
	w.QueueMenu(stop)
	w.QueueMenu(MenuAction{Name: "save", Version: during.Version})
	w.frame()
	w.frame()
	if w.busy || w.modalOpen() || len(w.lab.work.Supplied) != 1 {
		t.Fatal("save lost or repeated", w.Menu())
	}
	if w.Menu().Playing || w.session.WantPlay || w.session.Player.Requested() {
		t.Fatal("save dropped Stop", during, w.Menu())
	}
	w.menu("play")
	w.QueueMenu(stop)
	w.frame()
	if !w.Menu().Playing {
		t.Fatal("old Stop interrupted a fresh Play")
	}
}

func TestLabStopBeforePendingKnob(t *testing.T) {
	w := labWindow(t)
	w.EnableAccess(true)
	w.menu("play")
	stop := AccessAction{ID: w.accessItem(t, "button", "Stop").ID, Action: "press"}
	length := w.accessItem(t, "slider", "Sound Lab Bright Length")
	for range 4 {
		w.QueueAccess(AccessAction{ID: length.ID, Action: "decrement"})
	}
	w.QueueAccess(stop)
	for range 6 {
		w.frame()
		if w.Menu().Playing || w.session.Player.Requested() || w.pendingKnob != nil {
			t.Fatal("delayed Stop or pending preview")
		}
	}
	if got := w.accessItem(t, "slider", length.Label).Value; got != fmt.Sprintf("%.2f s", length.Number-.04) {
		t.Fatal("lost a knob edit", got)
	}
	w.assisted(length.ID, "increment", "")
	if w.pendingKnob == nil {
		t.Fatal("fresh edit cannot preview")
	}
	w.menu("play")
	w.QueueAccess(stop)
	w.frame()
	w.frame()
	if !w.Menu().Playing {
		t.Fatal("old Stop interrupted another loop")
	}
}

func TestLabStopExpires(t *testing.T) {
	w := labWindow(t)
	w.menu("play")
	old := MenuAction{Name: "play", Version: w.Menu().Version}
	w.menu("open")
	if !w.Menu().Locked {
		t.Fatal("no Open question")
	}
	w.shortcut(key.NameEscape, 0)
	w.QueueMenu(old)
	w.frame()
	if w.Menu().Locked || !w.Menu().Playing {
		t.Fatal("old Stop crossed Open")
	}
	old.Version = w.Menu().Version
	w.Output(errors.New("disconnected"))
	w.frame()
	w.Connect(new(player.Player), false)
	w.frame()
	w.QueueMenu(old)
	w.frame()
	if w.Menu().Playing {
		t.Fatal("old Stop started replacement")
	}
	w.menu("play")
	w.QueueMenu(old)
	w.frame()
	if !w.Menu().Playing {
		t.Fatal("old Stop reached replacement")
	}
	w.menu("play")
	if w.Menu().Playing {
		t.Fatal("fresh Stop lost")
	}
}

func TestLabSaveWhilstPlaying(t *testing.T) {
	synctest.Test(t, saveWhilstPlaying)
}

func saveWhilstPlaying(t *testing.T) {
	w := labWindow(t)
	s := w.lab.work
	w.activate(t, "lab/new")
	w.activate(t, "choice/kick")
	w.activate(t, "choice/kick/0")
	w.activate(t, "play")
	w.activate(t, "lab/save")
	if !w.busy || !w.controls["play"].enabled || w.controls["lab/save"].enabled || !strings.Contains(w.activityText(), "six sample rates") {
		t.Fatal("no progress or Stop unavailable", w.busy, w.Menu(), w.activityText())
	}
	w.activate(t, "play")
	if w.Menu().Playing {
		t.Fatal("could not stop during save")
	}
	w.finishFile(t)
	if len(s.Supplied) != 1 || s.Unsaved() != 0 {
		t.Fatal(w.alerts)
	}
	w.activate(t, "lab/save")
	w.activate(t, "choice/number")
	w.finishFile(t)
	if s.Current.Row().Name() != "My Kick 2" || len(s.Supplied) != 2 {
		t.Fatal(w.alerts)
	}
	w.activate(t, "lab/removeApp")
	w.activate(t, "choice/remove")
	w.finishFile(t)
	if len(s.Supplied) != 1 {
		t.Fatal("remove failed")
	}
	w.activate(t, "lab/open")
	w.activate(t, fmt.Sprintf("lab/open/%d", s.Supplied[0].ID))
	w.activate(t, "lab/note")
	w.activate(t, "choice/note/49")
	w.activate(t, "lab/save")
	w.activate(t, "choice/replace")
	w.finishFile(t)
	if s.Supplied[0].Sounds[0].Note != 49 || s.Current.Dirty() {
		t.Fatal("replace failed", w.alerts)
	}
	w.WindowClose()
	w.frame()
	if !w.CloseApproved {
		t.Fatal("question after clean save")
	}
}

func (w *testWindow) activityText() string { return canvas{View: w.View}.activity() }

func TestLabWaitAndRetry(t *testing.T) {
	synctest.Test(t, waitAndRetry)
}

func waitAndRetry(t *testing.T) {
	w := labWindow(t)
	s := w.lab.work
	w.activate(t, "lab/new")
	w.activate(t, "choice/kick")
	w.activate(t, "choice/kick/0")
	id := fmt.Sprintf("lab/%d/level/value", s.Current.Row().Sound.ID)
	w.activate(t, id)
	w.inputChoice(t, "0")
	w.controls["lab/save"].Click()
	w.WindowClose()
	w.frame()
	if !w.busy || !w.closePending || w.CloseApproved {
		t.Fatal("closed during save")
	}
	w.finishFile(t)
	if w.CloseApproved || w.confirmClose || w.closePending || !s.Current.Dirty() || !strings.Contains(w.alerts.text("Instruments"), "too quiet") {
		t.Fatal("lost failed draft", w.alerts)
	}
	w.activate(t, "undo")
	w.controls["lab/save"].Click()
	w.WindowClose()
	w.frame()
	w.finishFile(t)
	if !w.CloseApproved || len(s.Supplied) != 1 {
		t.Fatal("clean write did not finish close", w.alerts)
	}
}

func TestLabChooserOnOpeningFrame(t *testing.T) {
	w := labWindow(t)
	w.EnableAccess(true)
	w.frame()
	for _, tc := range []struct {
		name  key.Name
		title string
	}{{"O", "Open instrument"}, {"N", "New instrument"}} {
		name := tc.name
		w.router.Queue(key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Press},
			key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Release})
		w.frame()
		w.accessItem(t, "text", tc.title)
		w.accessItem(t, "button", "Cancel")
		w.shortcut(key.NameEscape, 0)
		if w.chooser != nil {
			t.Fatalf("could not cancel %s", name)
		}
	}
}
