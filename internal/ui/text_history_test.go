package ui

import (
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/widget"
)

func TestFocusResumedNotation(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	p := w.session.Editor.Pattern().Clone()
	p.Tracks[0].Type("X\nx")
	w.session.Restore(p, true)
	w.frame()
	w.activate(t, "1/sound")
	field := w.accessItem(t, "editor", "Track 1 notation")
	unchanged := func() {
		t.Helper()
		if !p.Equal(w.session.Editor.Pattern()) || w.session.AskOnQuit() {
			t.Fatal("resumed draft changed", w.session.Editor.Pattern().Tracks[0].Notation())
		}
	}
	w.assisted(field.ID, "focus", "")
	unchanged()
	w.assisted(field.ID, "set", "X?x")
	if !w.session.AskOnQuit() {
		t.Fatal("missed a real edit")
	}
	w.shortcut("Z", key.ModShortcut)
	unchanged()
	w.assisted(w.accessItem(t, "button", "Close track settings").ID, "press", "")
	if w.session.Editor.CanUndo() || !w.RequestClose() {
		t.Fatal("opening the draft recorded an edit or asked to discard it again")
	}
}

func TestOpeningTextIsNotAnEdit(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	w.assisted(field().ID, "focus", "")
	before := field()
	if !before.Focused || before.Value != "X.x.x.." {
		t.Fatal(before)
	}
	w.shortcut("Z", key.ModShortcut)
	if f := field(); !f.Focused || f.Value != before.Value || w.session.Dirty() {
		t.Fatalf("Undo cleared the opening notation: %q, dirty=%t", f.Value, w.session.Dirty())
	}
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 2, End: 3}, Text: "g"})
	w.shortcut("Z", key.ModShortcut)
	if f := field(); f.Value != before.Value || w.session.Dirty() {
		t.Fatal("Undo missed a simultaneous edit", f.Value)
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if f := field(); f.Value != "X.g.x.." || !f.Focused || !w.session.Dirty() {
		t.Fatal("Redo lost the real edit", f)
	}
	w.shortcut("Z", key.ModShortcut)
	w.shortcut("Z", key.ModShortcut)
	if f := field(); f.Value != before.Value || w.session.Dirty() || w.session.Editor.CanUndo() {
		t.Fatal("extra Undo crossed the opening value", f)
	}
	// A pad changes the notation outside this field. Its old Redo
	// must not overwrite the new steps.
	w.assisted(w.accessItem(t, "button", "Track 1 step 1: accent").ID, "press", "")
	after := field().Value
	w.assisted(field().ID, "focus", "")
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	w.shortcut("Z", key.ModShortcut)
	if f := field(); f.Value != after || after == before.Value {
		t.Fatal("history crossed an edit made with a pad", before.Value, after, f.Value)
	}
}

func TestUndoStaysWithTheField(t *testing.T) {
	check := func(w *testWindow, field *widget.Editor, replacement string) {
		t.Helper()
		initial := field.Text()
		caret, anchor := field.Selection()
		expect := func(want string) {
			t.Helper()
			if got := field.Text(); got != want || !w.router.Source().Focused(field) {
				t.Fatalf("got %q, expected focus on %q", got, want)
			}
		}
		w.shortcut("Z", key.ModShortcut)
		expect(initial)
		w.typeText(t, field, replacement)
		expect(replacement)
		w.shortcut("Z", key.ModShortcut)
		expect(initial)
		if i, j := field.Selection(); i != caret || j != anchor {
			t.Fatal("starting selection changed", i, j, caret, anchor)
		}
		w.shortcut("Z", key.ModShortcut|key.ModShift)
		expect(replacement)
		w.shortcut("Z", key.ModShortcut)
		w.typeText(t, field, "")
		w.shortcut("Z", key.ModShortcut|key.ModShift)
		expect("")
		w.shortcut("Z", key.ModShortcut)
		expect(initial)
	}
	w := window(t, 1200, 1020)
	w.activate(t, "tempo")
	check(w, &w.number.field, "124")
	w.shortcut(key.NameReturn, 0)
	if w.session.Dirty() {
		t.Fatal("tempo Undo left a document change")
	}
	w.menu("saveAs")
	check(w, &w.dialog.path, filepath.Join(t.TempDir(), "Ride.json"))
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/name")
	check(w, &w.chooser.field, "Çin")
}

