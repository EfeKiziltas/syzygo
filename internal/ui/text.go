package ui

import (
	"image"

	"gioui.org/widget"
)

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
