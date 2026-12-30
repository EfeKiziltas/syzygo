package ui

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func TestCancelRestoresInput(t *testing.T) {
	for _, method := range []string{"Escape", "mouse", "reader", "Return"} {
		t.Run(method, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.EnableAccess(true)
			w.frame()
			oldPad := w.controls["1/step0"]
			w.queueShortcut("O", key.ModShortcut)
			w.frame()
			cancel := w.accessItem(t, "button", "Cancel")
			oldPad.Click()
			switch method {
			case "Escape":
				w.queueShortcut(key.NameEscape, 0)
				// These arrived while the file dialog still covered the pads.
				w.queueShortcut("S", key.ModShortcut)
				w.queueShortcut(key.NameSpace, 0)
			case "mouse":
				b := cancel.Bounds
				w.queueClick((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary, 0)
			case "reader":
				w.QueueAccess(AccessAction{ID: cancel.ID, Action: "press"})
				w.frame()
			case "Return":
				w.focusButton(t, "file.cancel")
				w.queueShortcut(key.NameReturn, 0)
			}
			w.frame()
			if w.modalOpen() || w.session.Dirty() || w.session.WantPlay || w.busy {
				t.Fatal("input reached a covered control or left the dialog open")
			}
			b := w.accessItem(t, "button", "Track 1 step 1:").Bounds
			w.click((b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary)
			if notes := w.session.Editor.Pattern().Tracks[0].Notation(); notes != "g.x.x.." {
				t.Fatal("first click after Cancel", notes)
			}
		})
	}
}

func TestTypeOnReturnFromFileDialog(t *testing.T) {
	for _, kind := range []string{"path", "sheet"} {
		t.Run(kind, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.NativePanels(kind == "sheet")
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			w.assisted(field().ID, "focus", "")
			w.router.Queue(key.SelectionEvent{Start: 3, End: 6})
			w.frame()
			w.shortcut("O", key.ModShortcut)
			if kind == "sheet" {
				request, ok := w.TakePanel()
				if !ok {
					t.Fatal("missing Open sheet")
				}
				w.AnswerPanel(request.ID, "", nil)
			} else {
				w.queueShortcut(key.NameEscape, 0)
			}
			w.frame()
			f := field()
			if !f.Focused || !w.Menu().Text || f.Selection != (TextRange{3, 6}) {
				t.Fatal("selection after Cancel", f.Focused, w.Menu().Text, f.Selection)
			}
			// The next edit uses the selection published to the input method.
			r := w.router.EditorState().Selection.Range
			w.router.Queue(key.EditEvent{Range: r, Text: "g"}, key.SelectionEvent{Start: 4, End: 4})
			w.frame()
			if got := field(); got.Value != "X.xg." || got.Selection != (TextRange{4, 4}) {
				t.Fatal("first edit after Cancel", got.Value, got.Selection)
			}
			w.shortcut("Z", key.ModShortcut)
			if got := field(); got.Value != "X.x.x.." || got.Selection != (TextRange{3, 6}) {
				t.Fatal("undo after Cancel", got.Value, got.Selection)
			}
		})
	}
}

func TestLabCancelThenNew(t *testing.T) {
	w := labWindow(t)
	w.activate(t, "lab/rename")
	w.queueShortcut(key.NameEscape, 0)
	w.frame()
	w.shortcut("N", key.ModShortcut)
	if w.chooser == nil || w.chooser.mode != newInstrument || w.lab.work.Current.Dirty() {
		t.Fatal("lost the next shortcut after cancelling Rename")
	}
}

func TestCancelKeepsEditing(t *testing.T) {
	for _, name := range []string{"editor", "Sound Lab"} {
		t.Run(name, func(t *testing.T) {
			var w *testWindow
			if name == "editor" {
				w = window(t, 1000, 736)
				w.activate(t, "2/mute")
			} else {
				w = labWindow(t)
				w.activate(t, "lab/rename")
				w.router.Queue(key.EditEvent{Range: key.Range{End: 6}, Text: "Ghost"}, key.SelectionEvent{Start: 5, End: 5})
				w.shortcut(key.NameReturn, 0)
			}
			for _, method := range []string{"window", "menu", "keyboard"} {
				w.shortcut("Q", key.ModShortcut)
				if !w.confirmClose {
					t.Fatal(method, "missed fresh Quit")
				}
				// A repeat of the request that opened the question must not
				// override Keep editing, including when its key is still down.
				switch method {
				case "window":
					w.WindowClose()
					w.queueShortcut(key.NameEscape, 0)
				case "menu":
					w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "quit"})
					w.controls[keepEditingID].Click()
				case "keyboard":
					w.router.Queue(key.Event{Name: "Q", Modifiers: key.ModShortcut, State: key.Press})
					w.queueShortcut(key.NameEscape, 0)
				}
				w.frame()
				if method == "keyboard" {
					w.keyPair("Q", key.ModShortcut, 0, true)
				}
				w.frame()
				if w.modalOpen() || w.CloseApproved || w.busy {
					t.Fatal(method, "replayed Quit after Cancel")
				}
			}
			if w.lab == nil {
				if !w.session.Dirty() || !w.session.Editor.Pattern().Tracks[1].Muted {
					t.Fatal("lost mute edit")
				}
			} else if !w.lab.work.Current.Dirty() || w.lab.work.Current.Row().Sound.Name != "Ghost" {
				t.Fatal("lost sound name")
			}
		})
	}
}

func TestCancelAfterReaderFocus(t *testing.T) {
	for _, kind := range []string{"path", "sheet"} {
		t.Run(kind, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.NativePanels(kind == "sheet")
			w.focusButton(t, "1/solo")
			mute := w.accessItem(t, "checkbox", "Track 1 mute")
			w.readerText(AccessAction{ID: mute.ID, Action: "focus"})
			w.queueShortcut("O", key.ModShortcut)
			for range 4 {
				w.frame()
			}
			if kind == "sheet" {
				panel, ok := w.TakePanel()
				if !ok || !panel.Open {
					t.Fatal("lost Open")
				}
				w.AnswerPanel(panel.ID, "", nil)
			} else {
				w.accessItem(t, "button", "Cancel")
				w.queueShortcut(key.NameEscape, 0)
			}
			w.frame()
			if got := w.accessItem(t, "checkbox", "Track 1 mute"); !got.Focused || got.Selected {
				t.Fatal("expected Mute focused and off after Cancel", got)
			}
		})
	}
}

func TestCancelSheetBeforeRedraw(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.NativePanels(true)
	w.focusButton(t, "play")
	play := w.controls["play"]
	previous := w.accessItem(t, "button", "Play")
	w.queueShortcut("O", key.ModShortcut)
	w.frame()
	sheet, ok := w.TakePanel()
	if !ok || len(w.AccessItems()) != 0 {
		t.Fatal("missing sheet or uncovered controls")
	}
	// No idle frame while the sheet was on screen. Neither the old
	// button nor its reader ID may start playback when it disappears.
	play.Click()
	w.AnswerPanel(sheet.ID, "", nil)
	w.QueueAccess(AccessAction{ID: previous.ID, Action: "press"})
	w.frame()
	fresh := w.accessItem(t, "button", "Play")
	if fresh.ID == previous.ID || !fresh.Focused || w.session.WantPlay {
		t.Fatal("restored a stale action or lost focus", fresh.ID, fresh.Focused, w.session.WantPlay)
	}
	w.frame()
	if w.session.WantPlay {
		t.Fatal("delivered a late reader press")
	}
	w.shortcut(key.NameReturn, 0)
	if !w.session.WantPlay {
		t.Fatal("missed fresh Play")
	}
}