// A redraw between digits must not turn a single tempo change into
// two Undo steps. A deliberate pause or cursor move starts a new edit.
func TestTypingAcrossFrames(t *testing.T) {
	for _, via := range []string{"typing", "pause", "cursor", "replace"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.activate(t, "tempo")
			e := &w.number.field
			w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "30"}, key.SelectionEvent{Start: 2, End: 2})
			w.frame()
			want := "30"
			switch via {
			case "typing":
				want = "100"
			case "pause":
				w.now = w.now.Add(time.Second)
			case "cursor":
				w.shortcut(key.NameLeftArrow, 0)
				w.shortcut(key.NameRightArrow, 0)
			}
			if via == "replace" {
				w.typeText(t, e, "301")
			} else {
				w.router.Queue(key.EditEvent{Range: key.Range{Start: 2, End: 2}, Text: "1"}, key.SelectionEvent{Start: 3, End: 3})
				w.frame()
			}
			w.shortcut("Z", key.ModShortcut)
			if got := e.Text(); got != want || strconv.Itoa(w.session.Editor.Pattern().BPM) != want {
				t.Fatal("Undo", got, "want", want)
			}
			w.shortcut("Z", key.ModShortcut|key.ModShift)
			if e.Text() != "301" || w.session.Editor.Pattern().BPM != 301 {
				t.Fatal("Redo lost part of the number")
			}
		})
	}
}

// The unfinished digit was visible at 100 BPM. Undo should restore
// that tempo as well as the digit, even if the field is then closed.
func TestUndoIncompleteTempo(t *testing.T) {
	w := window(t, 1000, 736)
	w.activate(t, "tempo")
	e := &w.number.field
	w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "9"}, key.SelectionEvent{Start: 1, End: 1})
	w.frame()
	w.now = w.now.Add(time.Second)
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "7"}, key.SelectionEvent{Start: 2, End: 2})
	w.frame()
	for range 2 {
		if got := w.session.Editor.Pattern().BPM; got != 97 || !w.number.valid {
			t.Fatal("expected 97 BPM", got)
		}
		w.shortcut("Z", key.ModShortcut)
		if got := w.session.Editor.Pattern().BPM; got != 100 || w.number.valid || e.Text() != "9" {
			t.Fatal("Undo left the wrong tempo", got, e.Text())
		}
		w.shortcut("Z", key.ModShortcut|key.ModShift)
	}
	w.shortcut("Z", key.ModShortcut)
	w.shortcut(key.NameReturn, 0)
	if w.number != nil || w.session.Dirty() || w.session.Editor.CanUndo() {
		t.Fatal("closing the incomplete field changed the pattern")
	}
}

func TestLastValidStepsBeforeMistake(t *testing.T) {
	for _, via := range []string{"typed", "pasted"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.activate(t, "1/sound")
			e := &w.rows[1].notation
			w.router.Source().Execute(key.FocusCmd{Tag: e})
			w.frame()
			w.shortcut("A", key.ModShortcut)
			const draft = "xg?"
			switch via {
			case "typed":
				// Separate keys with no redraw between them.
				r := w.router.EditorState().Selection.Range
				for i, note := range draft {
					next := key.Range{Start: i + 1, End: i + 1}
					w.router.Queue(key.EditEvent{Range: r, Text: string(note)}, key.SelectionEvent(next))
					r = next
				}
			case "pasted":
				w.shortcut("V", key.ModShortcut)
				if !w.router.ClipboardRequested() {
					t.Fatal("Paste did not request text")
				}
				w.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
					return io.NopCloser(strings.NewReader(draft))
				}})
			}
			w.frame()
			row := w.session.Editor.Pattern().Tracks[0]
			want := "X.x.x.."
			if via == "typed" {
				want = "xg"
			}
			if row.Draft != draft || row.Error == "" || string(row.Cell) != want {
				t.Fatal("wrong last valid part", row.Cell, row.Notation(), row.Error)
			}
			w.shortcut("Z", key.ModShortcut)
			if w.session.Dirty() || e.Text() != "X.x.x.." {
				t.Fatal("Undo should restore the selected part", e.Text())
			}
		})
	}
}

