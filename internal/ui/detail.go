package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// A passive target shares the underlying controls' pointer events. Marked
// strokes use one target for the visible sheet, even in a dense tuplet.
type hoverArea struct {
	pos    image.Point
	origin int
	inside bool
}

// Gio reports the pointer relative to the row at the time of the
// event. A wheel or key can move the row without moving the pointer.
func (h *hoverArea) scrollTo(origin int) {
	h.pos.Y += h.origin - origin
	h.origin = origin
}

// A shortcut can open a dialog after a row has requested a hint.
// Wait for the active layer and the row's final position before drawing.
type hoverTip struct {
	target       box
	text         string
	surface      ink
	row          int
	modal, above bool
}

func (c canvas) tooltip(target box, text string, surface ink, above bool) {
	c.tip = hoverTip{target: target, above: above, text: text, surface: surface, row: c.slot, modal: c.nav.modal}
}

func (c canvas) drawTooltip(top int, heights []int) {
	t := &c.tip
	if t.text == "" {
		return
	}
	if t.modal != c.modalOpen() {
		*t = hoverTip{}
		return
	}
	y, bottom := 0, c.gtx.Constraints.Max.Y
	if t.row > 0 {
		y = top + rowTop(c.list.Position, heights, t.row)
		r := c.rect(t.target)
		if y+r.Max.Y <= top || y+r.Min.Y >= bottom {
			*t = hoverTip{}
			return
		}
	}
	// Measure the label using the current font and scale. Leave
	// room for a long sample name to wrap above or below the row.
	label := material.Label(c.theme, 12, t.text)
	label.Font.Weight = font.Medium
	label.Color = c.resolve(foreground)
	label.MaxLines = 6
	gtx := c.gtx
	gtx.Constraints = layout.Constraints{Max: image.Pt(c.px(c.width-40), c.px(160))}
	measure := op.Record(gtx.Ops)
	size := label.Layout(gtx).Size
	measure.Stop()

	const gap = 8
	b := box{w: min(c.width-20, c.dp(size.X)+20), h: max(28, c.dp(size.Y)+12)}
	textWidth := b.w - 16
	if t.above {
		// Align the notation key with the field it explains.
		b.w = max(b.w, t.target.w)
	}
	b.x = max(10, min(t.target.centre()-b.w/2, c.width-b.w-10))
	b.y = t.target.y + t.target.h + gap
	above := t.target.y - b.h - 11
	if y+c.px(b.y+b.h+gap) > bottom || t.above && y+c.px(above) >= 0 {
		b.y = above
	}
	defer op.Offset(image.Pt(0, y)).Push(c.gtx.Ops).Pop()
	c.fill(b, 5, t.surface)
	c.stroke(b, 5, edge)
	c.at(box{b.x + (b.w-textWidth)/2, b.y + 5, textWidth, b.h - 10}, func(gtx layout.Context) {
		layout.Center.Layout(gtx, label.Layout)
	})
}

// underlined reports whether Gio drew the entire line in the link.
func (c canvas) underlined(b box, s string) bool {
	var fits bool
	c.at(b, func(gtx layout.Context) {
		colour := c.resolve(grey)
		recording := op.Record(gtx.Ops)
		paint.ColorOp{Color: colour}.Add(gtx.Ops)
		textColour := recording.Stop()
		layout.W.Layout(gtx, func(ctx layout.Context) layout.Dimensions {
			ctx.Constraints.Min.Y = 0
			label := widget.Label{MaxLines: 1}
			face := font.Font{Typeface: c.theme.Face}
			d, info := label.LayoutDetailed(ctx, c.theme.Shaper, face, unit.Sp(12), s, textColour)
			fits = info.Truncated == 0
			y := d.Size.Y - d.Baseline + c.px(2)
			line := image.Rect(0, y, d.Size.X, y+max(1, c.px(1)))
			paint.FillShape(ctx.Ops, colour, clip.Rect(line).Op())
			return d
		})
	})
	return fits
}

func (c canvas) trackHover(b box, h *hoverArea) {
	for {
		ev, ok := c.gtx.Event(pointer.Filter{Target: h, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			break
		}
		p := ev.(pointer.Event)
		h.inside = p.Kind == pointer.Enter || p.Kind == pointer.Move
		h.pos = p.Position.Round()
	}
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, h)
}

func (c canvas) marker(pad box, label string) {
	target := pad.inset(-2)
	target.y -= 4
	target.h += 4
	rect := c.rect(target)
	area := clip.Rect(rect).Push(c.gtx.Ops)
	semantic.LabelOp(label).Add(c.gtx.Ops)
	area.Pop()
	if h := &c.mark; !c.gtx.Enabled() || !h.inside || !h.pos.In(rect) {
		return
	}
	c.tooltip(target, label, button, true)
}

// paragraph allows the full explanation to wrap. It returns the occupied
// height in logical units so a long list of tracks pushes the score down.
func (c canvas) paragraph(x, y, width int, s string, size int, weight font.Weight, col ink) int {
	height := 0
	c.at(box{x, y, width, 1}, func(gtx layout.Context) {
		gtx.Constraints.Min.Y = 0
		gtx.Constraints.Max.Y = gtx.Dp(8192)
		label := material.Label(c.theme, unit.Sp(size), s)
		label.Color = c.resolve(col)
		label.Font.Weight = weight
		dims := label.Layout(gtx)
		height = c.dp(dims.Size.Y)
	})
	return height
}
