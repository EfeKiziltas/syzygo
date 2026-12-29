package ui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

type fieldMargin struct{ editor *widget.Editor }
type fieldPress struct{ editor *widget.Editor }

// Gio drops text sent with no focus. While notation is visible,
// let its press target keep input until a click moves focus. It
// accepts no edits and leaves Space and Tab free.
func holdInput(gtx layout.Context, field *widget.Editor) {
	if gtx.Enabled() {
		tag := fieldPress{field}
		if gtx.Focused(nil) {
			gtx.Execute(key.FocusCmd{Tag: tag})
		}
		gtx.Event(key.FocusFilter{Target: tag})
	}
}

// A deferred focus change can take effect just before the next
// pointer press. Avoid a frame without an input target on Escape,
// Return or a mouse click outside an open notation field.
func (v *View) releaseFocus(gtx layout.Context) {
	var target event.Tag
	if row := v.rows[v.inspector]; row != nil && !v.modalOpen() {
		target = fieldPress{&row.notation}
	}
	gtx.Execute(key.FocusCmd{Tag: target})
}

func (v *View) keysFree(gtx layout.Context) bool {
	row := v.rows[v.inspector]
	return gtx.Focused(nil) || row != nil && gtx.Focused(fieldPress{&row.notation})
}

func presses(field *widget.Editor) pointer.Filter {
	return pointer.Filter{Target: fieldPress{field}, Kinds: pointer.Press}
}

func firstPress(gtx layout.Context, field *widget.Editor) bool {
	for {
		ev, ok := gtx.Event(presses(field))
		if !ok {
			return false
		}
		if p := ev.(pointer.Event); p.Kind == pointer.Press && p.Buttons.Contain(pointer.ButtonPrimary) {
			return true
		}
	}
}

// Put a pointer target behind the single line. Gio handles clicks and
// drags on the line itself. The padding also belongs to this field.
func (c canvas) fieldMargins(b, line box, field *widget.Editor) {
	gtx := c.gtx
	if !gtx.Enabled() {
		return
	}
	readMargin(gtx, field)
	origin := image.Pt(c.px(line.x), 0)
	defer op.Offset(origin).Push(gtx.Ops).Pop()
	defer clip.Rect(c.rect(b).Sub(origin)).Push(gtx.Ops).Pop()
	pointer.CursorText.Add(gtx.Ops)
	event.Op(gtx.Ops, fieldMargin{field})
}

func readMargin(gtx layout.Context, field *widget.Editor) {
	for {
		e, ok := gtx.Event(pointer.Filter{Target: fieldMargin{field}, Kinds: pointer.Press})
		if !ok {
			break
		}
		p := e.(pointer.Event)
		if p.Kind != pointer.Press || !p.Buttons.Contain(pointer.ButtonPrimary) {
			continue
		}
		caret := nearestCaret(field, p.Position.Round().X)
		anchor := caret
		if p.Modifiers.Contain(key.ModShift) && gtx.Focused(field) {
			_, anchor = field.Selection()
		}
		field.SetCaret(caret, anchor)
		gtx.Execute(key.FocusCmd{Tag: field})
		gtx.Execute(op.InvalidateCmd{})
	}
}

// Use the last displayed caret positions, including any horizontal scroll.
func nearestCaret(field *widget.Editor, x int) int {
	var one [1]widget.Region
	best, distance := 0, math.MaxInt
	for i := range field.Len() + 1 {
		for _, r := range field.Regions(i, i, one[:0]) {
			d := r.Bounds.Min.X - x
			if d < 0 {
				d = -d
			}
			if d < distance {
				best, distance = i, d
			}
		}
	}
	return best
}

// TextLayout gives a reader the same single-line geometry Gio uses for
// selection. Rectangles are in backing pixels relative to the field.
// Positions has one entry per rune plus a final insertion point.
type TextLayout struct {
	Positions []TextPosition
	Visible   TextRange
	view      textView
}

type TextPosition struct {
	Character, Caret image.Rectangle
}

type textView struct {
	clip   image.Rectangle
	origin image.Point
	scroll int
	size   int
}

// Gio already knows the advances, including kerning and horizontal
// scrolling. Reuse an unchanged layout even when the selection moves.
func (a *accessState) textLayout(field *widget.Editor, text string, view textView) *TextLayout {
	var one [2]widget.Region
	bounds := func(start, end int) image.Rectangle {
		var rect image.Rectangle
		for i, r := range field.Regions(start, end, one[:0]) {
			if i == 0 {
				rect = r.Bounds
			} else {
				rect = rect.Union(r.Bounds)
			}
		}
		return rect.Add(view.origin)
	}
	view.scroll = bounds(0, 0).Min.X
	if id := a.ids[field]; id != 0 {
		for i := range a.items {
			old := &a.items[i]
			if old.ID == id && old.Text != nil && old.Value == text && old.Text.view == view {
				return old.Text
			}
		}
	}
	n := field.Len()
	m := &TextLayout{view: view, Positions: make([]TextPosition, n+1)}
	for i := range m.Positions {
		p := &m.Positions[i]
		r := bounds(i, i)
		// A caret has no advance. Keep its one-pixel marker inside
		// the visible area at the right edge too.
		if r.Min.X == view.clip.Max.X {
			r.Min.X--
		}
		r.Max.X = r.Min.X + 1
		p.Caret = r.Intersect(view.clip)
		if i == n {
			break
		}
		p.Character = bounds(i, i+1).Intersect(view.clip)
		if !p.Character.Empty() {
			if m.Visible.End == 0 {
				m.Visible.Start = i
			}
			m.Visible.End = i + 1
		}
	}
	return m
}
