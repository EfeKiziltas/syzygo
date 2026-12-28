package ui

import (
	"fmt"
	"math"

	"gioui.org/font"
	"gioui.org/layout"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func countLabel(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func (c canvas) overview(p document.Pattern) int {
	score := &c.session.Score
	h := 53
	c.fill(box{0, 0, c.width, h}, 0, rgb(0x191a1c))
	b := box{15, 8, 189, 37}
	if clicked, _ := c.hit(b, "overview", "Cycle overview", true); clicked {
		c.folded = !c.folded
	}
	ic := downIcon
	if c.folded {
		ic = rightIcon
	}
	c.icon(box{16, 8, 22, 37}, ic, 21, white)
	c.text(box{46, 8, 154, 37}, "Cycle overview", 17, font.Bold, white, layout.W)
	if score.Hidden != "" {
		if c.folded {
			return h
		}
		c.label(box{24, h, c.width - 48, 48}, score.Hidden, 14, grey)
		return h + 56
	}
	cycle := score.Cycle.Float64()
	sheet := score.Layout(c.width, 14)
	total, per, count := sheet.Beats, sheet.PerLine, sheet.Lines
	position := float64(0)
	playing := c.session.WantPlay && c.state.Playing && c.state.Position.CountLeft == 0
	if playing {
		position = math.Mod(c.state.Position.Beat, cycle)
		if c.follow {
			c.page = int(position) / per
		}
	} else {
		c.follow = true
	}
	c.page = min(max(0, c.page), count-1)
	c.line(203, 16, 203, 37, edge)
	c.label(box{222, 8, 95, 37}, score.Cycle.Label("beat"), 15, white)
	c.line(319, 16, 319, 37, edge)
	for i := range 3 {
		c.dot(341+i*7, 26, 2, grey)
	}
	c.label(box{370, 8, 151, 37}, countLabel(score.LimbMeetings, "limb meeting"), 15, white)
	if n := len(score.Conflicts); n == 0 {
		c.icon(box{519, 8, 21, 37}, checkIcon, 17, mint)
		c.label(box{545, 8, 92, 37}, "No conflicts", 14, grey)
	} else {
		label := fmt.Sprintf("%d conflicts", n)
		if n == 1 {
			label = "1 conflict"
		}
		if clicked, _ := c.hit(box{516, 8, 113, 37}, "conflicts", "Show "+label, true); clicked {
			c.folded = false
			c.page = int(score.Conflicts[c.session.Conflict].At.Float64()) / per
			c.follow = false
		}
		c.label(box{520, 8, 110, 37}, label+" ›", 14, warning)
	}
	if count > 1 {
		prev, next := box{c.width - 188, 12, 30, 29}, box{c.width - 46, 12, 30, 29}
		for _, b := range []box{prev, next} {
			c.fill(b, 5, button)
			c.stroke(b, 5, edge)
		}
		if c.iconButton(prev, "prevPage", "Previous beats", leftIcon, c.page > 0) {
			c.page--
			c.follow = false
		}
		if c.iconButton(next, "nextPage", "Next beats", rightIcon, c.page < count-1) {
			c.page++
			c.follow = false
		}
		if playing && !c.follow {
			if c.chip(box{c.width - 150, 12, 95, 28}, "follow", "Follow", "Follow playhead", false, mint) {
				c.follow = true
			}
		} else {
			first := c.page*per + 1
			label := fmt.Sprintf("%d–%d of %d", first, min(total, first+per-1), total)
			c.centreLabel(box{c.width - 158, 8, 112, 37}, label, 13, white)
		}
	}
	if c.folded {
		return h
	}
	y := h
	if len(score.Conflicts) > 0 {
		y += c.conflict(y)
	}
	line := sheet.Line(c.page)
	left, first, stop, xAt := sheet.Left, line.First, line.Stop, line.X
	rowH := min(36, max(27, c.width/38))
	top := y + 43
	floor := top + len(p.Tracks)*rowH
	c.line(left, y+33, xAt(stop), y+33, soft)
	for j := first; j < int(math.Ceil(stop)); j++ {
		x := xAt(float64(j))
		c.centreLabel(box{x - 23, y, 46, 22}, fmt.Sprint(j+1), 12, white)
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
	for i, lane := range score.Lanes {
		col := colour(p.Tracks[i].Sound.Family)
		label, ring := white, alpha(white, 173)
		if !p.Audible(i) {
			col = alpha(col, 110)
			label = soft
			ring = alpha(white, 73)
		}
		centre := top + i*rowH + rowH/2
		c.text(box{16, centre - rowH/2, left - 23, rowH}, score.Labels[i], 12, font.Medium, label, layout.W)
		for piece := range line.Pieces(lane) {
			pad := box{piece.X, centre - rowH/3, piece.Width, rowH * 2 / 3}
			fill := rgb(0x2a2b2e)
			switch piece.Step {
			case music.Accent:
				fill = col
			case music.Stroke:
				fill = alpha(col, byte(int(col.A)*3/4))
			case music.Ghost:
				fill = alpha(col, col.A/3)
			}
			if piece.Tail {
				pad.y = centre - 2
				pad.h = 4
				fill = alpha(fill, byte(int(fill.A)*3/5))
			}
			c.fill(pad, 2, fill)
			if piece.Meeting {
				c.stroke(pad, 2, ring)
			}
			if piece.Choked {
				c.centreLabel(pad, "/", 14, dark)
			}
			if piece.Conflict {
				for k := -4; k <= 4; k++ {
					w := 4 - max(k, -k)
					c.fill(box{pad.centre() - w, pad.y + k, 2*w + 1, 1}, 0, warning)
				}
			}
		}
	}
	if stop == cycle {
		c.line(xAt(stop), y+23, xAt(stop), floor, grey)
	}
	if playing && position >= float64(first) && position < stop {
		x := xAt(position)
		c.fill(box{x - 1, y + 25, 2, floor - y - 23}, 0, white)
		for j := range 6 {
			c.fill(box{x - 6 + j, y + 20 + j, 12 - 2*j, 1}, 0, white)
		}
	}
	return floor + 24
}

func (c canvas) conflict(y int) int {
	s := c.session
	n := len(s.Score.Conflicts)
	c.fill(box{16, y, c.width - 32, 81}, 6, rgb(0x2c2321))
	c.text(box{29, y + 4, c.width - 266, 26}, s.Advice.Reason, 14, font.Bold, warning, layout.W)
	c.label(box{29, y + 28, c.width - 60, 23}, s.Advice.Steps, 12, grey)
	c.label(box{29, y + 50, c.width - 60, 26}, s.Advice.Suggestion, 14, white)
	if n > 1 {
		if c.iconButton(box{c.width - 184, y + 5, 28, 26}, "prevConflict", "Previous conflict", leftIcon, true) {
			s.SelectConflict(s.Conflict - 1)
		}
		c.centreLabel(box{c.width - 150, y + 5, 84, 26}, fmt.Sprintf("%d of %d", s.Conflict+1, n), 13, white)
		if c.iconButton(box{c.width - 60, y + 5, 28, 26}, "nextConflict", "Next conflict", rightIcon, true) {
			s.SelectConflict(s.Conflict + 1)
		}
	}
	return 89
}
