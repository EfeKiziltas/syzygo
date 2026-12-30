// Package ui implements the Gio editor. Geometry is expressed in
// density-independent units and converted to device pixels at the edges.
package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type box struct{ x, y, w, h int }

func (b box) inset(n int) box { return box{b.x + n, b.y + n, b.w - 2*n, b.h - 2*n} }
func (b box) mid() int        { return b.y + b.h/2 }
func (b box) centre() int     { return b.x + b.w/2 }

type canvas struct {
	*View
	gtx        layout.Context
	width      int
	slot       int
	group      string
	binding    any
	panel      accessPanel
	textButton bool
	filesReady bool // file commands were available before this frame's edits
}

func (c canvas) px(n int) int { return c.gtx.Dp(unit.Dp(n)) }
func (c canvas) dp(n int) int { return int(math.Round(float64(c.gtx.Metric.PxToDp(n)))) }
func (c canvas) rect(b box) image.Rectangle {
	return image.Rect(c.px(b.x), c.px(b.y), c.px(b.x+b.w), c.px(b.y+b.h))
}

func (c canvas) fill(b box, r int, col ink) {
	if b.w <= 0 || b.h <= 0 {
		return
	}
	rect := c.rect(b)
	if r == 0 {
		paint.FillShape(c.gtx.Ops, c.resolve(col), clip.Rect(rect).Op())
		return
	}
	paint.FillShape(c.gtx.Ops, c.resolve(col), clip.UniformRRect(rect, c.px(min(r, b.w/2, b.h/2))).Op(c.gtx.Ops))
}

func (c canvas) gradient(b box, r int, top, bottom ink) {
	rect := c.rect(b)
	ops := c.gtx.Ops
	defer clip.UniformRRect(rect, c.px(r)).Push(ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(rect.Min.Y)), Stop2: f32.Pt(0, float32(rect.Max.Y)), Color1: c.resolve(top), Color2: c.resolve(bottom)}.Add(ops)
	paint.PaintOp{}.Add(ops)
}

func (c canvas) stroke(b box, r int, col ink) {
	shape := clip.UniformRRect(c.rect(b), c.px(r))
	p := c.artwork.borders.get(shape, shape.Path)
	paint.FillShape(c.gtx.Ops, c.resolve(col), clip.Stroke{Path: p, Width: max(1, float32(c.px(10))/10)}.Op())
}

func (c canvas) line(x, y, x2, y2 int, col ink) {
	c.fill(box{x, y, max(1, x2-x), max(1, y2-y)}, 0, col)
}

func (c canvas) dot(x, y, r int, col ink) {
	paint.FillShape(c.gtx.Ops, c.resolve(col), clip.Ellipse(c.rect(box{x - r, y - r, 2 * r, 2 * r})).Op(c.gtx.Ops))
}

func (c canvas) at(b box, draw func(layout.Context)) {
	r := c.rect(b)
	gtx := c.gtx
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	draw(gtx)
}

// text draws a single line and returns its laid-out width in pixels.
func (c canvas) text(b box, s string, size int, weight font.Weight, col ink, align layout.Direction) int {
	return c.lines(b, s, size, weight, col, align, 1)
}

// lines centres up to limit lines vertically within the given box.
func (c canvas) lines(b box, s string, size int, weight font.Weight, col ink, align layout.Direction, limit int) int {
	if b.w <= 0 || b.h <= 0 || s == "" {
		return 0
	}
	var width int
	c.at(b, func(gtx layout.Context) {
		label := material.Label(c.theme, unit.Sp(size), s)
		label.Font.Weight = weight
		label.Color = c.resolve(col)
		label.MaxLines = limit
		align.Layout(gtx, func(ctx layout.Context) layout.Dimensions {
			// W and E retain the parent's minimum height. Measure the
			// text at its natural height before centring it.
			ctx.Constraints.Min.Y = 0
			dims := label.Layout(ctx)
			width = dims.Size.X
			return dims
		})
	})
	return width
}

func (c canvas) label(b box, s string, size int, col ink) {
	c.text(b, s, size, font.Normal, col, layout.W)
}
func (c canvas) centreLabel(b box, s string, size int, col ink) {
	c.text(b, s, size, font.Medium, col, layout.Center)
}

// Gio retains only the last size and colour drawn by each widget.Icon.
// The same arrow appears at three sizes in one frame. Keep a window's
// variants separate and leave the shared source icons untouched.
type iconKey struct {
	source *widget.Icon
	pixels int
	colour color.NRGBA
}

func (c canvas) icon(b box, source *widget.Icon, size int, col ink) {
	if c.icons == nil {
		c.icons = make(map[iconKey]*widget.Icon)
	}
	if scale := c.gtx.Metric.PxPerDp; c.iconScale != scale {
		clear(c.icons)
		c.iconScale = scale
	}
	c.at(box{b.centre() - size/2, b.mid() - size/2, size, size}, func(gtx layout.Context) {
		// Fractional scaling may round equal logical widths differently.
		key := iconKey{source, gtx.Constraints.Min.X, c.resolve(col)}
		icon := c.icons[key]
		if icon == nil {
			clone := *source
			icon = &clone
			c.icons[key] = icon
		}
		icon.Layout(gtx, key.colour)
	})
}

func newIcon(data []byte) *widget.Icon {
	icon, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return icon
}
