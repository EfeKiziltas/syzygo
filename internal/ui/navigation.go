package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// A list may lay out a neighbour before the first visible row. Keep row
// numbers for geometry and stable tags for identity. Only enabled controls
// in the current dialog or main window participate.
type focusSite struct {
	tag                  event.Tag
	id, group            string
	row                  int
	b                    box
	selected, opensField bool
	adjustment           int
}

type navigation struct {
	listTop                  int
	rowY                     [document.MaxTracks + 3]int
	sites                    []focusSite
	adjustments              []adjustment
	viewport                 image.Point
	scale                    float32
	last, back               focusSite
	modal, entering, pointer bool
	restore                  focusSite
	tab                      tabMove
	space, enter             buttonKey
	readerPress              *widget.Clickable
	file                     key.Event
	queuedFile               bool // The key has already queued the request.
	block                    struct{ marker byte }
}

// Gio reports auto-repeat as another press. Keep the key with the
// original button until release, even if a different control takes
// focus or the original is replaced during an output change.
type buttonKey struct {
	down  bool
	owner *widget.Clickable
}

// WindowBlur forgets keys that may be released in another application.
// The focused control and any unfinished text stay in place.
func (v *View) WindowBlur() {
	v.nav.space, v.nav.enter = buttonKey{}, buttonKey{}
	v.order.held = ""
	v.quitHeld = false
	if v.drag == nil && v.edit.last.IsZero() {
		v.endEdit() // Finish an arrow nudge even if its key-up goes elsewhere.
	}
}

// Gio decides which events to keep from the previous frame's filters.
// Listen for release with any modifiers, including when both events
// arrive together. Each action checks its modifiers on press.
func withRelease(tag event.Tag, name key.Name) key.Filter {
	return key.Filter{Focus: tag, Name: name, Optional: ^key.Modifiers(0)}
}

// A mouse press may just have transferred focus from a button
// to an editor. Give that field Return and Space before retiring
// the previous frame's keyboard targets.
func (n *navigation) begin(gtx layout.Context, modal bool) {
	site := n.focused(gtx)
	focused, _ := site.tag.(*widget.Clickable)
	if focused != nil && n.readerPress == focused {
		// The reader moved focus after the last navigation pass.
		// A dialog opened by this press must return to this button.
		n.last = site
	}
	n.keepPress(focused)
	// Field buttons have already read Return and Space in sequence
	// with file shortcuts. Leave subsequent keys for the new field.
	switch {
	case !site.opensField:
		n.space.read(gtx, key.NameSpace, focused)
		n.enter.read(gtx, key.NameReturn, focused)
	case n.readerPress == focused:
		// The reader has already pressed the button. Even the first
		// Return or arrow key should reach the field it is opening.
		gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
	}
	n.readerPress = nil
	clear(n.adjustments)
	n.adjustments = n.adjustments[:0]
	clear(n.sites)
	n.sites = n.sites[:0]
	n.pointer = false
	n.scope(modal)
}

func (n *navigation) activate(k key.Event, button *widget.Clickable) bool {
	if k.Name == key.NameSpace {
		return n.space.handle(k, button)
	}
	return n.enter.handle(k, button)
}

func (n *navigation) keepPress(focused *widget.Clickable) {
	if n.space.owner != focused {
		n.space.owner = nil
	}
	if n.enter.owner != focused {
		n.enter.owner = nil
	}
}

func (n *navigation) focused(gtx layout.Context) focusSite {
	if gtx.Focused(idleInput{}) {
		return focusSite{tag: idleInput{}}
	}
	if !gtx.Focused(nil) {
		for _, site := range n.sites {
			if gtx.Focused(site.tag) {
				return site
			}
		}
	}
	return focusSite{}
}

func (b *buttonKey) read(gtx layout.Context, name key.Name, focused *widget.Clickable) {
	for b.down || focused != nil {
		filter := withRelease(nil, name)
		if !b.down {
			filter.Focus = focused
		}
		ev, ok := gtx.Event(filter)
		if !ok {
			return
		}
		b.handle(ev.(key.Event), focused)
	}
}

