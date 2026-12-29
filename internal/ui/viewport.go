package ui

import (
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
	_, _, _, _, height := g.pads(t, bpm)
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
