package ui

import (
	"math"

	"gioui.org/io/semantic"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// A pad is a square at the default sixteenth. Spacing follows the effective
// duration, bounded to keep the shortest strokes clickable and the longest
// ones within the row. This is purely a display calculation.
func (g geometry) spacing(t document.Track, master int) (advance, pitch, gap int) {
	duration := t.Grid.Time(1, master, t.OwnBPM).Float64()
	advance = min(2*g.advance, max(26, int(math.Round(float64(g.advance)*4*duration))))
	pitch = min(advance, g.advance)
	gap = max(4, pitch/9)
	return
}

type padGrid struct {
	first                   box
	advance, pitch, perLine int
}

func (g geometry) pads(t document.Track, bpm int) (padGrid, int) {
	advance, pitch, gap := g.spacing(t, bpm)
	perLine := max(1, (g.length-g.pattern-7)/advance)
	first := box{g.pattern, g.row/2 - (pitch-gap)/2, advance - gap, pitch - gap}
	lines := (len(t.Cell) + perLine - 1) / perLine
	return padGrid{first, advance, pitch, perLine}, g.row + (lines-1)*pitch
}

func (g padGrid) at(i int) box {
	b := g.first
	b.x += i % g.perLine * g.advance
	b.y += i / g.perLine * g.pitch
	return b
}

func padRadius(b box) int { return min(7, b.h/6) }

// Keep one set of faces per row in its own Gio operations. Record them at
// their actual positions so rounding at fractional scales matches the
// input targets. Focus, hover and the playing step change independently.
type padArt struct {
	look  padLook
	ops   op.Ops
	faces [music.MaxSteps]op.CallOp
}

type padLook struct {
	grid  padGrid
	cell  music.Cell
	tint  ink
	scale float32
	light bool
}

func (a *padArt) prepare(c canvas, grid padGrid, cell music.Cell, tint ink) {
	look := padLook{grid, cell, tint, c.gtx.Metric.PxPerDp, c.light}
	if a.look == look {
		return
	}
	a.look = look
	a.ops.Reset()
	c.gtx.Ops = &a.ops
	for i := range len(cell) {
		m := op.Record(&a.ops)
		c.padFace(grid.at(i), cell.At(i), tint)
		a.faces[i] = m.Stop()
	}
}

func (c canvas) padFace(b box, s music.Step, col ink) {
	r := padRadius(b)
	switch s {
	case music.Rest:
		c.gradient(b, r, padTop, raised)
		c.stroke(b, r, padEdge)
		c.dot(b.centre(), b.mid(), max(3, b.h/13), subdued)
	case music.Ghost:
		c.fill(b, r, alpha(col, 45))
		c.stroke(b, r, col)
		c.cross(b, max(3, b.h/12), 2, col)
	case music.Stroke:
		c.fill(b, r, col)
		c.cross(b, max(3, b.h/10), max(2, b.h/17), onAccent)
	case music.Accent:
		c.fill(b, r, col)
		c.cross(b, max(5, b.h/6), max(3, b.h/10), onAccent)
	}
}

func (c canvas) pad(b box, id document.ID, i int, label padLabel, face op.CallOp, current bool) {
	s, target := label.step, label.target
	click, clear := c.target(b, target, label.action, true, semantic.Button, s != music.Rest)
	if click || clear {
		c.session.Editor.EditTrack(id, func(row *document.Track) {
			if i >= len(row.Cell) {
				return
			}
			next := row.Cell.At(i).Next()
			if clear {
				next = music.Rest
			}
			row.SetCell(row.Cell.Set(i, next))
		})
	}
	r := padRadius(b)
	if current {
		c.stroke(b.inset(-2), r+1, foreground)
		c.stroke(b.inset(-1), r+1, foreground)
	}
	face.Add(c.gtx.Ops)
	if c.controls[target].Hovered() {
		c.stroke(b, r, foreground)
	}
	if c.gtx.Focused(&c.controls[target].Clickable) {
		c.stroke(b.inset(2), max(2, r-2), onAccent)
		c.stroke(b.inset(3), max(2, r-3), mint)
	}
	c.hint(b, target, label.title)
}
