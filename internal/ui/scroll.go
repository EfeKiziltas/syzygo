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

// The editor and Sound Lab both keep the transport above a list of
// uneven rows. Use the same pixel offset for the thumb, keys and reader.
type bodyScroll struct {
	widget.Scrollbar
	next    int
	pending bool
}

func (s *bodyScroll) seek(px int) {
	s.next, s.pending = px, true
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
	travel := total - height
	if travel <= 0 || height <= 0 || !gtx.Enabled() || c.modalOpen() || c.lab != nil && c.busy {
		c.scroll = nil
		return
	}
	if c.scroll == nil {
		c.scroll = new(bodyScroll)
	}
	s := c.scroll
	offset := min(travel, max(0, -rowTop(c.list.Position, heights, 0)))
	// Leave an overlap so a control cut by one page fits on the next.
	page := max(1, height-max(c.px(64), height/5))
	b := box{c.width - 8, y + 1, 8, c.dp(gtx.Constraints.Max.Y) - y - 2}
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

func (c canvas) scrollKeys(s *bodyScroll, offset, travel, page int) {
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
