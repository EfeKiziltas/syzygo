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
	"gioui.org/unit"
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

func (c canvas) underlined(b box, s string) {
	c.at(b, func(gtx layout.Context) {
		label := material.Label(c.theme, unit.Sp(12), s)
		label.Color = c.resolve(grey)
		label.MaxLines = 1
		layout.W.Layout(gtx, func(ctx layout.Context) layout.Dimensions {
			ctx.Constraints.Min.Y = 0
			d := label.Layout(ctx)
			y := max(1, c.dp(d.Size.Y-d.Baseline)+2)
			c.line(0, y, c.dp(d.Size.X), y, grey)
			return d
		})
	})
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
	c.markText = label
	w := min(c.width-20, 28+len([]rune(label))*8)
	bg := box{max(10, min(pad.centre()-w/2, c.width-w-10)), pad.y - 42, w, 30}
	macro := op.Record(c.gtx.Ops)
	c.fill(bg, 5, button)
	c.stroke(bg, 5, edge)
	c.centreLabel(bg, label, 12, foreground)
	op.Defer(c.gtx.Ops, macro.Stop())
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
