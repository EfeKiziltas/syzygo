package ui

import (
	"image"
	"math"
	"strconv"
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
	amount *amountText
	widget.Clickable
	trackAction      trackAction
	step             stepButton
	secondary        struct{ tag byte }
	since            time.Time
	drag             dragHandle
	binding          any
	visible, enabled bool
}

// One marker follows the pointer for Save and Undo. The other records
// whether a new progress line could shift the pressed control.
type savePress struct{}

func (c canvas) watchPress(ops *op.Ops) {
	if c.lab != nil || c.modalOpen() {
		return
	}
	event.Op(ops, savePress{})
	event.Op(ops, &c.saveNotice)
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
	return c.target(b, id, name, enabled, semantic.Button, false)
}

// Some buttons change content drawn earlier in the same frame. Consume
// their click before layout only if the previous target still applies.
func (c canvas) takeClick(w *control) bool {
	if w == nil || !w.enabled || !c.gtx.Enabled() || w.binding != c.binding || !w.Clicked(c.gtx) {
		return false
	}
	c.nav.pointer = w.pointerClick(c.gtx.Now)
	c.endEdit()
	c.gtx.Execute(op.InvalidateCmd{})
	return true
}

func (c canvas) target(b box, id, name string, enabled bool, role semantic.ClassOp, selected bool) (pressed, secondary bool) {
	w := c.controls[id]
	enabled = enabled && c.gtx.Enabled()
	if w == nil || w.binding != c.binding || w.enabled != enabled {
		w = &control{binding: c.binding, enabled: enabled}
		c.controls[id] = w
	}
	w.visible = true
	gtx := c.gtx
	if !enabled {
		area := clip.Rect(c.rect(b)).Push(gtx.Ops)
		role.Add(gtx.Ops)
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		semantic.EnabledOp(false).Add(gtx.Ops)
		area.Pop()
		return false, false
	}
	c.register(&w.Clickable, id, b, selected)
	c.exposeButton(w, id, name, b, role, selected)
	pressed = c.takeClick(w)
	if pressed && c.textButton && gtx.Focused(&w.Clickable) {
		// Move focus before Clickable.Layout can read the first letter.
		gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &w.secondary, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			c.nav.pointer = true
			// A mouse action ends a text edit and frees Space for transport.
			c.pointerFocus(gtx)
			// A press on a number may already have started its drag.
			if c.edit.owner != &w.drag {
				c.endEdit()
			}
			secondary = e.Buttons.Contain(pointer.ButtonSecondary)
		}
	}
	if gtx.Focused(&w.Clickable) {
		c.focused = true
		c.stroke(b.inset(-2), 6, mint)
	}
	c.at(b, func(inner layout.Context) {
		w.Layout(inner, func(gtx layout.Context) layout.Dimensions {
			role.Add(gtx.Ops)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			semantic.LabelOp(name).Add(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			pass := pointer.PassOp{}.Push(gtx.Ops)
			event.Op(gtx.Ops, &w.secondary)
			c.watchPress(gtx.Ops)
			pass.Pop()
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
	})
	if c.textButton {
		c.watchFieldButton(b)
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
	c.tooltip(b, bg, message, tipSurface)
}

func (c canvas) iconButton(b box, id, name string, icon *widget.Icon, enabled bool) bool {
	click, _ := c.hit(b, id, name, enabled)
	col := foreground
	if !enabled {
		col = subdued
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
	role := semantic.Button
	if c.group != "" {
		role = semantic.RadioButton
	}
	return c.selectable(b, id, label, name, on, tint, role)
}

func (c canvas) selectable(b box, id, label, name string, on bool, tint ink, role semantic.ClassOp) bool {
	click, _ := c.target(b, id, name, true, role, on)
	fg := foreground
	if on {
		c.fill(b, 5, tint)
		fg = onAccent
	} else {
		base := button
		if c.controls[id].Hovered() {
			base = border
		}
		c.gradient(b, 5, base, buttonBase)
		c.stroke(b, 5, edge)
	}
	c.centreLabel(b, label, 13, fg)
	return click
}

// Keep the input target together with the name read aloud.
type controlLabel struct {
	id, name string
}

type stepperLabels struct {
	amount, minus, plus controlLabel
}

func stepperText(id, name string) stepperLabels {
	return stepperLabels{
		amount: controlLabel{id + "/value", name},
		minus:  controlLabel{id + "/minus", "Decrease " + name},
		plus:   controlLabel{id + "/plus", "Increase " + name},
	}
}

func (c canvas) stepper(b box, labels stepperLabels, style numberStyle, source setting) {
	n := source.bind(c.View)
	if n.set == nil {
		return
	}
	amount, decrease, increase := labels.amount, labels.minus, labels.plus
	n = c.stepValue(amount.id, decrease.id, increase.id, n)
	value, low, high := n.value, n.low, n.high
	side := min(b.h, (b.w-28)/2)
	c.gradient(b, 5, button, buttonBase)
	c.stroke(b, 5, edge)
	left, right := box{b.x, b.y, side, b.h}, box{b.x + b.w - side, b.y, side, b.h}
	c.hit(left, decrease.id, decrease.name, value > low)
	c.amount(box{b.x + side, b.y, b.w - 2*side, b.h}, amount.id, amount.name, style, source, n)
	c.hit(right, increase.id, increase.name, value < high)
	c.bindSteps(decrease.id, increase.id, source)
	for _, x := range []int{left.x + side, right.x} {
		c.line(x, b.y+2, x, b.y+b.h-2, border)
	}
	minus, plus := foreground, foreground
	if value == low {
		minus = soft
	}
	if value == high {
		plus = soft
	}
	c.icon(left, minusIcon, 16, minus)
	c.icon(right, addIcon, 16, plus)
	if style == spacing {
		c.hint(left, decrease.id, spacingTip)
		c.hint(right, increase.id, spacingTip)
	}
}

// The slider moves in whole steps. The labels use the unit shown
// next to it, including hundredths of a second for sound length.
type sliderReading struct {
	name, unit       string
	scale            float64
	value, low, high int
}

type slider struct {
	last                      sliderReading
	title, rangeHint, reading string
	drag                      dragHandle
	tag                       struct{ id byte }
	span                      int
	visible, enabled          bool
}

func (s *slider) Dragging() bool { return s.drag.down }

func (s *slider) describe(name string, n integer, unit string, scale float64) {
	key := sliderReading{name, unit, scale, n.value, n.low, n.high}
	if s.last == key {
		return
	}
	format := func(value int) string {
		if scale == 1 {
			return strconv.Itoa(value)
		}
		return strconv.FormatFloat(float64(value)/scale, 'f', -1, 64)
	}
	suffix := ""
	if unit != "" {
		suffix = " " + unit
	}
	s.reading = format(n.value) + suffix
	s.title = name + " " + s.reading
	if s.last.low != n.low || s.last.high != n.high || s.last.unit != unit || s.last.scale != scale {
		s.rangeHint = "Adjust from " + format(n.low) + " to " + format(n.high) + suffix + " with the arrow keys"
	}
	s.last = key
}

type faderLabels struct {
	slider, amount controlLabel
}

func faderText(id, name string) faderLabels {
	return faderLabels{
		slider: controlLabel{id, name},
		amount: controlLabel{id + "/value", "Edit " + name},
	}
}

func (c canvas) fader(b, field box, labels faderLabels, source setting, tint ink, style numberStyle) {
	n := source.bind(c.View)
	if n.set == nil {
		return
	}
	slider, amount := labels.slider, labels.amount
	n = c.readAmount(amount.id, n, false)
	n.value = c.adjust(b, slider, adjustment{setting: source}, n, tint, style.unit(), "", 1)
	c.amount(field, amount.id, amount.name, style, source, n)
}

// Read the release position, even when the OS combined the last motion
// and release in the same event. Keep the press and all moves in one edit.
func (c canvas) adjust(b box, label controlLabel, source adjustment, n integer, tint ink, unit, help string, scale float64) int {
	id, name := label.id, label.name
	s := c.sliders[id]
	if s == nil || s.enabled != c.gtx.Enabled() {
		s = &slider{enabled: c.gtx.Enabled()}
		c.sliders[id] = s
	}
	s.visible = true
	left, span := b.x+7, b.w-14
	if span <= 0 {
		return n.value
	}
	n.value = c.trackDrag(c.gtx, &s.drag, n, max(1, s.span))
	c.register(&s.tag, id, b, false)
	if c.gtx.Focused(&s.tag) {
		c.focused = true
		c.stroke(b, 4, mint)
	}
	for {
		if _, ok := c.gtx.Event(key.FocusFilter{Target: &s.tag}); !ok {
			break
		}
	}
	n.value = c.nudge(&s.tag, n)
	if c.gtx.Enabled() {
		c.nav.adjustable(source)
	}
	s.describe(name, n, unit, scale)
	c.exposeNumber(&s.tag, b, name, n, scale, s.reading, help)
	value, low, high := n.value, n.low, n.high
	c.at(box{left, b.y, span, b.h}, func(gtx layout.Context) {
		s.span = gtx.Constraints.Min.X
		margin := c.px(6)
		defer clip.Rect(image.Rect(-margin, 0, s.span+margin, gtx.Constraints.Min.Y)).Push(gtx.Ops).Pop()
		semantic.LabelOp(s.title).Add(gtx.Ops)
		semantic.DescriptionOp(s.rangeHint).Add(gtx.Ops)
		event.Op(gtx.Ops, &s.tag)
		c.watchPress(gtx.Ops)
		event.Op(gtx.Ops, &s.drag)
	})
	width := int(math.Round(float64(span) * float64(value-low) / float64(high-low)))
	c.fill(box{left, b.mid() - 3, span, 6}, 3, sliderTrack)
	c.fill(box{left, b.mid() - 3, width, 6}, 3, tint)
	c.dot(left+width, b.mid()+1, 8, thumbShadow)
	c.dot(left+width, b.mid(), 7, thumb)
	return value
}
