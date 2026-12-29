package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func TestCharacterLocations(t *testing.T) {
	for _, size := range []image.Point{{X: 820, Y: 480}, {X: 1200, Y: 820}} {
		w := window(t, size.X, size.Y)
		w.EnableAccess(true)
		w.frame()
		w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
		field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
		original := field()
		m := original.Text
		if m == nil || m.Visible != (TextRange{0, 7}) || len(m.Positions) != 8 {
			t.Fatalf("missing positions at %v: %+v", size, m)
		}
		for i, p := range m.Positions {
			if p.Caret.Empty() || !p.Caret.Add(original.Bounds.Min).In(original.Bounds) {
				t.Fatalf("caret %d outside field at %v: %v", i, size, p.Caret)
			}
			if i == 7 {
				break
			}
			if r := p.Character; r.Empty() || r.Min.X != p.Caret.Min.X || r.Max.X != m.Positions[i+1].Caret.Min.X {
				t.Fatalf("step %d outside its caret boundaries: %v", i+1, p)
			}
		}
		// Querying a glyph must give the same answer as Gio's pointer
		// router, including the field padding and the scrolled row.
		r := m.Positions[2].Character.Add(original.Bounds.Min)
		w.click(r.Min.X+1, (r.Min.Y+r.Max.Y)/2, pointer.ButtonPrimary)
		if f := field(); !f.Focused || f.Selection != (TextRange{2, 2}) || f.Text != m {
			t.Fatalf("click at %v missed step 3 or rebuilt an unchanged map: %+v", r, f)
		}
		w.TakeAccess()
		w.frame()
		if _, ok := w.TakeAccess(); ok {
			t.Fatal("republished unchanged field")
		}
		// Moving to a display with twice the pixel density leaves the
		// same character selected at the same logical coordinates.
		w.size = size.Mul(2)
		w.frameAtScale(2)
		w.frameAtScale(2)
		f := field()
		if f.Text == nil || f.Text == m || f.Selection != (TextRange{2, 2}) {
			t.Fatalf("lost the caret or reused the old geometry at 2x: %+v", f)
		}
		scaled := f.Text.Positions[2].Character
		base := m.Positions[2].Character
		if d := scaled.Min.Sub(base.Min.Mul(2)); d.X < -2 || d.X > 2 || d.Y < -2 || d.Y > 2 || scaled.Dx() <= base.Dx() {
			t.Fatalf("scaled character %v, original %v", scaled, base)
		}
	}
}

func TestClickBeyondLastNote(t *testing.T) {
	for _, size := range []image.Point{{X: 820, Y: 480}, {X: 1200, Y: 820}} {
		w := window(t, size.X, size.Y)
		w.EnableAccess(true)
		w.frame()
		w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
		field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
		for _, value := range []string{"X.x.x..", ""} {
			if value == "" {
				w.assisted(field().ID, "set", "")
				w.shortcut(key.NameEscape, 0)
			}
			b := field().Bounds
			w.click(b.Max.X-15, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary)
			if f := field(); !f.Focused || f.Value != value || f.Selection != (TextRange{len(value), len(value)}) {
				t.Fatal("click after the last note missed the field", size, f)
			}
			w.shortcut("Z", key.ModShortcut)
			if field().Value != "X.x.x.." || w.session.Dirty() {
				t.Fatal("the opening notation changed", field())
			}
		}
	}
}

func TestFieldMargins(t *testing.T) {
	w := window(t, 1200, 820)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	f := field()
	b := f.Bounds
	x := b.Min.X + f.Text.Positions[2].Caret.Min.X
	mid := (b.Min.Y + b.Max.Y) / 2
	for _, click := range []struct{ x, y, caret int }{
		{b.Max.X - 3, mid, 7},
		{b.Min.X + 3, mid, 0},
		{x, b.Min.Y + 3, 2},
		{x, b.Max.Y - 3, 2},
	} {
		w.click(click.x, click.y, pointer.ButtonPrimary)
		if f := field(); !f.Focused || f.Selection != (TextRange{click.caret, click.caret}) {
			t.Fatalf("press at (%d,%d) missed caret %d: %+v", click.x, click.y, click.caret, f)
		}
		w.shortcut(key.NameEscape, 0)
	}
	// Start in the text, then Shift-click the right padding.
	w.click(x, mid, pointer.ButtonPrimary)
	w.queueClick(b.Max.X-3, mid, pointer.ButtonPrimary, key.ModShift)
	w.frame()
	w.frame()
	if f := field(); !f.Focused || f.Selection != (TextRange{2, 7}) {
		t.Fatal("Shift-click lost the start of the selection", f)
	}
	if w.session.Dirty() {
		t.Fatal("placing the caret changed the score")
	}
}

