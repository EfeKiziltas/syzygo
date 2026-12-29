package ui

import (
	"fmt"
	"image"
	"math"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/analysis"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func countLabel(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

const (
	overviewTitle  = 53
	overviewNote   = 56
	beatRuler      = 43
	overviewMargin = 24
	conflictGap    = 8
)

func (c canvas) laneHeight() int { return min(36, max(27, c.width/38)) }

// Only wrapped text needs measuring when the overview is off screen.
type conflictSize struct {
	metric        unit.Metric
	width, height int
	text          string
}

func (c canvas) overviewHeight(rows int) int {
	if c.folded {
		return overviewTitle
	}
	if c.session.Score.Hidden != "" {
		return overviewTitle + overviewNote
	}
	h := overviewTitle + beatRuler + rows*c.laneHeight() + overviewMargin
	if len(c.session.Score.Conflicts) != 0 {
		m := &c.explanation
		if m.width != c.width || m.metric != c.gtx.Metric || m.text != c.session.Advice.Text {
			c.conflictText(overviewTitle)
		}
		h += m.height + conflictGap
	}
	return h
}

// Gio can lay out an extra row beyond the bottom of the window for
// keyboard navigation. Leave the controls in the list and draw the
// score once the list has settled on its final scroll position.
type cyclePlot struct {
	sheet    analysis.Sheet
	y        int
	position float64
	playing  bool
}

func (c canvas) overview(rows int, plot *cyclePlot) int {
	score := &c.session.Score
	h := overviewTitle
	c.fill(box{0, 0, c.width, h}, 0, scoreSurface)
	b := box{15, 8, 189, 37}
	heading := "Cycle overview"
	if score.Hidden != "" {
		heading += " · " + score.Hidden
	}
	if clicked, _ := c.hit(b, "overview", heading, true); clicked {
		c.folded = !c.folded
	}
	if c.focusOverview && c.gtx.Enabled() {
		c.gtx.Execute(key.FocusCmd{Tag: &c.controls["overview"].Clickable})
		c.focusOverview = false
	}
	ic := downIcon
	if c.folded {
		ic = rightIcon
	}
	c.icon(box{16, 8, 22, 37}, ic, 21, foreground)
	c.text(box{46, 8, 154, 37}, "Cycle overview", 17, font.Bold, foreground, layout.W)
	if score.Hidden != "" {
		if c.folded {
			return h
		}
		c.label(box{24, h, c.width - 48, 48}, score.Hidden, 14, grey)
		return h + overviewNote
	}
	cycle := score.Cycle.Float64()
	sheet := score.Layout(c.width, 14)
	per, count := sheet.PerLine, sheet.Lines
	position := float64(0)
	playing := c.session.WantPlay && c.state.Playing && c.state.Position.CountLeft == 0
	if playing {
		position = math.Mod(c.state.Position.Beat, cycle)
		if !c.follow && count > 1 && c.takeClick(c.controls["follow"]) {
			c.follow = true
			c.gtx.Execute(op.InvalidateCmd{})
		}
		if c.follow {
			c.page = int(position) / per
		}
	} else {
		c.follow = true
	}
	c.page = min(max(0, c.page), count-1)
	c.line(203, 16, 203, 37, edge)
	c.readLabel("cycleLength", box{222, 8, 95, 37}, score.Cycle.Label("beat"), 15, foreground)
	c.line(319, 16, 319, 37, edge)
	for i := range 3 {
		c.dot(341+i*7, 26, 2, grey)
	}
	c.readLabel("meetings", box{370, 8, 145, 37}, score.MeetingLabel, 15, foreground)
	if n := len(score.Conflicts); n == 0 {
		c.icon(box{519, 8, 21, 37}, checkIcon, 17, mint)
		c.readLabel("conflictCount", box{545, 8, 84, 37}, score.ConflictLabel, 14, grey)
	} else {
		label := score.ConflictLabel
		c.navigateConflicts(per)
		if clicked, _ := c.hit(box{516, 8, 113, 37}, "conflicts", "Show "+label, true); clicked {
			c.folded = false
			c.page = int(score.Conflicts[c.session.Conflict].At.Float64()) / per
			c.follow = false
		}
		c.label(box{520, 8, 110, 37}, label+" ›", 14, warning)
	}
	if count > 1 {
		c.pageControls(sheet, playing)
	}
	if c.folded {
		return h
	}
	y := h
	if len(score.Conflicts) > 0 {
		y += c.conflict(y)
	}
	*plot = cyclePlot{sheet: sheet, y: y, position: position, playing: playing}
	top := y + beatRuler
	floor := top + rows*c.laneHeight()
	if score.HasChokes || len(score.Conflicts) > 0 {
		c.trackHover(box{sheet.Left, top - 5, c.width - sheet.Left, floor - top + 5}, &c.mark)
	}
	return floor + overviewMargin
}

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
	score := &c.session.Score
	line := plot.sheet.Line(c.page)
	left, first, stop, xAt := plot.sheet.Left, line.First, line.Stop, line.X
	rowH := c.laneHeight()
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
	for i, lane := range score.Lanes {
		// Include the hit area just above a marked step.
		start := top + i*rowH
		if offset+c.px(start-6) >= height {
			break
		}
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
	if plot.playing && plot.position >= float64(first) && plot.position < stop && offset+c.px(y+20) < height {
		x := xAt(plot.position)
		c.fill(box{x - 1, y + 25, 2, floor - y - 23}, 0, foreground)
		for j := range 6 {
			c.fill(box{x - 6 + j, y + 20 + j, 12 - 2*j, 1}, 0, foreground)
		}
		return true
	}
	return false
}

// Apply a page turn before deciding which arrows are available. The
// range stays visible while the player follows a different page.
func (c canvas) pageControls(sheet analysis.Sheet, playing bool) {
	before := c.page
	if c.page > 0 && c.takeClick(c.controls["prevPage"]) {
		c.page--
	}
	if c.page < sheet.Lines-1 && c.takeClick(c.controls["nextPage"]) {
		c.page++
	}
	if c.page != before {
		c.follow = false
		c.gtx.Execute(op.InvalidateCmd{})
	}
	hasPrevious, hasNext := c.page > 0, c.page < sheet.Lines-1
	showFollow := playing && !c.follow
	// A reader can press a button and give it focus in one action.
	// Check the actual focus before an arrow is disabled or Follow
	// disappears. The nearest button may change the conflict instead.
	losesFocus := func(id string, enabled bool) bool {
		b := c.controls[id]
		return !enabled && b != nil && c.gtx.Focused(&b.Clickable)
	}
	refocus := c.gtx.Enabled() && !c.nav.pointer && c.nav.restore.tag == nil &&
		(losesFocus("follow", showFollow) || losesFocus("prevPage", hasPrevious) || losesFocus("nextPage", hasNext))
	prev, next := box{c.width - 188, 12, 30, 29}, box{c.width - 46, 12, 30, 29}
	for _, b := range []box{prev, next} {
		c.fill(b, 5, button)
		c.stroke(b, 5, edge)
	}
	area := box{c.width - 158, 8, 112, 37}
	if showFollow {
		follow := box{prev.x - 84, 12, 72, 29}
		// Leave room for the conflict count in a compact window.
		if follow.x < 637 {
			area.y, area.h = 3, 19
			follow = box{area.centre() - 36, 24, 72, 24}
		}
		c.chip(follow, "follow", "Follow", "Follow playhead", false, mint)
	}
	c.iconButton(prev, "prevPage", "Previous beats", leftIcon, hasPrevious)
	line := sheet.Line(c.page)
	label := fmt.Sprintf("%d–%d of %d", line.First+1, line.Last, sheet.Beats)
	size := 13
	if sheet.Beats >= 1000 {
		size = 12
	}
	c.centreLabel(area, label, size, foreground)
	if c.access != nil {
		c.expose("cyclePage", area, AccessItem{Role: "text", Label: "Beats " + label})
	}
	c.iconButton(next, "nextPage", "Next beats", rightIcon, hasNext)
	if refocus {
		id := "nextPage"
		if !hasNext {
			id = "prevPage"
		}
		c.nav.restore = focusSite{tag: &c.controls[id].Clickable, id: id}
	}
}

func (c canvas) stepConflict(delta, per int) {
	s := c.session
	s.SelectConflict(s.Conflict + delta)
	c.page = int(s.Score.Conflicts[s.Conflict].At.Float64()) / per
	c.folded, c.follow = false, false
	c.gtx.Execute(op.InvalidateCmd{})
}

func (c canvas) navigateConflicts(per int) {
	// Choose the conflict before laying out its page, explanation and
	// controls. All three must describe the same beat on a page turn.
	if !c.folded && len(c.session.Score.Conflicts) > 1 {
		if c.takeClick(c.controls["prevConflict"]) {
			c.stepConflict(-1, per)
		}
		if c.takeClick(c.controls["nextConflict"]) {
			c.stepConflict(1, per)
		}
	}
	for _, id := range []string{"conflicts", "prevConflict", "nextConflict"} {
		btn := c.controls[id]
		if btn == nil || !c.gtx.Focused(&btn.Clickable) {
			continue
		}
		tag := &btn.Clickable
		for {
			ev, ok := c.gtx.Event(key.Filter{Focus: tag, Name: key.NameLeftArrow}, key.Filter{Focus: tag, Name: key.NameRightArrow})
			if !ok {
				break
			}
			if k, ok := ev.(key.Event); ok && k.State == key.Press {
				delta := 1
				if k.Name == key.NameLeftArrow {
					delta = -1
				}
				c.stepConflict(delta, per)
			}
		}
	}
}

func (c canvas) conflictText(y int) op.CallOp {
	s := c.session
	macro := op.Record(c.gtx.Ops)
	height := 9
	height += max(23, c.paragraph(29, y+height, c.width-235, s.Advice.Reason, 14, font.Bold, warning)+5)
	height += c.paragraph(29, y+height, c.width-60, s.Advice.Steps, 12, font.Normal, grey) + 6
	height += c.paragraph(29, y+height, c.width-60, s.Advice.Suggestion, 14, font.Normal, foreground) + 9
	c.explanation = conflictSize{c.gtx.Metric, c.width, height, s.Advice.Text}
	return macro.Stop()
}

func (c canvas) conflict(y int) int {
	s := c.session
	n := len(s.Score.Conflicts)
	text := c.conflictText(y)
	height := c.explanation.height
	c.fill(box{16, y, c.width - 32, height}, 6, conflictSurface)
	if c.access != nil {
		c.expose("conflict", box{24, y, c.width - 220, height}, AccessItem{Role: "text", Label: s.Advice.Text})
	}
	text.Add(c.gtx.Ops)
	if n > 1 {
		label := fmt.Sprintf("%d of %d", s.Conflict+1, n)
		c.iconButton(box{c.width - 184, y + 5, 28, 26}, "prevConflict", "Previous conflict", leftIcon, true)
		area := box{c.width - 150, y + 5, 84, 26}
		c.centreLabel(area, label, 13, foreground)
		if c.access != nil {
			c.expose("conflictIndex", area, AccessItem{Role: "text", Label: "Conflict " + label})
		}
		c.iconButton(box{c.width - 60, y + 5, 28, 26}, "nextConflict", "Next conflict", rightIcon, true)
	}
	return height + conflictGap
}