func (b *buttonKey) handle(k key.Event, focused *widget.Clickable) bool {
	if k.State == key.Press {
		if !b.down {
			b.down = true
			if k.Modifiers == 0 {
				b.owner = focused
			}
		}
		return false
	}
	click := b.owner != nil && k.Modifiers == 0
	if click {
		b.owner.Click()
	}
	*b = buttonKey{}
	return click
}

func (v *View) modalOpen() bool {
	return v.dialog != nil || v.chooser != nil || v.confirmClose || v.session.Offer != nil || v.details != nil
}

func (n *navigation) scope(modal bool) {
	if n.modal == modal {
		return
	}
	if modal {
		n.back = focusSite{}
		if !n.pointer {
			n.back = n.last
		}
		n.restore = focusSite{}
	} else {
		n.restore = n.back
	}
	n.sites = n.sites[:0]
	n.modal, n.entering = modal, modal
	n.tab = tabMove{}
	n.last = focusSite{}
}

func (v *View) shield(gtx layout.Context) {
	// Do not pass wheel or pointer events to the list under a question.
	defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops).Pop()
	tag := &v.nav.block
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -100000, Max: 100000}}); !ok {
			break
		}
	}
	event.Op(gtx.Ops, tag)
}

func (c canvas) choices(group string) canvas {
	c.group = group
	return c
}

// Changing the sound behind a button retires a press on its predecessor.
// The name shown to the player is allowed to change without changing this key.
func (c canvas) bound(identity any) canvas {
	c.binding = identity
	return c
}

func (v *View) retireControls() {
	for id, w := range v.controls {
		if !w.visible {
			delete(v.controls, id)
		}
		w.visible = false
	}
	for id, s := range v.sliders {
		if !s.visible {
			delete(v.sliders, id)
		}
		s.visible = false
	}
}

func (c canvas) register(tag event.Tag, id string, b box, selected bool) {
	if c.gtx.Enabled() {
		// After a dialog the same button can have a new input tag.
		// Restore focus before it reads events so the focus ring,
		// reader and text selection all return on the first frame.
		n := &c.nav
		if !n.pointer && n.restore.matches(tag, id) && !c.gtx.Focused(tag) {
			c.gtx.Execute(key.FocusCmd{Tag: tag})
		}
		c.nav.sites = append(c.nav.sites, focusSite{
			tag: tag, id: id, group: c.group, row: c.slot, b: b, selected: selected,
		})
	}
}

// Keep the displayed bindings alongside their Tab stops until the
// next frame can deliver the final arrow key before a click.
func (n *navigation) adjustable(source adjustment) {
	n.adjustments = append(n.adjustments, source)
	n.sites[len(n.sites)-1].adjustment = len(n.adjustments)
}

func (s focusSite) matches(tag event.Tag, id string) bool {
	return s.tag != nil && (s.tag == tag || s.id != "" && s.id == id)
}

func (n *navigation) find(site focusSite) int {
	if site.tag == nil {
		return -1
	}
	for i, other := range n.sites {
		if site.matches(other.tag, other.id) {
			return i
		}
	}
	return -1
}

func (n *navigation) neighbour(src focusSite, dir key.Name) int {
	best, score := -1, 1<<30
	for i, site := range n.sites {
		if site.group != src.group || site.row != src.row {
			continue
		}
		x, y := site.b.centre()-src.b.centre(), site.b.mid()-src.b.mid()
		switch dir {
		case key.NameLeftArrow:
			x = -x
		case key.NameUpArrow:
			x, y = -y, x
		case key.NameDownArrow:
			x, y = y, x
		}
		if x <= 3 {
			continue
		}
		if dir == key.NameLeftArrow || dir == key.NameRightArrow {
			if y > 3 || y < -3 {
				continue
			}
		}
		if cost := x*4096 + max(y, -y); cost < score {
			best, score = i, cost
		}
	}
	return best
}