// Queue the press and edit without letting the desktop see the new
// selection until both events have reached the same frame.
func TestClickBeforeTyping(t *testing.T) {
	end := TextRange{7, 7}
	for _, tc := range []struct {
		name  string
		want  string
		caret int
		undo  TextRange
	}{
		{"first click", "X.x.x..g", 8, end},
		{"inside line", "X.xg.x..", 4, TextRange{3, 3}},
		{"right margin", "X.x.x..g", 8, end},
		{"shift click", "g", 1, TextRange{0, 7}},
		{"type first", "gX.x.x..", 8, TextRange{}},
		{"after Escape", "X.x.x..g", 8, end},
		{"from tempo", "X.xg.x..", 4, TextRange{3, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			tempo, at := 100, 0
			typeAt := func(s string) {
				w.router.Queue(key.EditEvent{Range: key.Range{Start: at, End: at}, Text: s})
				at += len(s)
				w.router.Queue(key.SelectionEvent{Start: at, End: at})
			}
			f := field()
			x := f.Bounds.Max.X - 20
			var mods key.Modifiers
			switch tc.name {
			case "first click":
				typeAt("x") // This letter belongs to no field.
			case "from tempo":
				w.activate(t, "tempo")
				w.shortcut(key.NameEnd, 0)
				w.router.Queue(key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Press},
					key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Release})
				at = 3
				typeAt("1-27") // Select All belongs to tempo, which rejects the minus sign.
				tempo = 127
				x = f.Bounds.Min.X + f.Text.Positions[3].Caret.Min.X
			default:
				w.assisted(f.ID, "focus", "")
				w.shortcut(key.NameHome, 0)
				switch tc.name {
				case "inside line":
					x = f.Bounds.Min.X + f.Text.Positions[3].Caret.Min.X
				case "right margin":
					x = f.Bounds.Max.X - 3
				case "shift click":
					mods = key.ModShift
				case "type first":
					typeAt("g")
				case "after Escape":
					w.router.Queue(key.Event{Name: key.NameEscape, State: key.Press},
						key.Event{Name: key.NameEscape, State: key.Release})
					w.frame() // Click on the very next frame.
				}
			}
			w.queueClick(x, (f.Bounds.Min.Y+f.Bounds.Max.Y)/2, pointer.ButtonPrimary, mods)
			if tc.name != "type first" {
				typeAt("g")
			}
			w.frame()
			w.frame()
			check := func(value string, want TextRange) {
				t.Helper()
				f := field()
				if !f.Focused || f.Value != value || f.Selection != want {
					t.Fatal("wanted", value, want, "got", f.Value, f.Selection, f.Focused)
				}
				if got := int(w.session.Editor.Pattern().BPM); got != tempo || w.number != nil {
					t.Fatal("expected tempo", tempo, "got", got)
				}
			}
			check(tc.want, TextRange{tc.caret, tc.caret})
			w.shortcut("Z", key.ModShortcut)
			check("X.x.x..", tc.undo)
		})
	}
}

func TestClickAfterDocumentEdit(t *testing.T) {
	for _, tc := range []struct{ edit, before string }{
		{"pad", "g.x.x.."},
		{"undo pad", "X.x.x.."},
		{"undo then click", "X.x.x.."},
		{"length", "X.x."},
	} {
		t.Run(tc.edit, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			w.assisted(field().ID, "focus", "")
			if tc.edit == "length" {
				w.activate(t, "1/length/value")
				w.router.Queue(key.EditEvent{Range: key.Range{End: 1}, Text: "4"}, key.SelectionEvent{Start: 1, End: 1})
			} else {
				pos := w.accessItem(t, "button", "Track 1 step 1:").Bounds
				w.queueClick((pos.Min.X+pos.Max.X)/2, (pos.Min.Y+pos.Max.Y)/2, pointer.ButtonPrimary, 0)
				w.frame()
				if tc.edit == "undo pad" || tc.edit == "undo then click" {
					w.frame()
					w.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press},
						key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Release})
					if tc.edit == "undo pad" {
						w.frame()
					}
				}
			}
			// Start editing before the line has caught up with the pattern.
			b := field().Bounds
			w.queueClick(b.Max.X-20, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary, 0)
			w.router.Queue(key.EditEvent{Text: "g"}, key.SelectionEvent{Start: 1, End: 1})
			w.frame()
			w.frame()
			check := func(want string) {
				t.Helper()
				f := field()
				row := w.session.Editor.Pattern().Tracks[0]
				if !f.Focused || f.Value != want || string(row.Cell) != want || row.Error != "" {
					t.Fatal("wanted", want, "got", f.Value, row.Cell, row.Error)
				}
			}
			check(tc.before + "g")
			w.shortcut("Z", key.ModShortcut)
			check(tc.before)
		})
	}
}

