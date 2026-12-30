package ui

import (
	"math"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// A held fader owns the events up to its release. Finish it
// before a reader action can take Save or another press.
func (v *View) continueDrag(gtx layout.Context) {
	v.released = nil
	if v.modalOpen() || v.lab != nil && v.busy {
		return
	}
	if d := v.drag; d != nil {
		v.trackDrag(gtx, d.tag, d.integer, d.span)
	}
	a := v.access
	if a == nil || a.slide == nil {
		return
	}
	// A previous request may still be waiting for a layout. Retire
	// a held press if the request or the fader has disappeared.
	if len(a.pending) == 0 || a.ids[&a.slide.slider.tag] == 0 {
		a.slide = nil
		return
	}
	a.slide.capture(v, gtx)
}

// Dragging a tempo or step count adjusts it relative to the initial value.
// A short click still selects the complete number for typing.
func (c canvas) scrub(b box, w *control) bool {
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, &w.drag)
	return c.released == &w.drag
}

type dragHandle struct{ down bool }

// A zero span means a relative drag on a number. Sliders map the position
// to their full range. The binding lives only until release or cancellation.
type dragEdit struct {
	integer
	tag           *dragHandle
	pointer       pointer.ID
	span, initial int
	start         float32
	moved         bool
}

func (v *View) trackDrag(gtx layout.Context, tag *dragHandle, n integer, span int) int {
	// Read movement and Save together. A gesture reader looking only for
	// pointer events could consume a later position before the shortcut.
	input := pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel}
	for {
		var save event.Filter
		if tag.down && v.lab == nil && v.session.Path != "" && !v.busy && len(v.menuEvents) == 0 {
			save = namedSave
		}
		ev, ok := gtx.Event(input, save)
		if !ok {
			return n.value
		}
		if v.dragEvent(gtx, tag, &n, span, ev) {
			return n.value
		}
	}
}

// A fader waiting for a reader edit and a live drag use the same
// gesture. End this edit at cancellation or release.
func (v *View) dragEvent(gtx layout.Context, tag *dragHandle, n *integer, span int, ev event.Event) bool {
	if k, ok := ev.(key.Event); ok {
		if k.State == key.Press {
			v.save()
		}
		return false
	}
	e := ev.(pointer.Event)
	if e.Kind == pointer.Press {
		if tag.down || e.Source == pointer.Mouse && e.Buttons != pointer.ButtonPrimary {
			return false
		}
		v.pointerFocus(gtx)
		v.beginEdit(tag, time.Time{})
		tag.down = true
		v.drag = &dragEdit{integer: *n, tag: tag, span: span, initial: n.value, start: e.Position.X, pointer: e.PointerID}
	}
	d := v.drag
	if d == nil || d.tag != tag {
		return false
	}
	// Gio cancels the handler without a pointer ID.
	if e.Kind == pointer.Cancel {
		v.endEdit()
		return true
	}
	if e.PointerID != d.pointer {
		return false
	}
	// Match Gio's horizontal drag threshold before taking the pointer.
	if e.Kind == pointer.Drag && e.Priority < pointer.Grabbed && math.Abs(float64(e.Position.X-d.start)) > float64(gtx.Dp(3)) {
		gtx.Execute(pointer.GrabCmd{Tag: tag, ID: e.PointerID})
	}
	next := d.initial
	if d.span == 0 {
		next += int(gtx.Metric.PxToDp(int(e.Position.X-d.start))) / 5
	} else {
		ratio := float64(e.Position.X) / float64(d.span)
		next = d.low + int(math.Round(ratio*float64(d.high-d.low)))
	}
	next = min(d.high, max(d.low, next))
	if next != d.value {
		d.value, n.value, d.moved = next, next, true
		d.set(next)
		gtx.Execute(op.InvalidateCmd{})
	}
	if e.Kind == pointer.Release {
		if d.moved {
			v.released = tag
		}
		v.endEdit()
		// Another press can start a separate edit after Save.
		return true
	}
	return false
}

// A fader press may follow a reader edit waiting for another layout.
// Keep the original fader and the coordinates Gio gave it. The next
// layout can change both the width and the current value.
type queuedSlide struct {
	slider *slider
	span   int
	events []event.Event
	save   bool
}

// Use the original slider's input tag to confirm the hit and get
// its local coordinates. The window-wide marker alone is not a drag.
func (v *View) queueSlide(gtx layout.Context, p pointer.Event, b *readerBatch) {
	a := v.access
	if a.slide != nil || v.lab != nil || p.Source == pointer.Mouse && p.Buttons != pointer.ButtonPrimary {
		return
	}
	s := v.tapAt(p).slider
	if s == nil || s.drag.down || a.ids[&s.tag] == 0 {
		return
	}
	e, ok := gtx.Event(presses(&s.drag))
	if !ok {
		return
	}
	press := e.(pointer.Event)
	if press.Kind != pointer.Press || press.PointerID != p.PointerID {
		return
	}
	b.tap = a.ids[&s.tag]
	b.slide = &queuedSlide{slider: s, span: max(1, s.span), events: []event.Event{press}}
	a.slide = b.slide
	b.slide.capture(v, gtx)
}

// Keep just the last movement on either side of Save. Stop at
// release, even if another press on this fader is already waiting.
func (q *queuedSlide) capture(v *View, gtx layout.Context) {
	input := pointer.Filter{Target: &q.slider.drag, Kinds: pointer.Drag | pointer.Release | pointer.Cancel}
	for {
		var save event.Filter
		if !q.save && !v.busy && v.session.Path != "" {
			save = namedSave
		}
		ev, ok := gtx.Event(input, save)
		if !ok {
			return
		}
		if k, ok := ev.(key.Event); ok {
			if k.State == key.Press {
				q.save = true
				q.events = append(q.events, k)
			}
			continue
		}
		p := ev.(pointer.Event)
		if p.Kind != pointer.Cancel && p.PointerID != q.events[0].(pointer.Event).PointerID {
			continue
		}
		last := len(q.events) - 1
		if prev, ok := q.events[last].(pointer.Event); ok && prev.Kind == pointer.Drag && p.Kind == pointer.Drag {
			q.events[last] = p
		} else {
			q.events = append(q.events, p)
		}
		if p.Kind == pointer.Release || p.Kind == pointer.Cancel {
			v.access.slide = nil
			return
		}
	}
}

func (q *queuedSlide) apply(c canvas, site focusSite) bool {
	s := q.slider
	if c.access.slide == q {
		c.access.slide = nil
	}
	if site.tag != &s.tag || site.adjustment == 0 || c.sliders[site.id] != s {
		return false
	}
	n := c.nav.adjustments[site.adjustment-1].bind(c)
	if n.set == nil {
		return false
	}
	for _, ev := range q.events {
		if c.dragEvent(c.gtx, &s.drag, &n, q.span, ev) {
			break
		}
	}
	return true
}