func TestUndoTypedPart(t *testing.T) {
	w := window(t, 1000, 736)
	w.activate(t, "1/sound")
	e := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: e})
	w.frame()
	w.shortcut("A", key.ModShortcut)
	for _, note := range []string{"g", "x", "."} {
		span := w.router.EditorState().Selection.Range
		next := min(span.Start, span.End) + 1
		w.router.Queue(key.EditEvent{Range: span, Text: note}, key.SelectionEvent{Start: next, End: next})
		w.frame()
	}
	w.shortcut("Z", key.ModShortcut)
	if e.Text() != "X.x.x.." || selection(e) != (TextRange{0, 7}) || w.session.Dirty() {
		t.Fatal("Undo should restore the selected part", e.Text(), selection(e))
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if e.Text() != "gx." || selection(e) != (TextRange{3, 3}) {
		t.Fatal("Redo should restore all three steps", e.Text(), selection(e))
	}
}

func TestRapidFieldHistory(t *testing.T) {
	w := window(t, 820, 480)
	w.activate(t, "tempo")
	e := &w.number.field
	w.typeText(t, e, "137")
	w.typeText(t, e, "173")
	for _, redo := range []bool{false, false, false, true, true, false} {
		mods := key.ModShortcut
		if redo {
			mods |= key.ModShift
		}
		w.router.Queue(key.Event{Name: "Z", Modifiers: mods, State: key.Press},
			key.Event{Name: "Z", Modifiers: mods, State: key.Release})
	}
	w.frame()
	if e.Text() != "137" || w.session.Editor.Pattern().BPM != 137 {
		t.Fatal("lost order across the first edit", e.Text())
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if e.Text() != "173" || w.session.Editor.Pattern().BPM != 173 {
		t.Fatal("lost Redo", e.Text())
	}
}

func TestUndoQuickReplacement(t *testing.T) {
	// Gio can report a selection and the edit that replaced it in a
	// single update. Undo should still highlight the restored steps.
	for _, tc := range []struct {
		name, before, after string
		caret               int
		selection           TextRange
	}{
		{"replace all", "X.x.x..", "g", 7, TextRange{0, 7}},
		{"same opening", "X.x.x..", "X", 7, TextRange{0, 7}},
		{"same rests", "....", ".", 2, TextRange{0, 4}},
		{"delete all", "X.x.x..", "", 7, TextRange{0, 7}},
		{"first step", "X.x.x..", ".x.x..", 0, TextRange{0, 1}},
		{"first of two rests", "X.x.x..", "X.x.x.", 5, TextRange{5, 6}},
		{"drum", "x🥁g", "xg", 1, TextRange{1, 2}},
		{"combining mark", "xe\u0301g", "xg", 1, TextRange{1, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.activate(t, "1/sound")
			e := &w.rows[1].notation
			w.router.Source().Execute(key.FocusCmd{Tag: e})
			w.frame()
			if e.Text() != tc.before {
				w.typeText(t, e, tc.before)
			}
			e.SetCaret(tc.caret, tc.caret)
			w.frame()
			press := func(name key.Name, mods key.Modifiers) {
				w.router.Queue(key.Event{Name: name, Modifiers: mods, State: key.Press}, key.Event{Name: name, Modifiers: mods, State: key.Release})
			}
			all := tc.selection == (TextRange{0, e.Len()})
			if all {
				press("A", key.ModShortcut)
			} else {
				press(key.NameRightArrow, key.ModShift)
			}
			if all && tc.after != "" {
				w.router.Queue(key.EditEvent{Range: key.Range{End: e.Len()}, Text: tc.after}, key.SelectionEvent{Start: 1, End: 1})
			} else {
				press(key.NameDeleteBackward, 0)
			}
			w.frame()
			next := selection(e)
			if e.Text() != tc.after || next.Start != next.End {
				t.Fatal("replacement", e.Text(), next)
			}
			w.shortcut("Z", key.ModShortcut)
			if e.Text() != tc.before || selection(e) != tc.selection {
				t.Fatal("restored", e.Text(), selection(e), "want", tc.selection)
			}
			w.shortcut("Z", key.ModShortcut|key.ModShift)
			if e.Text() != tc.after || selection(e) != next {
				t.Fatal("lost the caret on Redo", e.Text(), selection(e), next)
			}
		})
	}
}

func TestTypeStraightAfterSelectAll(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.activate(t, "1/sound")
	e := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: e})
	w.frame()
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	for _, caret := range []int{7, 0, 2} {
		e.SetCaret(caret, caret)
		w.frame()
		if pos := w.router.EditorState().Selection.Range; pos.Start != caret || pos.End != caret {
			t.Fatal("wrong initial position", pos)
		}
		// The desktop still has the last published insertion point.
		// Queue Select All and two typed steps before the next layout.
		w.router.Queue(
			key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Press},
			key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Release},
		)
		for i, note := range []string{"X", "."} {
			at := caret + i
			w.router.Queue(key.EditEvent{Range: key.Range{Start: at, End: at}, Text: note},
				key.SelectionEvent{Start: at + 1, End: at + 1})
		}
		w.frame()
		w.frame()
		if f := field(); f.Value != "X." || f.Selection != (TextRange{2, 2}) || !f.Focused {
			t.Fatal("inserted at the old caret", caret, f)
		}
		w.shortcut("Z", key.ModShortcut)
		if f := field(); f.Value != "X.x.x.." || f.Selection != (TextRange{0, 7}) || w.session.Dirty() {
			t.Fatal("lost the original selection", caret, f)
		}
	}
}

