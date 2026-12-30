package ui

import (
	"fmt"
	"image"
	"math"

	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/analysis"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Offset and height are in pixels, relative to the scrolling viewport.
// Only a visible cursor needs continuous redraws.
func (c canvas) drawPlot(plot cyclePlot, p document.Pattern, offset, height int) bool {
	y := plot.y
	if offset+c.px(y) >= height {
		return false
	}
	ops := c.gtx.Ops
	defer clip.Rect(image.Rect(0, 0, c.gtx.Constraints.Max.X, height)).Push(ops).Pop()
	defer op.Offset(image.Pt(0, offset)).Push(ops).Pop()
	line := plot.sheet.Line(c.page)
	// Include the hit area just above a marked step.
	rowH, rows := c.laneHeight(), 0
	for rows < len(p.Tracks) && offset+c.px(y+beatRuler+rows*rowH-6) < height {
		rows++
	}
	c.drawPage(pageLayout{
		line: line, left: plot.sheet.Left, top: y, rows: rows, rowHeight: rowH,
		metric: c.gtx.Metric, locale: c.gtx.Locale, light: c.light,
	}, p)
	if plot.playing && plot.position >= float64(line.First) && plot.position < line.Stop && offset+c.px(y+20) < height {
		floor := y + beatRuler + len(p.Tracks)*rowH
		x := line.X(plot.position)
		c.fill(box{x - 1, y + 25, 2, floor - y - 23}, 0, foreground)
		for j := range 6 {
			c.fill(box{x - 6 + j, y + 20 + j, 12 - 2*j, 1}, 0, foreground)
		}
		return true
	}
	return false
}

// The playhead moves with each report. The beat ruler, lanes and marks
// stay put until the visible page or the appearance of the score changes.
type pageArt struct {
	layout  pageLayout
	pattern document.Pattern
	ops     op.Ops
	picture op.CallOp
}

type pageLayout struct {
	line                       analysis.Line
	metric                     unit.Metric
	locale                     system.Locale
	left, top, rows, rowHeight int
	light                      bool
}

func (a *pageArt) matches(layout pageLayout, p document.Pattern) bool {
	if layout != a.layout || !analysis.SameScore(p, a.pattern) {
		return false
	}
	// Mute, Solo and colour change the picture but leave the written
	// music and the suggested sticking alone.
	for i, t := range p.Tracks {
		prev := a.pattern.Tracks[i]
		if t.Muted != prev.Muted || t.Solo != prev.Solo || trackTint(t) != trackTint(prev) {
			return false
		}
	}
	return true
}

func (c canvas) hasMarkers() bool {
	s := &c.session.Score
	return s.HasChokes || len(s.Conflicts) > 0
}

func (c canvas) drawPage(key pageLayout, p document.Pattern) {
	// A stationary pointer can reach a different marked hit after a
	// scroll. Keep hit testing in the frame that handles the pointer.
	if c.mark.inside && c.hasMarkers() {
		c.drawLanes(key, p)
		return
	}
	a := &c.scorePage
	if !a.matches(key, p) {
		a.layout, a.pattern = key, p
		a.ops.Reset()
		m := op.Record(&a.ops)
		draw := c
		draw.gtx.Ops = &a.ops
		draw.drawLanes(key, p)
		a.picture = m.Stop()
	}
	a.picture.Add(c.gtx.Ops)
}

func (c canvas) drawLanes(key pageLayout, p document.Pattern) {
	y, left, line := key.top, key.left, key.line
	first, stop, xAt := line.First, line.Stop, line.X
	score := &c.session.Score
	rowH := key.rowHeight
	top := y + beatRuler
	floor := top + len(p.Tracks)*rowH
	c.line(left, y+33, xAt(stop), y+33, soft)
	for j := first; j < int(math.Ceil(stop)); j++ {
		x := xAt(float64(j))
		c.centreLabel(box{x - 23, y, 46, 22}, fmt.Sprint(j+1), 12, foreground)
		c.line(x, y+21, x, y+34, grey)
		for k := 1; k < 4; k++ {
			t := float64(j) + float64(k)/4
			if t < stop {
				xx := xAt(t)
				c.line(xx, y+26, xx, y+34, edge)
			}
		}
	}
	for band := range line.Bands(score.Meetings) {
		c.fill(box{band.X, top + band.Top*rowH + 1, band.Width, (band.Bottom-band.Top+1)*rowH - 2}, 4, alpha(mint, 44))
	}
	for i, lane := range score.Lanes[:key.rows] {
		start := top + i*rowH
		col := trackTint(p.Tracks[i])
		label, ring := foreground, alpha(foreground, 173)
		diamond, slash := warning, onAccent
		if !p.Audible(i) {
			col = alpha(col, 110)
			label = soft
			ring = alpha(foreground, 73)
			diamond, slash = alpha(warning, 110), alpha(onAccent, 140)
		}
		centre := start + rowH/2
		c.text(box{16, centre - rowH/2, left - 23, rowH}, score.Labels[i], 12, font.Medium, label, layout.W)
		for piece := range line.Pieces(lane) {
			pad := box{piece.X, centre - rowH/3, piece.Width, rowH * 2 / 3}
			fill := quietStep
			switch piece.Step {
			case music.Accent:
				fill = col
			case music.Stroke:
				fill = col.fade(3, 4)
			case music.Ghost:
				fill = col.fade(1, 3)
			}
			if piece.Tail {
				pad.y = centre - 2
				pad.h = 4
				fill = fill.fade(3, 5)
			}
			c.fill(pad, 2, fill)
			if piece.Meeting {
				c.stroke(pad, 2, ring)
			}
			if piece.Choked {
				d := c.drawing(box{pad.centre() - 10, centre - 6, 20, 12}, slash)
				d.path(8, 31, 51, 53, 1)
			}
			if piece.Conflict {
				for k := -4; k <= 4; k++ {
					w := 4 - max(k, -k)
					c.fill(box{pad.centre() - w, pad.y + k, 2*w + 1, 1}, 0, diamond)
				}
			}
			if piece.Conflict || piece.Choked {
				c.marker(pad, lane[piece.Index].Mark)
			}
		}
	}
	if stop == score.Cycle.Float64() {
		c.line(xAt(stop), y+23, xAt(stop), floor, grey)
	}
}
