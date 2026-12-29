package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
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
	pos := f32.Pt(float32(b.Max.X-3), float32(mid))
	w.router.Queue(
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: pos},
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary, Modifiers: key.ModShift},
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos, Modifiers: key.ModShift},
	)
	w.frame()
	w.frame()
	if f := field(); !f.Focused || f.Selection != (TextRange{2, 7}) {
		t.Fatal("Shift-click lost the start of the selection", f)
	}
	if w.session.Dirty() {
		t.Fatal("placing the caret changed the score")
	}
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
