package ui

import (
	"testing"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Like a desktop input method, insert at the last selection sent to the
// window. A screen reader may already have asked to move that selection.
func (w *testWindow) insertRune(letter rune) {
	r := w.router.EditorState().Selection.Range
	at := min(r.Start, r.End) + 1
	w.router.Queue(key.EditEvent{Range: r, Text: string(letter)}, key.SelectionEvent{Start: at, End: at})
}

func TestTypeAfterReaderSelection(t *testing.T) {
	for _, start := range []string{
		"button", "all selected", "selection sent",
		"via mute", "mute focused", "focus returned", "two selections",
	} {
		t.Run(start, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			f := field()
			cmd := AccessAction{ID: f.ID, Action: "select", Before: f.Value, Selection: TextRange{0, 7}}
			if start == "button" {
				w.focusButton(t, "1/mute")
			} else {
				w.QueueAccess(cmd)
				w.frame()
				w.frame()
			}
			// A reader can move away from the notation, then back to
			// it before either field has published a new selection.
			if start == "two selections" {
				cmd.Selection = TextRange{4, 5}
				w.QueueAccess(cmd)
			}
			switch start {
			case "via mute", "mute focused", "focus returned", "two selections":
				id := w.accessItem(t, "checkbox", "Track 1 mute").ID
				w.QueueAccess(AccessAction{ID: id, Action: "focus"})
				if start == "mute focused" {
					w.frame()
				}
			}
			cmd.Selection = TextRange{2, 3}
			w.QueueAccess(cmd)
			if start == "selection sent" || start == "focus returned" {
				w.frame()
			}
			w.insertRune('g')
			w.queueShortcut("S", key.ModShortcut)
			w.frame()
			w.insertRune('x')
			for range 4 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			saved, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			if got := saved.Tracks[0].Cell; got != "X.g.x.." {
				t.Fatalf("saved %q, want X.g.x.. before the next letter", got)
			}
			if got := field(); got.Value != "X.gx.x.." || got.Selection != (TextRange{4, 4}) || !got.Focused || !s.Dirty() {
				t.Fatal("lost the next letter", got)
			}
			w.shortcut("Z", key.ModShortcut)
			if got := field(); got.Value != "X.g.x.." || s.Dirty() {
				t.Fatal("lost the saved ghost", got)
			}
			w.shortcut("Z", key.ModShortcut)
			if got := field(); got.Value != f.Value || got.Selection != cmd.Selection {
				t.Fatal("Undo did not select the original x", got)
			}
		})
	}
}

func TestTypeAfterReaderReplacement(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "slider", "Master tempo").ID, "press", "")
	field := func() AccessItem { return w.accessItem(t, "editor", "Master tempo") }
	f := field()
	// Replace 100 with 20, then add a zero on the keyboard. Both
	// changes precede the next frame and must have separate Undo steps.
	for _, action := range []string{"select", "replace"} {
		w.QueueAccess(AccessAction{ID: f.ID, Action: action, Before: f.Value, Selection: f.Selection, Value: "20"})
	}
	w.insertRune('0')
	for range 5 {
		w.frame()
	}
	if got := field(); got.Value != "200" || w.session.Editor.Pattern().BPM != 200 {
		t.Fatal("wrong digit", got)
	}
	w.shortcut("Z", key.ModShortcut)
	if got := field(); got.Value != "20" || got.Selection != (TextRange{2, 2}) {
		t.Fatal("lost the reader's change", got)
	}
	w.shortcut("Z", key.ModShortcut)
	if got := field(); got.Value != "100" || got.Selection != f.Selection {
		t.Fatal("lost the original tempo", got)
	}
}

func TestReaderAndExplicitReplacement(t *testing.T) {
	for _, test := range []string{"stale request", "correction"} {
		t.Run(test, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			f := w.accessItem(t, "editor", "Track 1 notation")
			w.assisted(f.ID, "focus", "")
			cmd := AccessAction{ID: f.ID, Action: "select", Before: f.Value, Selection: TextRange{2, 3}}
			if test == "stale request" {
				cmd.Before = "g"
			}
			w.QueueAccess(cmd)
			if test == "correction" {
				w.frame()
			}
			// Replace the rest on step two, independently of the selection.
			w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 2}, Text: "g"}, key.SelectionEvent{Start: 2, End: 2})
			for range 4 {
				w.frame()
			}
			if got := w.session.Editor.Pattern().Tracks[0].Cell; got != "Xgx.x.." {
				t.Fatal("wrong step", got)
			}
		})
	}
}
