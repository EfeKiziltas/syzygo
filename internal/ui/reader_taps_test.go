package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) tapLabel(t *testing.T, name string) {
	t.Helper()
	b := w.findLabel(t, name).Bounds
	p := b.Min.Add(b.Max).Div(2)
	w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
}

// The reader and the toolbar can both act while Gio is still
// displaying the previous field. Save belongs between those edits.
func TestReaderAndToolbar(t *testing.T) {
	for _, trial := range []string{"save first", "save last", "mute waiting", "save between", "undo first", "undo last"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1200, 1020)
			s := w.session
			want := w.saveStarter(t).Clone()
			w.EnableAccess(true)
			// Give Undo an earlier step whilst the ghost is still waiting.
			w.activate(t, "Faster")
			want.BPM++
			w.activate(t, "1/sound")
			w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			w.typeBeforeRedraw()("g")
			vol := w.accessItem(t, "slider", "Track 1 volume")
			lower := func() { w.readerText(AccessAction{ID: vol.ID, Action: "decrement"}) }
			if trial != "undo first" {
				want.Tracks[0].Type("g")
			}
			if trial != "save first" && trial != "undo last" {
				want.Tracks[0].Volume--
			}
			switch trial {
			case "save first":
				w.tapLabel(t, "Save pattern")
				lower()
			case "save last", "mute waiting":
				lower()
				w.tapLabel(t, "Track 1 mute")
				if trial == "mute waiting" {
					w.frame()
				}
				w.tapLabel(t, "Save pattern")
				want.Tracks[0].Muted = true
			case "save between":
				lower()
				w.tapLabel(t, "Save pattern")
				w.tapLabel(t, "Track 1 mute")
			case "undo first":
				w.tapLabel(t, "Undo")
				lower()
				w.tapLabel(t, "Save pattern")
			case "undo last":
				lower()
				w.tapLabel(t, "Undo")
				w.tapLabel(t, "Save pattern")
			}
			for range 8 {
				w.frame()
			}
			w.finishFile(t)
			p, err := storage.Load(s.Path, s.Kit)
			if err != nil || !p.Equal(want) || !s.SavePoint().Equal(want) {
				t.Fatal("toolbar saved the wrong edit", err)
			}
			live := want.Clone()
			switch trial {
			case "save first":
				live.Tracks[0].Volume--
			case "save between":
				live.Tracks[0].Muted = true
			}
			if !s.Editor.Pattern().Equal(live) || s.Dirty() == live.Equal(want) {
				t.Fatal("lost the live pattern or edited mark")
			}
			if s.Dirty() {
				w.shortcut("Z", key.ModShortcut)
				if s.Dirty() || !s.Editor.Pattern().Equal(want) {
					t.Fatal("Undo did not return to the saved pattern")
				}
			}
		})
	}
}

// Opening a sheet keeps earlier edits and blocks later ones. On a
// Mac the Export button still offers the three formats before the sheet.
func TestReaderAndFileButtons(t *testing.T) {
	for _, trial := range []string{"Save pattern", "Open pattern", "Export WAV, MIDI or SVG overview", "late marker"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.EnableAccess(true)
			w.NativePanels(true)
			w.frame()
			vol := w.accessItem(t, "slider", "Track 1 volume")
			lower := AccessAction{ID: vol.ID, Action: "decrement"}
			name := trial
			if trial == "late marker" {
				name = "Open pattern"
				lower.EndsText = true
				w.QueueAccess(lower)
				w.frame()
				w.router.Queue(key.CompositionEvent{Start: -1, End: -1})
			} else {
				w.readerText(lower)
			}
			w.tapLabel(t, name)
			w.readerText(lower)
			for range 8 {
				w.frame()
			}
			if level := w.session.Editor.Pattern().Tracks[0].Volume; level != 79 {
				t.Fatal("reader adjustment before or after the sheet", level)
			}
			title := "Save Pattern"
			switch name {
			case "Open pattern":
				title = "Open Pattern"
			case "Export WAV, MIDI or SVG overview":
				if _, ok := w.TakePanel(); ok || w.dialog == nil || !w.dialog.formats {
					t.Fatal("expected a choice of formats before the sheet")
				}
				w.activate(t, "file.MID")
				title = "Export MIDI"
			}
			panel, ok := w.TakePanel()
			if !ok || panel.Title != title {
				t.Fatal("expected", title, "got", panel.Title)
			}
			w.AnswerPanel(panel.ID, "", nil)
			w.frame()
			if w.dialog != nil || w.session.Editor.Pattern().Tracks[0].Volume != 79 {
				t.Fatal("Cancel should keep just the first change")
			}
			w.shortcut(key.NameSpace, 0)
			if !w.session.WantPlay {
				t.Fatal("mouse click did not free Space for playback")
			}
			w.Stop()
		})
	}
}