func TestIdleNotation(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.EditEvent{Text: " "},
		key.SelectionEvent{Start: 1, End: 1}, key.Event{Name: key.NameSpace, State: key.Release})
	w.frame()
	if w.Menu().Text || w.session.Dirty() || !w.session.WantPlay {
		t.Fatal("unfocused notation took Space")
	}
	w.accessItem(t, "button", "Stop")
	w.shortcut(key.NameSpace, 0)
	w.shortcut(key.NameTab, 0)
	if w.session.WantPlay || w.session.Dirty() {
		t.Fatal("Space failed to stop or changed the score")
	}
	w.wantFocus(t, "open")
}

func TestScrolledCharacterLocations(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	draft := strings.Repeat("X.x.", 60)
	id := field().ID
	w.assisted(id, "set", draft)
	at := func(i int) *TextLayout {
		w.QueueAccess(AccessAction{ID: id, Action: "select", Before: draft, Selection: TextRange{i, i}})
		for range 3 {
			w.frame()
		}
		f := field()
		if f.Selection.Start != i || f.Value != draft || f.Text == nil || len(f.Text.Positions) != len(draft)+1 {
			t.Fatalf("caret at %d: %+v", i, f)
		}
		if r := f.Text.Positions[i].Caret; r.Empty() || !r.Add(f.Bounds.Min).In(f.Bounds) {
			t.Fatalf("caret %d missing, visible range %+v", i, f.Text.Visible)
		}
		return f.Text
	}
	start := at(0)
	if start.Visible.Start != 0 || start.Visible.End >= len(draft) || !start.Positions[len(draft)-1].Character.Empty() {
		t.Fatal("expected clipped end", start.Visible)
	}
	end := at(len(draft))
	if end == start || end.Visible.End != len(draft) || end.Visible.Start <= 0 || !end.Positions[0].Character.Empty() {
		t.Fatal("expected clipped start", end.Visible)
	}
	b := field().Bounds
	near := len(draft) - 4
	w.click(b.Min.X+end.Positions[near].Caret.Min.X, b.Min.Y+2, pointer.ButtonPrimary)
	if f := field(); f.Selection != (TextRange{near, near}) {
		t.Fatal("misplaced the caret on a scrolled line", f)
	}
	if at(0).Visible != start.Visible || start.Positions[0].Character.Empty() {
		t.Fatal("scrolling changed an earlier snapshot")
	}
	w.assisted(id, "set", "")
	if f := field(); f.Text == nil || len(f.Text.Positions) != 1 || f.Text.Positions[0].Caret.Empty() || f.Text.Visible != (TextRange{}) {
		t.Fatalf("empty field lost insertion point: %+v", f.Text)
	}
}

func TestRepairPastedNotation(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	id := field().ID
	// Two characters occupy three runes and four UTF-16 code units.
	const draft = "x🥁e\u0301X"
	w.assisted(id, "set", draft)
	f := field()
	if f.Value != draft || f.Text == nil || f.Text.Visible != (TextRange{0, 5}) {
		t.Fatalf("pasted draft unavailable: %+v", f)
	}
	selectDraft := AccessAction{ID: id, Action: "select", Before: draft, Selection: TextRange{1, 4}}
	w.QueueAccess(selectDraft)
	w.frame()
	w.frame()
	f = field()
	if f.Selection != selectDraft.Selection || f.Text.Positions[1].Character.Empty() ||
		f.Text.Positions[2].Character.Union(f.Text.Positions[3].Character).Empty() {
		t.Fatalf("missing selection or bounds: %v %+v", f.Selection, f.Text.Positions)
	}
	if row := w.session.Editor.Pattern().Tracks[0]; row.Cell != "X.x.x.." || row.Error == "" {
		t.Fatal("pasted draft changed the playing pattern", row)
	}
	replace := selectDraft
	replace.Action, replace.Value = "replace", "."
	w.QueueAccess(replace)
	for range 3 {
		w.frame()
	}
	f = field()
	row := w.session.Editor.Pattern().Tracks[0]
	if f.Value != "x.X" || f.Selection != (TextRange{2, 2}) || string(row.Cell) != f.Value || row.Error != "" {
		t.Fatalf("expected a rest between two notes: %+v %+v", f, row)
	}
	w.shortcut("Z", key.ModShortcut)
	if f := field(); !f.Focused || f.Value != draft || f.Selection != selectDraft.Selection {
		t.Fatal("Undo lost the selected draft", f)
	}
	if row := w.session.Editor.Pattern().Tracks[0]; row.Cell != "x.X" || row.Error == "" {
		t.Fatal("Undo changed the last playable notes", row)
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if f := field(); !f.Focused || f.Value != "x.X" || f.Selection != (TextRange{2, 2}) {
		t.Fatal("Redo lost the insertion point", f)
	}
}
