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

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

type ink = color.NRGBA

func rgb(v uint32) ink        { return ink{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255} }
func alpha(c ink, a byte) ink { c.A = a; return c }

var (
	background = rgb(0x141517)
	panel      = rgb(0x1b1c1f)
	border     = rgb(0x393b3e)
	edge       = rgb(0x54565a)
	button     = rgb(0x292b2e)
	white      = rgb(0xf6f7f8)
	grey       = rgb(0xbbbdc2)
	soft       = rgb(0x8e9299)
	mint       = rgb(0x83f6c7)
	dark       = rgb(0x0b1615)
	warning    = rgb(0xffb697)
)

func colour(f instrument.Family) ink {
	switch f {
	case instrument.Ride:
		return rgb(0x50cffa)
	case instrument.HiHat:
		return rgb(0x61efb3)
	case instrument.Snare:
		return rgb(0xffcc66)
	case instrument.Kick:
		return rgb(0xff9b8c)
	case instrument.Tom:
		return rgb(0xb5a2ff)
	default:
		return rgb(0xe9a4df)
	}
}

type box struct{ x, y, w, h int }

func (b box) inset(n int) box { return box{b.x + n, b.y + n, b.w - 2*n, b.h - 2*n} }
func (b box) mid() int        { return b.y + b.h/2 }
func (b box) centre() int     { return b.x + b.w/2 }

type canvas struct {
	*View
	gtx     layout.Context
	width   int
	slot    int
	group   string
	binding any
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
		paint.FillShape(c.gtx.Ops, col, clip.Rect(rect).Op())
		return
	}
	paint.FillShape(c.gtx.Ops, col, clip.UniformRRect(rect, c.px(min(r, b.w/2, b.h/2))).Op(c.gtx.Ops))
}

func (c canvas) gradient(b box, r int, top, bottom ink) {
	rect := c.rect(b)
	ops := c.gtx.Ops
	defer clip.UniformRRect(rect, c.px(r)).Push(ops).Pop()
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(rect.Min.Y)), Stop2: f32.Pt(0, float32(rect.Max.Y)), Color1: top, Color2: bottom}.Add(ops)
	paint.PaintOp{}.Add(ops)
}

func (c canvas) stroke(b box, r int, col ink) {
	p := clip.UniformRRect(c.rect(b), c.px(r)).Path(c.gtx.Ops)
	paint.FillShape(c.gtx.Ops, col, clip.Stroke{Path: p, Width: max(1, float32(c.px(10))/10)}.Op())
}

func (c canvas) line(x, y, x2, y2 int, col ink) {
	c.fill(box{x, y, max(1, x2-x), max(1, y2-y)}, 0, col)
}

func (c canvas) dot(x, y, r int, col ink) {
	paint.FillShape(c.gtx.Ops, col, clip.Ellipse(c.rect(box{x - r, y - r, 2 * r, 2 * r})).Op(c.gtx.Ops))
}

func (c canvas) at(b box, draw func(layout.Context)) {
	r := c.rect(b)
	gtx := c.gtx
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	draw(gtx)
}

func (c canvas) text(b box, s string, size int, weight font.Weight, col ink, align layout.Direction) {
	if b.w <= 0 || b.h <= 0 || s == "" {
		return
	}
	c.at(b, func(gtx layout.Context) {
		label := material.Label(c.theme, unit.Sp(size), s)
		label.Font.Weight = weight
		label.Color = col
		label.MaxLines = 1
		align.Layout(gtx, func(ctx layout.Context) layout.Dimensions {
			// W and E retain the parent's minimum height. Measure a single
			// line at its natural height before centring it beside an icon.
			ctx.Constraints.Min.Y = 0
			return label.Layout(ctx)
		})
	})
}

func (c canvas) label(b box, s string, size int, col ink) {
	c.text(b, s, size, font.Normal, col, layout.W)
}
func (c canvas) centreLabel(b box, s string, size int, col ink) {
	c.text(b, s, size, font.Medium, col, layout.Center)
}
func (c canvas) icon(b box, icon *widget.Icon, size int, col ink) {
	c.at(box{b.centre() - size/2, b.mid() - size/2, size, size}, func(gtx layout.Context) { icon.Layout(gtx, col) })
}

func newIcon(data []byte) *widget.Icon {
	icon, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return icon
}
