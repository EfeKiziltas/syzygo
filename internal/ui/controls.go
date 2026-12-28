package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

type control struct {
	widget.Clickable
	secondary struct{ tag byte }
	since     time.Time
}

// Only a pointer activation ends a physical press in this frame. Keyboard
// and assistive actions follow the same focus path as a requested Click.
func (w *control) pointerClick(now time.Time) bool {
	h := w.History()
	return len(h) > 0 && h[len(h)-1].End.Equal(now) && !h[len(h)-1].Cancelled
}

var (
	addIcon   = newIcon(icons.ContentAdd)
	minusIcon = newIcon(icons.ContentRemove)
	checkIcon = newIcon(icons.NavigationCheck)
	downIcon  = newIcon(icons.NavigationExpandMore)
	leftIcon  = newIcon(icons.NavigationChevronLeft)
	rightIcon = newIcon(icons.NavigationChevronRight)
	closeIcon = newIcon(icons.NavigationClose)
	moreIcon  = newIcon(icons.NavigationMoreVert)
	trashIcon = newIcon(icons.ActionDelete)
)

// hit registers a stable target. A control key includes the track identity,
// while its accessible label uses the current position in the score.
func (c canvas) hit(b box, id, name string, enabled bool) (pressed, secondary bool) {
	w := c.controls[id]
	if w == nil {
		w = &control{}
		c.controls[id] = w
	}
	gtx := c.gtx
	if !enabled {
		gtx = gtx.Disabled()
	}
	pressed = w.Clicked(gtx)
	if pressed {
		gtx.Execute(op.InvalidateCmd{})
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &w.secondary, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			// A mouse action ends a text edit and frees Space for transport.
			gtx.Execute(key.FocusCmd{})
			c.session.Editor.End()
			secondary = e.Buttons.Contain(pointer.ButtonSecondary)
		}
	}
	if gtx.Focused(&w.Clickable) {
		c.focused = true
		c.stroke(b.inset(-2), 6, mint)
	}
	c.at(b, func(inner layout.Context) {
		if !enabled {
			inner = inner.Disabled()
		}
		w.Layout(inner, func(gtx layout.Context) layout.Dimensions {
			semantic.Button.Add(gtx.Ops)
			semantic.LabelOp(name).Add(gtx.Ops)
			if enabled {
				pointer.CursorPointer.Add(gtx.Ops)
			}
			pass := pointer.PassOp{}.Push(gtx.Ops)
			event.Op(gtx.Ops, &w.secondary)
			pass.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
	})
	if !enabled || !gtx.Enabled() {
		return false, false
	}
	if w.Hovered() {
		if w.since.IsZero() {
			w.since = gtx.Now
		}
	} else {
		w.since = time.Time{}
	}
	return pressed, secondary
}

func (c canvas) hint(b box, id, message string) {
	w := c.controls[id]
	if w == nil || w.since.IsZero() || !w.Hovered() || !c.gtx.Enabled() {
		return
	}
	wait := w.since.Add(480 * time.Millisecond)
	if c.gtx.Now.Before(wait) {
		c.gtx.Execute(op.InvalidateCmd{At: wait})
		return
	}
	width := min(c.width-20, 20+len([]rune(message))*7)
	x := max(8, min(b.centre()-width/2, c.width-width-8))
	bg := box{x, b.y + b.h + 6, width, 28}
	macro := op.Record(c.gtx.Ops)
	c.fill(bg, 5, rgb(0x35373b))
	c.stroke(bg, 5, edge)
	c.centreLabel(bg, message, 12, white)
	op.Defer(c.gtx.Ops, macro.Stop())
}

func (c canvas) iconButton(b box, id, name string, icon *widget.Icon, enabled bool) bool {
	click, _ := c.hit(b, id, name, enabled)
	col := white
	if !enabled {
		col = rgb(0x64666a)
	} else if c.controls[id].Hovered() {
		c.fill(b, 6, button)
	}
	c.icon(b, icon, 20, col)
	if enabled {
		c.hint(b, id, name)
	}
	return click
}

func (c canvas) chip(b box, id, label, name string, on bool, tint ink) bool {
	click, _ := c.hit(b, id, name, true)
	fg := white
	if on {
		c.fill(b, 5, tint)
		fg = dark
	} else {
		base := button
		if c.controls[id].Hovered() {
			base = border
		}
		c.gradient(b, 5, base, rgb(0x202124))
		c.stroke(b, 5, edge)
	}
	c.centreLabel(b, label, 13, fg)
	return click
}

func (c canvas) stepper(b box, id, name string, value, low, high int) int {
	side := min(b.h, b.w/3)
	c.gradient(b, 5, button, rgb(0x202123))
	c.stroke(b, 5, edge)
	left, right := box{b.x, b.y, side, b.h}, box{b.x + b.w - side, b.y, side, b.h}
	lower, _ := c.hit(left, id+"/minus", "Decrease "+name, value > low)
	raise, _ := c.hit(right, id+"/plus", "Increase "+name, value < high)
	for _, x := range []int{left.x + side, right.x} {
		c.line(x, b.y+2, x, b.y+b.h-2, border)
	}
	minus, plus := white, white
	if value == low {
		minus = soft
	}
	if value == high {
		plus = soft
	}
	c.icon(left, minusIcon, 16, minus)
	c.icon(right, addIcon, 16, plus)
	c.centreLabel(box{b.x + side, b.y, b.w - 2*side, b.h}, fmt.Sprint(value), 14, white)
	if lower {
		return max(low, value-1)
	}
	if raise {
		return min(high, value+1)
	}
	return value
}

type slider struct {
	widget.Float
	tag struct{ id byte }
}

// slider edits percentages or dB. The caller records a complete drag as one
// undo step. Dragging uses the rail's extent, leaving room for the thumb.
func (c canvas) slider(b box, id, name string, value, low, high int, tint ink, change func(int)) {
	s := c.sliders[id]
	if s == nil {
		s = &slider{}
		c.sliders[id] = s
	}
	left := b.x + 7
	span := b.w - 14
	if span <= 0 {
		return
	}
	was := s.Dragging()
	if !was {
		s.Value = float32(value-low) / float32(high-low)
	}
	updated := s.Update(c.gtx)
	if !was && (s.Dragging() || updated) {
		c.gtx.Execute(key.FocusCmd{})
		c.session.Editor.Begin()
	}
	if updated {
		change(low + int(math.Round(float64(s.Value)*float64(high-low))))
		c.gtx.Execute(op.InvalidateCmd{})
	}
	if !s.Dragging() && (was || updated) {
		c.session.Editor.End()
	}
	if c.gtx.Focused(&s.tag) {
		c.focused = true
		c.stroke(b, 4, mint)
	}
	for {
		ev, ok := c.gtx.Event(key.FocusFilter{Target: &s.tag}, key.Filter{Focus: &s.tag, Name: key.NameLeftArrow}, key.Filter{Focus: &s.tag, Name: key.NameRightArrow})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			n := 1
			if e.Name == key.NameLeftArrow {
				n = -1
			}
			value = min(high, max(low, value+n))
			change(value)
			c.gtx.Execute(op.InvalidateCmd{})
		}
	}
	c.at(box{left, b.y, span, b.h}, func(gtx layout.Context) {
		defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Min}).Push(gtx.Ops).Pop()
		semantic.LabelOp(fmt.Sprintf("%s %d", name, value)).Add(gtx.Ops)
		event.Op(gtx.Ops, &s.tag)
		s.Layout(gtx, layout.Horizontal, 6)
	})
	width := int(float32(span)*s.Value + .5)
	c.fill(box{left, b.mid() - 3, span, 6}, 3, rgb(0x404246))
	c.fill(box{left, b.mid() - 3, width, 6}, 3, tint)
	c.dot(left+width, b.mid()+1, 8, alpha(dark, 110))
	c.dot(left+width, b.mid(), 7, white)
}