func TestUndoBeforeTyping(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.activate(t, "1/sound")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	w.assisted(field().ID, "focus", "")
	w.shortcut("A", key.ModShortcut)
	w.typeText(t, &w.rows[1].notation, "g")
	w.shortcut(key.NameEnd, 0)
	// Undo the ghost note and replace the original part in one frame.
	// The desktop still sees a single step.
	for _, name := range []key.Name{"Z", "A"} {
		w.router.Queue(key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Press},
			key.Event{Name: name, Modifiers: key.ModShortcut, State: key.Release})
	}
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "X"},
		key.SelectionEvent{Start: 2, End: 2})
	w.frame()
	w.frame()
	check := func(want string, span TextRange, dirty bool) {
		t.Helper()
		f := field()
		if !f.Focused || f.Value != want || f.Selection != span || w.session.Dirty() != dirty {
			t.Fatal("wanted", want, span, dirty, "got", f.Value, f.Selection, w.session.Dirty())
		}
	}
	check("X", TextRange{1, 1}, true)
	w.shortcut("Z", key.ModShortcut)
	check("X.x.x..", TextRange{0, 7}, false)
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	check("X", TextRange{1, 1}, true)
}

func TestTypeAfterFieldCommand(t *testing.T) {
	end := key.Range{Start: 7, End: 7}
	for _, tc := range []struct {
		name      string
		key       key.Name
		mods      key.Modifiers
		replace   key.Range
		want      string
		caret     int
		undo      string
		selection TextRange
	}{
		{"insert", key.NameLeftArrow, 0, end, "X.x.x.X.", 7, "X.x.x..", TextRange{6, 6}},
		{"overwrite", key.NameLeftArrow, key.ModShift, end, "X.x.x.X", 7, "X.x.x..", TextRange{6, 7}},
		{"delete", key.NameDeleteBackward, 0, end, "X.x.x.X", 7, "X.x.x.", TextRange{6, 6}},
		{"explicit range", key.NameLeftArrow, 0, key.Range{Start: 2, End: 3}, "X.X.x..", 3, "X.x.x..", TextRange{2, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := window(t, 820, 480)
			w.activate(t, "1/sound")
			e := &w.rows[1].notation
			w.router.Source().Execute(key.FocusCmd{Tag: e})
			e.SetCaret(e.Len(), e.Len())
			w.frame()
			at := tc.replace.Start + 1
			w.router.Queue(
				key.Event{Name: tc.key, Modifiers: tc.mods, State: key.Press},
				key.Event{Name: tc.key, Modifiers: tc.mods, State: key.Release},
				key.EditEvent{Range: tc.replace, Text: "X"},
				key.SelectionEvent{Start: at, End: at},
			)
			w.frame()
			w.frame()
			if e.Text() != tc.want || selection(e) != (TextRange{tc.caret, tc.caret}) {
				t.Fatal("typed", e.Text(), selection(e))
			}
			w.shortcut("Z", key.ModShortcut)
			if e.Text() != tc.undo || selection(e) != tc.selection {
				t.Fatal("Undo", e.Text(), selection(e))
			}
		})
	}
}

