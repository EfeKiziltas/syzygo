package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// The illustrations share an 84 × 52 drawing space. All ink, including the
// fine rings of the cymbals, scales with the window's display density.
type drawing struct {
	ops           *op.Ops
	scale, ox, oy float32
	col           color.NRGBA
}

func (c canvas) drawing(b box, col ink) drawing {
	return newDrawing(c.gtx.Ops, c.rect(b), c.resolve(col))
}

func newDrawing(ops *op.Ops, r image.Rectangle, col color.NRGBA) drawing {
	s := min(float32(r.Dx())/84, float32(r.Dy())/52)
	return drawing{ops, s, float32(r.Min.X) + (float32(r.Dx())-84*s)/2, float32(r.Min.Y) + (float32(r.Dy())-52*s)/2, col}
}
func (d drawing) point(x, y float32) f32.Point { return f32.Pt(d.ox+d.scale*x, d.oy+d.scale*y) }
func (d drawing) path(w float32, xy ...float32) {
	var p clip.Path
	p.Begin(d.ops)
	p.MoveTo(d.point(xy[0], xy[1]))
	for i := 2; i < len(xy); i += 2 {
		p.LineTo(d.point(xy[i], xy[i+1]))
	}
	paint.FillShape(d.ops, d.col, clip.Stroke{Path: p.End(), Width: max(.75, w*d.scale)}.Op())
}
func (d drawing) oval(x, y, rx, ry, w float32) {
	var p clip.Path
	p.Begin(d.ops)
	const k = .55228475
	p.MoveTo(d.point(x+rx, y))
	p.CubeTo(d.point(x+rx, y+k*ry), d.point(x+k*rx, y+ry), d.point(x, y+ry))
	p.CubeTo(d.point(x-k*rx, y+ry), d.point(x-rx, y+k*ry), d.point(x-rx, y))
	p.CubeTo(d.point(x-rx, y-k*ry), d.point(x-k*rx, y-ry), d.point(x, y-ry))
	p.CubeTo(d.point(x+k*rx, y-ry), d.point(x+rx, y-k*ry), d.point(x+rx, y))
	p.Close()
	if w == 0 {
		paint.FillShape(d.ops, d.col, clip.Outline{Path: p.End()}.Op())
		return
	}
	paint.FillShape(d.ops, d.col, clip.Stroke{Path: p.End(), Width: max(.65, w*d.scale)}.Op())
}

func (c canvas) orbit(b box) {
	c.drawFigure(figure{rect: c.rect(b), colour: c.resolve(foreground), logo: true})
}

func (c canvas) instrument(b box, f instrument.Family, tint ink) {
	c.drawFigure(figure{rect: c.rect(b), colour: c.resolve(tint), family: f})
}

func (c canvas) drawFigure(key figure) {
	c.artwork.figures.get(key, key.record).Add(c.gtx.Ops)
}

func (f figure) record(ops *op.Ops) op.CallOp {
	m := op.Record(ops)
	d := newDrawing(ops, f.rect, f.colour)
	if f.logo {
		d.orbit()
	} else {
		d.instrument(f.family)
	}
	return m.Stop()
}

func (d drawing) orbit() {
	d.oval(42, 26, 38, 16, 2)
	d.oval(48, 10, 4, 4, 0)
	d.oval(27, 41, 4, 4, 0)
	d.oval(66, 16, 2, 2, 0)
}

func (d drawing) instrument(f instrument.Family) {
	dim := d
	dim.col.A = 85
	switch f {
	case instrument.Ride:
		d.oval(42, 25, 39, 12, 1.3)
		for i := 0; i < 8; i++ {
			x := float32(i)
			dim.oval(42, 24, 36-3.5*x, 10.6-x, .65)
		}
		d.oval(42, 16, 6, 2.4, 1)
		d.path(1.4, 42, 3, 42, 15)
		d.path(1.3, 36, 16, 39, 11, 45, 11, 48, 16)
		d.path(1.4, 37, 5, 47, 5)
		d.path(1.6, 42, 37, 42, 51)
	case instrument.HiHat:
		d.path(1.6, 42, 1, 42, 15)
		d.oval(42, 11, 3, 1.8, 1.1)
		d.oval(42, 16, 4, 1.8, 1.2)
		d.oval(42, 24, 35, 6, 1.4)
		d.path(1.3, 9, 27, 6, 30, 7, 32, 14, 34, 27, 36, 42, 37, 57, 36, 70, 34, 77, 32, 78, 30, 75, 27)
		dim.oval(42, 25, 31, 4, .9)
		dim.oval(42, 23, 26, 3, .8)
		d.path(1.4, 42, 37, 42, 51)
		d.path(1.6, 38, 39, 46, 39)
	case instrument.Kick:
		d.oval(42, 25, 21, 21, 1.9)
		d.oval(42, 25, 19, 19, 1)
		d.path(1.6, 23, 34, 17, 48, 21, 48)
		d.path(1.6, 61, 34, 67, 48, 63, 48)
		d.path(1.6, 36, 4, 38, 1, 46, 1, 48, 4)
		for i := range 8 {
			a := float64(i)*math.Pi/4 + math.Pi/8
			x, y := float32(math.Cos(a)), float32(math.Sin(a))
			d.path(1.8, 42+x*20, 25+y*20, 42+x*23, 25+y*23)
		}
	case instrument.Snare, instrument.Tom, "":
		end := float32(37)
		if f == instrument.Tom {
			end = 43
		}
		d.oval(42, 13, 28, 6.6, 1.55)
		d.oval(42, 12, 25, 4.6, .85)
		d.path(1.5, 14, 13, 14, end, 19, end+3, 28, end+5, 42, end+6, 56, end+5, 65, end+3, 70, end, 70, 13)
		d.path(1, 14, end-4, 23, end-1, 42, end+1, 61, end-1, 70, end-4)
		for _, x := range []float32{18, 30, 54, 66} {
			dy := float32(0)
			if x == 18 || x == 66 {
				dy = -3
			}
			d.path(1.2, x, 18+dy, x, end+5+dy)
			d.path(2.4, x, 24+dy, x, end-3+dy)
		}
	case instrument.Cowbell:
		d.path(1.6, 13, 25, 32, 6, 69, 13, 71, 22, 44, 42, 13, 36, 13, 25, 43, 30, 69, 13)
		d.path(1.3, 43, 30, 44, 42)
		d.path(1.3, 57, 10, 61, 5, 66, 5, 66, 12)
		dim.path(1.2, 17, 28, 40, 32, 40, 39, 17, 34, 17, 28)
	}
}

func (c canvas) cross(b box, half, weight int, col ink) {
	x, y := b.centre(), b.mid()
	var p clip.Path
	p.Begin(c.gtx.Ops)
	point := func(x, y int) f32.Point { return f32.Pt(float32(c.px(x)), float32(c.px(y))) }
	p.MoveTo(point(x-half, y-half))
	p.LineTo(point(x+half, y+half))
	p.MoveTo(point(x-half, y+half))
	p.LineTo(point(x+half, y-half))
	paint.FillShape(c.gtx.Ops, c.resolve(col), clip.Stroke{Path: p.End(), Width: float32(c.px(weight))}.Op())
}
