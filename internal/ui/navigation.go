package ui

import (
	"cmp"
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
)

// A list may lay out a neighbour before the first visible row. Keep row
// numbers for geometry and stable tags for identity. Only enabled controls
// in the current dialog or main window participate.
type focusSite struct {
	tag       event.Tag
	id, group string
	row, line int
	b         box
	selected  bool
}

type navigation struct {
	sites                    []focusSite
	last, back               focusSite
	modal, entering, pointer bool
	restore                  focusSite
	space, enter             buttonKey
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

func (n *navigation) buttonKeys(gtx layout.Context) {
	var focused *widget.Clickable
	if !gtx.Focused(nil) {
		for _, site := range n.sites {
			if gtx.Focused(site.tag) {
				focused, _ = site.tag.(*widget.Clickable)
				break
			}
		}
	}
	n.space.read(gtx, key.NameSpace, focused)
	n.enter.read(gtx, key.NameReturn, focused)
}

func (b *buttonKey) read(gtx layout.Context, name key.Name, focused *widget.Clickable) {
	if b.owner != focused {
		b.owner = nil
	}
	for b.down || focused != nil {
		filter := withRelease(nil, name)
		if !b.down {
			filter.Focus = focused
		}
		ev, ok := gtx.Event(filter)
		if !ok {
			return
		}
		k := ev.(key.Event)
		if k.State == key.Press {
			if !b.down {
				b.down = true
				if k.Modifiers == 0 {
					b.owner = focused
				}
			}
			continue
		}
		if b.owner != nil && k.Modifiers == 0 {
			b.owner.Click()
		}
		*b = buttonKey{}
	}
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
		line := c.tabLine
		if line == 0 {
			line = b.mid()
		}
		c.nav.sites = append(c.nav.sites, focusSite{
			tag: tag, id: id, group: c.group, row: c.slot, line: line, b: b, selected: selected,
		})
	}
}

func (n *navigation) find(site focusSite) int {
	if site.tag == nil {
		return -1
	}
	for i, other := range n.sites {
		if other.tag == site.tag || site.id != "" && other.id == site.id {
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
func (v *View) navigate(gtx layout.Context, top int, heights []int) {
	n := &v.nav
	if n.modal && n.pointer {
		n.back = focusSite{}
	}
	if len(n.sites) == 0 || n.modal != v.modalOpen() {
		return
	}
	current := -1
	for i, s := range n.sites {
		if gtx.Focused(s.tag) {
			current = i
			break
		}
	}
	target := current
	if n.restore.tag != nil {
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
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameTab, Optional: key.ModShift})
		if !ok {
			break
		}
		k, ok := ev.(key.Event)
		if !ok || k.State != key.Press {
			continue
		}
		var old focusSite
		if target >= 0 {
			old = n.sites[target]
		}
		slices.SortStableFunc(n.sites, func(a, b focusSite) int {
			return cmp.Or(cmp.Compare(a.row, b.row), cmp.Compare(a.line, b.line), cmp.Compare(a.b.x, b.b.x))
		})
		target = n.find(old)
		if k.Modifiers.Contain(key.ModShift) {
			if target < 0 {
				target = 0
			}
			target = (target + len(n.sites) - 1) % len(n.sites)
		} else {
			target = (target + 1) % len(n.sites)
		}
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
	if !n.modal && s.row > 0 && (s.tag != n.last.tag || s.row != n.last.row) {
		p := &v.list.Position
		start := top + rowTop(*p, heights, s.row)
		a := start + gtx.Dp(unit.Dp(s.b.y-4))
		z := start + gtx.Dp(unit.Dp(s.b.y+s.b.h+4))
		if delta := min(0, a-top) + max(0, z-gtx.Constraints.Max.Y); delta != 0 {
			p.Offset += delta
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	n.last = s
}
