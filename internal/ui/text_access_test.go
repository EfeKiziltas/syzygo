package ui

import (
	"testing"
	"unicode/utf8"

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

// AppKit keeps its own insertion point between redraws. Gio ends
// composition inside each insertion, then sends the updated selection.
func (w *testWindow) typeBeforeRedraw() func(string) {
	r := w.router.EditorState().Selection.Range
	return func(text string) {
		at := min(r.Start, r.End) + utf8.RuneCountInString(text)
		w.router.Queue(key.EditEvent{Range: r, Text: text},
			key.CompositionEvent{Start: -1, End: -1}, key.SelectionEvent{Start: at, End: at})
		r = key.Range{Start: at, End: at}
	}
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

func TestTypeAcrossReaderPress(t *testing.T) {
	for _, action := range []string{"press", "Undo then press", "Save then press"} {
		t.Run(action, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			line := w.accessItem(t, "editor", "Track 1 notation")
			w.assisted(line.ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			tempo := w.accessItem(t, "slider", "Master tempo")
			insert := w.typeBeforeRedraw()
			end := key.CompositionEvent{Start: -1, End: -1}
			want, saved := line.Value, line.Value
			switch action {
			case "Undo then press":
				insert("g")
				w.queueShortcut("Z", key.ModShortcut)
			case "Save then press":
				insert("g")
				w.queueShortcut("S", key.ModShortcut)
				insert("x")
				want, saved = "gx", "g"
			}
			// No intermediate redraw. The reader explicitly ends
			// composition before the first digit arrives.
			w.QueueAccess(AccessAction{ID: tempo.ID, Action: "press", FromField: line.ID})
			w.router.Queue(end)
			insert("127")
			for range 4 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			if got := disk.Tracks[0].Notation(); got != saved || disk.BPM != 100 {
				t.Fatalf("saved %q at %d, want %q at 100", got, disk.BPM, saved)
			}
			p := s.Editor.Pattern()
			if got := p.Tracks[0].Notation(); got != want || p.BPM != 127 || !s.Dirty() {
				t.Fatalf("editing %q at %d, want %q at 127", got, p.BPM, want)
			}
			w.shortcut("Z", key.ModShortcut)
			p = s.Editor.Pattern()
			if p.BPM != 100 || p.Tracks[0].Notation() != want || s.Dirty() != (want != saved) {
				t.Fatal("Undo changed more than the tempo")
			}
		})
	}
}

func TestReaderReturnsFromTempo(t *testing.T) {
	for _, redraw := range []string{"none", "after press", "after Save", "after selection"} {
		t.Run(redraw, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			line := w.accessItem(t, "editor", "Track 1 notation")
			w.assisted(line.ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			insert := w.typeBeforeRedraw()
			draw := func(at string) {
				if redraw == at {
					w.frame()
					insert = w.typeBeforeRedraw()
				}
			}
			end := key.CompositionEvent{Start: -1, End: -1}
			tempo := w.accessItem(t, "slider", "Master tempo")
			w.QueueAccess(AccessAction{ID: tempo.ID, FromField: line.ID, Action: "press"})
			w.router.Queue(end)
			draw("after press")
			insert("127")
			w.queueShortcut("S", key.ModShortcut)
			draw("after Save")
			// AppKit still has the original notation field while Gio
			// turns the tempo slider into an editor.
			w.QueueAccess(AccessAction{ID: line.ID, FromField: line.ID, Action: "select",
				Before: line.Value, Selection: TextRange{2, 3}})
			w.router.Queue(end)
			draw("after selection")
			insert("g")
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			if disk.BPM != 127 || disk.Tracks[0].Notation() != line.Value {
				t.Fatalf("saved %q at %d, want the original notes at 127", disk.Tracks[0].Notation(), disk.BPM)
			}
			f := w.accessItem(t, "editor", "Track 1 notation")
			if !f.Focused || f.Value != "X.g.x.." || !s.Dirty() {
				t.Fatal("lost the ghost after Save", f)
			}
			w.shortcut("Z", key.ModShortcut)
			if s.Dirty() || !disk.Equal(s.Editor.Pattern()) {
				t.Fatal("Undo changed more than the ghost")
			}
		})
	}
}

func TestTypingBetweenReaderEdits(t *testing.T) {
	for _, step := range []struct{ action, saved, live, undo string }{
		{"keep typing", "X.x.x..", "gx", "X.x.x.."},
		{"stale selection", "g", "gx", "g"},
		{"second selection", "X.x.g..", "X.x.gx..", "X.x.g.."},
		{"set text", "g", "x...", "..."},
		{"undo first", "X.x.x..", "X.x.x..", "X.x.x.."},
	} {
		t.Run(step.action, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			line := w.accessItem(t, "editor", "Track 1 notation")
			w.assisted(line.ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			insert := w.typeBeforeRedraw()
			reader := func(action string, step int) {
				w.QueueAccess(AccessAction{ID: line.ID, FromField: line.ID, Action: action,
					Before: line.Value, Selection: TextRange{step - 1, step}, Value: "..."})
				w.router.Queue(key.CompositionEvent{Start: -1, End: -1})
			}
			if step.action == "second selection" || step.action == "undo first" {
				reader("select", 5)
			}
			insert("g")
			if step.action == "undo first" {
				w.queueShortcut("Z", key.ModShortcut)
			} else if step.action != "keep typing" {
				w.queueShortcut("S", key.ModShortcut)
			}
			// The range still describes the seven original steps. Accept
			// it only if Undo has already restored those exact notes.
			if step.action == "set text" {
				reader("set", 1)
			} else {
				reader("select", 3)
			}
			if step.action != "undo first" {
				insert("x")
			}
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			if got := disk.Tracks[0].Notation(); got != step.saved {
				t.Fatalf("saved %q, want %q", got, step.saved)
			}
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			if f := field(); f.Value != step.live || !f.Focused {
				t.Fatalf("editing %+v, want %q", f, step.live)
			}
			if step.action == "undo first" {
				if got := field().Selection; got != (TextRange{2, 3}) {
					t.Fatal("expected step three selected", got)
				}
				return
			}
			w.shortcut("Z", key.ModShortcut)
			if f := field(); f.Value != step.undo || s.Dirty() != (step.undo != step.saved) {
				t.Fatalf("after Undo %+v, want %q", f, step.undo)
			}
		})
	}
}

func TestLeaveNotationAfterReaderSelection(t *testing.T) {
	for _, k := range []key.Name{key.NameTab, key.NameEscape} {
		t.Run(string(k), func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			w.assisted(w.accessItem(t, "slider", "Master tempo").ID, "press", "")
			tempo := w.accessItem(t, "editor", "Master tempo")
			line := w.accessItem(t, "editor", "Track 1 notation")
			w.insertRune('9')
			w.QueueAccess(AccessAction{
				ID: line.ID, FromField: tempo.ID, Action: "select", Before: line.Value,
				Selection: TextRange{2, 3},
			})
			w.router.Queue(key.CompositionEvent{Start: -1, End: -1},
				key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "g"},
				key.SelectionEvent{Start: 2, End: 2})
			w.queueShortcut(k, 0)
			for range 5 {
				w.frame()
			}
			if got := w.accessItem(t, "editor", "Track 1 notation"); got.Focused || got.Value != "X.g.x.." {
				t.Fatal("expected to leave the line after editing the selected step", got)
			}
			if w.number != nil || w.session.Editor.Pattern().BPM != 100 {
				t.Fatal("an incomplete tempo change should leave the original speed")
			}
			if k == key.NameTab {
				w.wantFocus(t, "1/limbEither hand")
			} else if !w.router.Source().Focused(idleInput{}) {
				t.Fatal("Escape did not leave the field")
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
