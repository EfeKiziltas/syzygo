package ui

import (
	"fmt"
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Use the same pixel offset for the thumb, keys and reader.
type scrollState struct {
	widget.Scrollbar
	next    int
	pending bool
}

func (s *scrollState) seek(px int) {
	s.next, s.pending = px, true
}

func (v *View) focusRect(gtx layout.Context, top int, heights []int, s focusSite) image.Rectangle {
	rect := canvas{gtx: gtx}.rect(s.b)
	return rect.Add(image.Pt(0, top+rowTop(v.list.Position, heights, s.row)))
}

// A wheel or trackpad can move a focused control behind the transport.
// Gio may keep the row for layout, so move focus to the visible scrollbar
// before another key can edit a hidden control or its neighbour.
func (v *View) focusAfterScroll(gtx layout.Context, top int, heights []int, before layout.Position) {
	n := &v.nav
	if v.scroll == nil || n.last.row == 0 || n.modal || n.pointer || n.restore.tag != nil || n.tab.row != 0 {
		return
	}
	now := v.list.Position
	if before.First >= len(heights) || rowTop(before, heights, 0) == rowTop(now, heights, 0) || !gtx.Focused(n.last.tag) {
		return
	}
	if i := n.find(n.last); i >= 0 {
		rect := v.focusRect(gtx, top, heights, n.sites[i])
		if rect.In(image.Rectangle{Min: image.Pt(0, top), Max: gtx.Constraints.Max}) {
			return
		}
	}
	n.restore = focusSite{tag: v.scroll, id: "scroll"}
}

// A resize can clip a control without moving keyboard focus. Leave the
// current frame's geometry intact until the reader has seen it.
func (v *View) revealFocus(gtx layout.Context, top int, heights []int, s focusSite) {
	rect := v.focusRect(gtx, top, heights, s)
	bottom := gtx.Constraints.Max.Y
	last := v.nav.last
	if last.tag == s.tag && last.row == s.row && rect.Min.Y >= top && rect.Max.Y <= bottom {
		return
	}
	margin := gtx.Dp(4)
	delta := min(0, rect.Min.Y-top-margin) + max(0, rect.Max.Y-bottom+margin)
	if delta != 0 {
		v.scroll.seek(max(0, delta-rowTop(v.list.Position, heights, 0)))
		gtx.Execute(op.InvalidateCmd{})
	}
}

// Keep the position used for drawing until the last hit and accessibility
// bounds in this frame have been checked. Skip straight to the target row.
func (v *View) finishScroll(heights []int) {
	s := v.scroll
	if s == nil || !s.pending {
		return
	}
	s.pending = false
	if v.modalOpen() || v.order.from != 0 {
		return
	}
	for i, h := range heights {
		if s.next < h {
			v.list.ScrollTo(i)
			v.list.Position.Offset = s.next
			return
		}
		s.next -= h
	}
}

func (c canvas) scrollbar(y int, heights []int, name string) {
	gtx := c.gtx
	height := gtx.Constraints.Max.Y - c.px(y)
	total := 0
	for _, h := range heights {
		total += h
	}
	if total <= height || height <= 0 || !gtx.Enabled() || c.modalOpen() || c.lab != nil && c.busy {
		c.scroll = nil
		return
	}
	if c.scroll == nil {
		c.scroll = new(scrollState)
	}
	b := box{c.width - 8, y + 1, 8, c.dp(gtx.Constraints.Max.Y) - y - 2}
	c.drawScrollbar(c.scroll, b, name, -rowTop(c.list.Position, heights, 0), height, total)
}

func (c canvas) drawScrollbar(s *scrollState, b box, name string, offset, height, total int) {
	gtx := c.gtx
	travel := total - height
	offset = min(travel, max(0, offset))
	// Leave an overlap so a control cut by one page fits on the next.
	page := max(1, height-max(c.px(64), height/5))
	c.register(s, "scroll", b, false)
	for {
		if _, ok := gtx.Event(key.FocusFilter{Target: s}); !ok {
			break
		}
	}
	if gtx.Focused(s) {
		c.focused = true
	}
	if c.order.from == 0 {
		c.scrollKeys(s, offset, travel, page)
		if c.access != nil {
			t := c.exposeNumber(s, b, name, integer{offset, 0, travel, s.seek}, float64(travel), "", "Decrease to scroll up. Increase to scroll down.")
			t.step = page
			t.item.Role = "scrollbar"
			t.item.Value = fmt.Sprintf("%.0f%%", 100*t.item.Number)
		}
	}
	// Keep the full movement range even when the grip has a minimum size.
	thumb := max(float64(height)/float64(total), min(.5, float64(c.px(22))/float64(height)))
	scale := (1 - thumb) / float64(travel)
	start := float64(offset) * scale
	style := material.Scrollbar(c.theme, &s.Scrollbar)
	style.Track.MajorPadding, style.Track.MinorPadding = 0, 1
	style.Indicator.MajorMinLen = 0
	style.Indicator.Color, style.Indicator.HoverColor = c.resolve(soft), c.resolve(grey)
	if gtx.Focused(s) || s.Dragging() {
		style.Indicator.Color = c.resolve(mint)
		style.Indicator.HoverColor = style.Indicator.Color
	}
	c.at(b, func(ctx layout.Context) {
		defer clip.Rect(image.Rectangle{Max: ctx.Constraints.Max}).Push(ctx.Ops).Pop()
		semantic.LabelOp(name).Add(ctx.Ops)
		event.Op(ctx.Ops, s)
		style.Layout(ctx, layout.Vertical, float32(start), float32(start+thumb))
	})
	if delta := s.ScrollDistance(); delta != 0 && c.order.from == 0 {
		s.seek(max(0, min(travel, offset+int(math.Round(float64(delta)/scale)))))
		c.nav.pointer = true
		gtx.Execute(key.FocusCmd{})
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (c canvas) scrollKeys(s *scrollState, offset, travel, page int) {
	if c.typing {
		return
	}
	for {
		ev, ok := c.gtx.Event(key.Filter{Name: key.NamePageUp}, key.Filter{Name: key.NamePageDown},
			key.Filter{Focus: s, Name: key.NameHome}, key.Filter{Focus: s, Name: key.NameEnd},
			key.Filter{Focus: s, Name: key.NameUpArrow}, key.Filter{Focus: s, Name: key.NameDownArrow})
		if !ok {
			return
		}
		k, ok := ev.(key.Event)
		if !ok || k.State != key.Press {
			continue
		}
		switch k.Name {
		case key.NamePageUp:
			offset -= page
		case key.NamePageDown:
			offset += page
		case key.NameUpArrow:
			offset -= c.px(32)
		case key.NameDownArrow:
			offset += c.px(32)
		case key.NameHome:
			offset = 0
		case key.NameEnd:
			offset = travel
		}
		offset = max(0, min(travel, offset))
		s.seek(offset)
		c.gtx.Execute(key.FocusCmd{Tag: s})
		c.gtx.Execute(op.InvalidateCmd{})
	}
}