func (n *navigation) nearby(last focusSite) int {
	best, score := -1, 1<<30
	for i, s := range n.sites {
		// Losing a control must not start typing in a nearby field or
		// divert Undo to its private text history.
		if _, field := s.tag.(*widget.Editor); field {
			continue
		}
		x, y, d := s.b.centre()-last.b.centre(), s.b.mid()-last.b.mid(), s.row-last.row
		value := max(d, -d)*1000000 + max(x, -x) + 3*max(y, -y)
		if last.group != "" && s.group != last.group {
			value += 50000
		}
		if value < score {
			best, score = i, value
		}
	}
	return best
}

// Tab follows reading order. Direction keys stay inside a choice grid
// and find the nearest column in an incomplete final row.
func (v *View) navigate(gtx layout.Context, top int, heights []int, before layout.Position) {
	v.holdInput(gtx)
	v.recordRows(top, heights)
	n := &v.nav
	if n.modal && n.pointer {
		n.back = focusSite{}
	}
	if len(n.sites) == 0 || n.modal != v.modalOpen() {
		return
	}
	v.focusAfterScroll(gtx, top, heights, before)
	current := -1
	for i, s := range n.sites {
		if gtx.Focused(s.tag) {
			current = i
			break
		}
	}
	target := current
	if n.pointer || n.restore.tag != nil {
		n.tab = tabMove{}
	}
	if n.tab.row != 0 {
		target = n.resumeTab()
	} else if n.restore.tag != nil {
		target = n.find(n.restore)
		if target < 0 {
			target = n.nearby(n.restore)
		}
		n.restore = focusSite{}
	} else if n.entering && current < 0 && !n.pointer {
		for i, s := range n.sites {
			if s.group == "" {
				continue
			}
			if target < 0 {
				target = i
			}
			if s.selected {
				target = i
				break
			}
		}
	} else if current < 0 && !n.pointer && n.last.id != "" {
		// Editing the selected sound can replace a control's click
		// target. Move keyboard focus without inheriting a held key
		// or delayed click. Leave an explicit Escape alone.
		if i := n.find(n.last); i < 0 {
			target = n.nearby(n.last)
		} else if n.sites[i].tag != n.last.tag {
			target = i
		}
	}
	n.entering = false
	target = v.tabTarget(gtx, target, heights)
	if n.tab.row != 0 {
		return
	}
	if target >= 0 && n.sites[target].group != "" {
		tag := n.sites[target].tag
		for {
			ev, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameLeftArrow}, key.Filter{Focus: tag, Name: key.NameRightArrow}, key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow})
			if !ok {
				break
			}
			if k, ok := ev.(key.Event); ok && k.State == key.Press {
				if i := n.neighbour(n.sites[target], k.Name); i >= 0 {
					target = i
				}
			}
		}
	}
	if target < 0 {
		n.last = focusSite{}
		return
	}
	s := n.sites[target]
	if !gtx.Focused(s.tag) {
		gtx.Execute(key.FocusCmd{Tag: s.tag})
		gtx.Execute(op.InvalidateCmd{})
	}
	if !n.modal && s.row > 0 && v.scroll != nil {
		v.revealFocus(gtx, top, heights, s)
	}
	n.last = s
}

// Presses refer to the layout already on screen. Remember the top
// of each row in pixels, including the list's current scroll position.
func (v *View) recordRows(top int, heights []int) {
	v.nav.listTop = top
	for i := 1; i < len(heights); i++ {
		v.nav.rowY[i] = top + rowTop(v.list.Position, heights, i)
	}
}

func (n *navigation) at(click pointer.Event) focusSite {
	p := image.Pt(int(click.Position.X), int(click.Position.Y))
	c := canvas{gtx: layout.Context{Metric: unit.Metric{PxPerDp: n.scale}}}
	for _, s := range n.sites {
		if s.row != 0 && p.Y < n.listTop {
			continue
		}
		local := p.Sub(image.Pt(0, n.rowY[s.row]))
		if local.In(c.rect(s.b)) {
			return s
		}
	}
	return focusSite{}
}

func (n *navigation) numberAt(click pointer.Event) focusSite {
	s := n.at(click)
	if s.adjustment > 0 && s.opensField {
		return s
	}
	return focusSite{}
}