func TestReaderOpenFocus(t *testing.T) {
	for _, via := range []string{"shortcut", "reader"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.EnableAccess(true)
			w.NativePanels(true)
			w.frame()
			vol := w.accessItem(t, "slider", "Track 1 volume")
			open := w.accessItem(t, "button", "Open pattern")
			w.readerText(AccessAction{ID: vol.ID, Action: "decrement"})
			want := vol
			if via == "shortcut" {
				w.queueShortcut("O", key.ModShortcut)
			} else {
				w.readerText(AccessAction{ID: open.ID, Action: "press"})
				want = open
			}
			for range 8 {
				w.frame()
			}
			panel, ok := w.TakePanel()
			if !ok || !panel.Open {
				t.Fatal("expected an Open sheet")
			}
			w.AnswerPanel(panel.ID, "", nil)
			w.frame()
			if !w.accessItem(t, want.Role, want.Label).Focused {
				t.Fatal("expected focus on", want.Label)
			}
		})
	}
}

// Start typing at the reader's selection, before it appears on screen.
func (w *testWindow) replaceRide(t *testing.T) {
	t.Helper()
	f := w.accessItem(t, "editor", "Track 1 notation")
	w.readerText(AccessAction{ID: f.ID, Action: "select", Before: f.Value, Selection: TextRange{0, len(f.Value)}})
	w.typeBeforeRedraw()("g")
}

// The press has reached the button. The first digits can still be
// waiting for the tempo field when a click leaves it.
func (w *testWindow) enterTempo(t *testing.T) {
	t.Helper()
	tempo := w.accessItem(t, "slider", "Master tempo")
	w.readerText(AccessAction{ID: tempo.ID, Action: "press"})
	w.typeBeforeRedraw()("97")
	w.frame()
}

func TestReaderTypingThenSave(t *testing.T) {
	for _, field := range []string{"notation", "tempo"} {
		t.Run(field, func(t *testing.T) {
			w := window(t, 1200, 1020)
			w.EnableAccess(true)
			w.frame()
			want := w.saveStarter(t).Clone()
			w.activate(t, "Faster")
			want.BPM++
			w.activate(t, "1/sound")
			if field == "notation" {
				w.replaceRide(t)
				want.Tracks[0].Type("g")
			} else {
				w.enterTempo(t)
				w.tapLabel(t, "Track 1 mute")
				w.frame()
				want.BPM = 97
				want.Tracks[0].Muted = true
			}
			w.tapLabel(t, "Save pattern")
			for range 9 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil || !want.Equal(disk) || !want.Equal(s.Editor.Pattern()) || s.Dirty() {
				t.Fatal("earlier edits missing from file or editor", err)
			}
		})
	}
}

func TestReaderTypingBeforeDialog(t *testing.T) {
	for _, trial := range []string{"notation", "tempo", "cancel export"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1200, 1020)
			w.EnableAccess(true)
			w.NativePanels(trial == "cancel export")
			w.frame()
			w.activate(t, "1/sound")
			want := w.session.Editor.Pattern().Clone()
			if trial == "notation" {
				w.replaceRide(t)
				want.Tracks[0].Type("g")
			} else {
				w.enterTempo(t)
				want.BPM = 97
			}
			if trial == "cancel export" {
				w.tapLabel(t, "Export WAV, MIDI or SVG overview")
				w.queueShortcut(key.NameEscape, 0)
			} else {
				w.tapLabel(t, "Save pattern")
				w.typeBeforeRedraw()("kit4")
			}
			for range 9 {
				w.frame()
			}
			if !want.Equal(w.session.Editor.Pattern()) {
				t.Fatal("filename and pattern edits crossed")
			}
			if trial == "cancel export" {
				if w.dialog != nil {
					t.Fatal("Escape should cancel the format picker")
				}
			} else if w.dialog == nil || !strings.HasSuffix(w.dialog.path.Text(), "kit4") {
				t.Fatal("expected kit4 in the filename")
			}
		})
	}
}

// Gio can drop the end of composition if the old field has already
// lost focus. Finish the request once and let the window go idle.
func TestReaderWithoutTextMarker(t *testing.T) {
	w := window(t, 1200, 820)
	w.EnableAccess(true)
	w.expectWake(t, 0)
	vol := w.accessItem(t, "slider", "Track 1 volume")
	w.QueueAccess(AccessAction{ID: vol.ID, Action: "decrement", EndsText: true})
	w.frame()
	if at, ok := w.router.WakeupTime(); !ok || at.After(w.now) {
		t.Fatal("reader edit needs a redraw", at, ok)
	}
	w.frame()
	w.expectWake(t, 0)
	if got := w.session.Editor.Pattern().Tracks[0].Volume; got != 79 {
		t.Fatal("reader missed or repeated the adjustment", got)
	}
}
