package ui

import (
	"image"

	"gioui.org/layout"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

const (
	MinWidth  = 820
	MinHeight = 480
)

// A window manager can provide less space than the requested minimum.
// Scale text, drawing and input together only below the compact layout.
func fitWindow(gtx layout.Context) layout.Context {
	size := gtx.Constraints.Max
	if size.X <= 0 || size.Y <= 0 {
		return gtx
	}
	scale := min(float32(size.X)/MinWidth, float32(size.Y)/MinHeight)
	if gtx.Metric.PxPerDp == 0 {
		gtx.Metric.PxPerDp = 1
	}
	if gtx.Metric.PxPerSp == 0 {
		gtx.Metric.PxPerSp = 1
	}
	if scale < gtx.Metric.PxPerDp {
		gtx.Metric.PxPerSp *= scale / gtx.Metric.PxPerDp
		gtx.Metric.PxPerDp = scale
	}
	return gtx
}

func rowTop(pos layout.Position, heights []int, row int) int {
	start := -pos.Offset
	for i := pos.First; i < row; i++ {
		start += heights[i]
	}
	for i := pos.First - 1; i >= row; i-- {
		start -= heights[i]
	}
	return start
}

func (c canvas) trackHeight(g geometry, t document.Track, bpm int) int {
	_, height := g.pads(t, bpm)
	if t.ID == c.inspector {
		_, _, _, h := c.inspectorGrid(t, len(t.Sounds(c.session.Kit)))
		height += h
	} else if t.Error != "" {
		height += notationHeight
	}
	if w := c.rows[t.ID]; w != nil && w.making && t.Made != nil {
		_, _, _, _, h := c.makerGrid(t)
		height += h
	}
	return c.px(height)
}

// Include unopened rows at their real height to keep the thumb stable
// as a tall inspector enters the window. Reuse rows Gio already drew.
func (c canvas) completeHeights(p document.Pattern, g geometry, heights []int) {
	heights[0] = c.px(columnHeight)
	for i, t := range p.Tracks {
		if heights[i+1] == 0 {
			heights[i+1] = c.trackHeight(g, t, p.BPM)
		}
	}
	heights[len(p.Tracks)+1] = c.px(addTrackHeight)
	if last := len(p.Tracks) + 2; heights[last] == 0 {
		heights[last] = c.px(c.overviewHeight(len(p.Tracks)))
	}
}

// When the window shrinks or moves between screens, make sure Gio
// still lays out the focused row. Otherwise it can retire a field or
// button before revealFocus gets the chance to scroll it into view.
func (c canvas) fitFocusedRow(space int, heights []int) {
	n := &c.nav
	size, scale := image.Pt(c.width, space), c.gtx.Metric.PxPerDp
	resized := size != n.viewport || scale != n.scale
	shorter := space < n.viewport.Y && c.width == n.viewport.X && scale == n.scale
	n.viewport, n.scale = size, scale
	// A sheet may have had focus throughout the resize. Its opener
	// still needs to be in the list when the sheet closes.
	row := n.restore.row
	if row == 0 && resized && c.gtx.Focused(n.last.tag) {
		row = n.last.row
	}
	if row == 0 || row >= len(heights) || c.reveal != 0 {
		return
	}
	// Sound Lab has just one row, with no column headings above it.
	if c.lab == nil {
		c.completeHeights(c.session.Editor.Pattern(), c.geometry(), heights)
	}
	pos := &c.list.Position
	// A notice can take space above the list without reflowing a row.
	// Scroll before drawing so the focused control never drops out of
	// the reader's view, even for the first frame of the notice.
	if shorter && n.restore.row == 0 && pos.First <= row {
		bottom := rowTop(*pos, heights, row) + c.rect(n.last.b).Max.Y
		if bottom > space {
			pos.Offset += bottom - space + c.px(4)
			pos.BeforeEnd = true
		}
	} else if pos.First > row || rowTop(*pos, heights, row) >= space {
		c.list.ScrollTo(row)
	}
}

// Use the same dimensions as the next layout. The list can still hold
// the previous order or a closed panel, and the newly opened controls
// must be in place before the next pointer event.
func (c canvas) showRow(p document.Pattern, g geometry, space int) {
	row := p.Index(c.reveal) + 1
	if row == 0 {
		return
	}
	pos := &c.list.Position
	if row <= pos.First || row >= pos.First+pos.Count {
		c.list.ScrollTo(row)
		return
	}
	start := -pos.Offset
	for i := pos.First; i <= row; i++ {
		if i == 0 {
			start += c.px(columnHeight)
			continue
		}
		h := c.trackHeight(g, p.Tracks[i-1], p.BPM)
		if i == row {
			if h >= space || start < 0 {
				c.list.ScrollTo(row)
			} else if start+h > space {
				pos.Offset += start + h - space
				pos.BeforeEnd = true
			}
			return
		}
		start += h
	}
}