func TestFieldHistoryLimit(t *testing.T) {
	w := window(t, 820, 480)
	w.activate(t, "tempo")
	e := &w.number.field
	for i := 1; i <= 105; i++ {
		w.router.Queue(key.EditEvent{Range: key.Range{End: e.Len()}, Text: strconv.Itoa(100 + i)})
		w.frame()
	}
	for range 106 {
		w.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press})
	}
	w.frame()
	if e.Text() != "105" || w.session.Editor.Pattern().BPM != 105 {
		t.Fatal("expected to undo the last 100 values", e.Text())
	}
	w.typeText(t, e, "137")
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if e.Text() != "137" || len(w.number.history.entries) != 2 {
		t.Fatal("retained superseded entries", e.Text(), len(w.number.history.entries))
	}
}

func TestFullDraftHistory(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.activate(t, "1/sound")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	id := field().ID
	w.assisted(id, "focus", "")
	// Select All and the clipboard reply can reach Gio in one frame.
	w.shortcut("V", key.ModShortcut)
	if !w.router.ClipboardRequested() {
		t.Fatal("Paste did not request text")
	}
	want := strings.Repeat("x", 255) + "🥁"
	w.router.Queue(
		key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Press},
		key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Release},
		transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
			return io.NopCloser(strings.NewReader(want + strings.Repeat("g", 64<<10)))
		}},
	)
	w.frame()
	w.frame()
	full := func() {
		t.Helper()
		f := field()
		track := w.session.Editor.Pattern().Tracks[0]
		if !f.Focused || f.ID != id || f.Value != want || f.Selection != (TextRange{256, 256}) ||
			f.Text.Visible.End != 256 || track.Notation() != want || track.Cell != "X.x.x.." {
			t.Fatal("lost the draft, caret or playable notes", f, track)
		}
	}
	full()
	w.shortcut("Z", key.ModShortcut)
	if f := field(); f.Value != "X.x.x.." || f.Selection != (TextRange{0, 7}) || w.session.Dirty() {
		t.Fatal("Undo lost the original notes or selection", f)
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	full()
	w.shortcut(key.NameDeleteBackward, 0)
	if f := field(); f.Value != strings.Repeat("x", 255) || f.Selection != (TextRange{255, 255}) {
		t.Fatal("Backspace missed the last character", f)
	}
}
