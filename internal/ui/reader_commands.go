package ui

import (
	"slices"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
)

// A named Save or a key on a button still belongs to the layout
// before the reader moved to a field.
func (c canvas) beforeReaderKey(site *focusSite, button *widget.Clickable, k key.Event, name string) {
	if k.Name == key.NameEscape {
		c.shortcut(k)
		return
	}
	if name == "" || name == "save" && site.adjustment > 0 {
		name = c.controlKey(site, button, k)
	}
	if name != "" {
		c.menuEvents = append(c.menuEvents, MenuAction{Name: name, Version: c.menuVersion})
	}
}

// A shortcut between two reader actions belongs just after the
// preceding control. Undo and Redo must stay with that control.
func (cmd accessEvent) afterControl(c canvas, site focusSite) []accessEvent {
	// A mouse press releases keyboard focus. A following arrow
	// can no longer adjust the fader.
	if cmd.slide != nil {
		site.adjustment = 0
	}
	var next []accessEvent
	for i, b := range cmd.typing {
		for _, e := range b.events {
			k, ok := e.(key.Event)
			if !ok {
				continue
			}
			if site.tag != nil && len(next) == 0 && c.editKey(site, k) {
				continue
			}
			if k.State != key.Press {
				continue
			}
			action := accessEvent{menu: MenuAction{Version: c.menuVersion}}
			switch k.Name {
			case "Z":
				action.ID = cmd.ID
				action.menu.Name = historyCommand(k)
			case "S":
				action.menu.Name = fileCommand(k)
			default:
				continue
			}
			next = append(next, action)
		}
		if b.tap != 0 {
			// The click releases the reader's focus. Run any later
			// shortcuts only if this click still reaches its target.
			return append(next, cmd.typing[i:].click())
		}
	}
	return next
}

func (keys readerKeys) click() accessEvent {
	action := "press"
	if keys[0].slide != nil {
		action = "drag"
	}
	return accessEvent{
		AccessAction: AccessAction{ID: keys[0].tap, Action: action},
		slide:        keys[0].slide,
		pointer:      true,
		afterText:    true,
		typing:       keys[1:],
	}
}

// Keep only the keys before the first click in a field. Give the
// click and any following keys their own turn ahead of later actions.
func (a *accessState) beforeClick(keys readerKeys) readerKeys {
	for i, b := range keys {
		if b.tap != 0 {
			a.pending = slices.Insert(a.pending, 0, keys[i:].click())
			keys[i].tap, keys[i].slide = 0, nil
			return slices.Clip(keys[:i+1])
		}
	}
	return keys
}

// A fader starts on press. Buttons need a completed click. Check
// again for a visible, enabled target when its turn arrives.
func (v *View) readerTap(gtx layout.Context, down *pointer.Event, p pointer.Event, b *readerBatch) MenuAction {
	if p.Kind == pointer.Press {
		*down = p
		v.queueSlide(gtx, p, b)
		return MenuAction{}
	}
	site, click := v.tapRelease(*down, p)
	*down = pointer.Event{}
	if click.Kind == 0 {
		return MenuAction{}
	}
	var file MenuAction
	if site.opensField && v.asksPath(site.id) {
		file = MenuAction{Name: site.id, pointer: true}
	} else if !v.hasPathField() && v.buttonTap(site).button == nil {
		return MenuAction{}
	}
	w := v.controls[site.id]
	id := v.access.ids[&w.Clickable]
	if id == 0 || !w.Clicked(gtx) {
		return MenuAction{}
	}
	if click.Kind == pointer.Press {
		gtx.Event(presses(&w.secondary))
	}
	b.tap = id
	return file
}

func (dest *readerKeys) tapped(b *readerBatch) {
	*dest = append(*dest, *b)
	*b = readerBatch{}
}

// Put a file sheet after the preceding edits. Give it any typing
// intended for the filename.
func (v *View) readerFile(gtx layout.Context, at int, action MenuAction) {
	action.Version = v.menuVersion
	file := accessEvent{menu: action}
	v.collectReader(gtx, &file)
	a := v.access
	// Later requests refer to controls the sheet is about to cover.
	// An immediate Escape in the portable dialog leaves them in use.
	end := len(a.pending)
	if file.typing.cancelled() {
		end = at
	}
	a.pending = slices.Replace(a.pending, at, end, file)
}

// A named Save leaves the field open. Other file commands start a
// separate run of typing, even when the dialog is still waiting.
func (v *View) asksPath(name string) bool {
	if v.lab != nil {
		return false
	}
	switch name {
	case "open", "saveAs", "midi", "svg", "wav", "export":
		return true
	case "save":
		// A name or knob must be accepted before asking for a path.
		return v.session.Path == "" && !v.canSaveEdit()
	}
	return false
}
