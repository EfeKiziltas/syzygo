package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

type fieldPress struct{ editor *widget.Editor }

type fieldButton struct{}
type fileInput struct{}
type idleInput struct{}

// Register a button that opens an editor. The pointer tag only marks
// its position in the input queue. The original button handles clicks.
func (c canvas) opensField() canvas {
	c.textButton = true
	return c
}

func (c canvas) watchFieldButton(b box) {
	c.nav.sites[len(c.nav.sites)-1].opensField = true
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, fieldButton{})
}

// Gio needs glyph positions when a cursor key arrives before the
// field's first redraw. Measure without drawing or taking input.
func (c canvas) focusField(e *widget.Editor) bool {
	measure := op.Record(c.gtx.Ops)
	c.editorStyle(e).Layout(c.gtx.Disabled())
	measure.Stop()
	c.gtx.Execute(key.FocusCmd{Tag: e})
	return c.gtx.Focused(e)
}

// Gio drops text sent with no focus. Keep it until the window can
// direct a click to a number or a line of notation. The target accepts
// no edits, leaving Space and Tab free.
func (v *View) holdInput(gtx layout.Context) {
	if !gtx.Enabled() || v.modalOpen() {
		return
	}
	if gtx.Focused(nil) || gtx.Focused(fieldButton{}) || gtx.Focused(fileInput{}) {
		v.releaseFocus(gtx)
	}
	// These tags have zero area here. The last registration of a shared
	// Gio tag sets the coordinate system for all its hits. Keep button
	// positions relative to the window, even in a scrolled list.
	defer clip.Rect(image.Rectangle{}).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, idleInput{})
	event.Op(gtx.Ops, fieldButton{})
	event.Op(gtx.Ops, savePress{})
	event.Op(gtx.Ops, &v.saveNotice)
	gtx.Event(key.FocusFilter{Target: idleInput{}})
}

// A number button may also be draggable. Keep its temporary focus
// until it can hand any typing to the new field.
func (v *View) pointerFocus(gtx layout.Context) {
	if !gtx.Focused(fieldButton{}) {
		v.releaseFocus(gtx)
	}
}

func (v *View) releaseFocus(gtx layout.Context) {
	var target event.Tag
	if !v.modalOpen() {
		target = idleInput{}
	}
	gtx.Execute(key.FocusCmd{Tag: target})
}

func keysFree(gtx layout.Context) bool {
	return gtx.Focused(nil) || gtx.Focused(idleInput{})
}

func presses(target event.Tag) pointer.Filter {
	return pointer.Filter{Target: target, Kinds: pointer.Press}
}

// Notation takes focus on press. A button opens its field on
// release. Read both markers together to preserve the click order.
func fieldClick(gtx layout.Context, r *rowState) pointer.Event {
	var line pointer.Filter
	if r != nil && !gtx.Focused(&r.notation) {
		line = presses(fieldPress{&r.notation})
	}
	return firstPointer(gtx, line, pointer.Filter{Target: fieldButton{}, Kinds: pointer.Release})
}

func firstPointer(gtx layout.Context, filters ...event.Filter) pointer.Event {
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return pointer.Event{}
		}
		e := ev.(pointer.Event)
		if e.Kind == pointer.Release || e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonPrimary) {
			return e
		}
	}
}

// Separate earlier input from the new field. A held press already
// ends the previous edit even if the click has yet to complete.
func (v *View) fieldTransfer(gtx layout.Context, r *rowState, readKeys bool) (number, notation fieldFocus, click pointer.Event) {
	click = fieldClick(gtx, r)
	previous := v.nav.focused(gtx)
	if click.Kind != 0 || firstPointer(gtx, presses(fieldButton{})).Kind == pointer.Press {
		gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
	} else if !readKeys || !v.nextField(gtx, previous) {
		return sameField, sameField, click
	}
	number, notation = v.leaveField(gtx, previous, r)
	if click.Kind == pointer.Press {
		gtx.Execute(key.FocusCmd{Tag: &r.notation})
		notation = enteringField | pressedField
	} else if click.Kind == pointer.Release {
		v.fileClick(gtx, click)
	}
	return number, notation, click
}

func (v *View) leaveField(gtx layout.Context, previous focusSite, r *rowState) (number, notation fieldFocus) {
	switch {
	case v.number != nil && previous.tag == &v.number.field:
		number = leavingField
	case r != nil && previous.tag == &r.notation:
		notation = leavingField
	case previous.tag != nil:
		v.leaveControl(gtx, previous)
	}
	return number, notation
}

// Finish the field's focus events before Gio processes the click.
// That way the click's own focus request waits for the next frame
// and cannot pull the filename back into the part.
func (v *View) finishFieldClick(gtx layout.Context, e *widget.Editor) {
	if v.nativePanels && v.nav.file.Name != "" {
		// A system sheet owns the keys after the shortcut. Consume
		// them before Gio can defer them past a quick cancellation.
		c := canvas{View: v, gtx: gtx}
		c.shortcuts(v.nav.file, v.session.Editor.Pattern())
		v.nav.queuedFile = true
		v.nav.file = key.Event{}
		c.discardDialogKeys()
	}
	gtx.Event(key.FocusFilter{Target: e})
}

func (v *View) nextField(gtx layout.Context, previous focusSite) bool {
	changed, _ := v.nextChange(gtx, previous, false)
	return changed
}

// Find the first change of field. Return can open a number, then
// Save As can start a filename, all before the next redraw. Stop at
// each change so the previous control only sees its own keystrokes.
// A file shortcut can precede the first press. Read the marker
// in the same pass or the filename can reach the old editor.
func (v *View) nextChange(gtx layout.Context, previous focusSite, watchTaps bool) (bool, pointer.Event) {
	files := v.lab == nil && !v.busy && v.nav.file.Name == ""
	adjusting := previous.adjustment > 0 && v.canReadTaps()
	button, _ := previous.tag.(*widget.Clickable)
	activate := previous.opensField && button != nil
	if activate {
		if button == v.nav.readerPress {
			return false, pointer.Event{}
		}
		v.nav.keepPress(button)
	} else if !files && !adjusting && !watchTaps {
		return false, pointer.Event{}
	}
	save := saveKey
	if v.session.Path != "" && !adjusting {
		// Save on a named pattern has no text field.
		save.Required, save.Optional = key.ModShortcut|key.ModShift, 0
	}
	// Keep the filters on the stack, including while a fader is focused.
	var filters [4 + 2 + 2 + len(adjustmentKeys)]event.Filter
	n := 0
	if files {
		filters[0], filters[1], filters[2], filters[3] = save, openKey, exportKey, overviewKey
		n = 4
	}
	if watchTaps {
		filters[n] = v.saveNotice.filter()
		n++
	}
	if activate {
		filters[n] = withRelease(button, key.NameReturn)
		filters[n+1] = withRelease(button, key.NameSpace)
		n += 2
	}
	if adjusting {
		filters[n] = undoKey
		n++
		n += copy(filters[n:], adjustmentKeys[:])
	}
	c := canvas{View: v, gtx: gtx}
	for {
		ev, ok := gtx.Event(filters[:n]...)
		if !ok {
			return false, pointer.Event{}
		}
		if p, ok := ev.(pointer.Event); ok {
			if v.saveNotice.track(p) {
				return false, p
			}
			continue
		}
		k := ev.(key.Event)
		if adjusting && c.editKey(previous, k) {
			continue
		}
		if k.Name == key.NameReturn || k.Name == key.NameSpace {
			if v.nav.activate(k, button) {
				// Return and Space have pressed the button. Put the file
				// request ahead of any later click in the same frame.
				if v.asksPath(previous.id) && v.canReadTaps() && button.Clicked(gtx) {
					v.menuEvents = append(v.menuEvents, MenuAction{Name: previous.id, Version: v.menuVersion})
					v.nav.last = previous
					v.nav.queuedFile = true
				}
				gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
				return true, pointer.Event{}
			}
			continue
		}
		if v.filePress(gtx, k) {
			v.deferFileKey(gtx, previous, k)
			return true, pointer.Event{}
		}
	}
}

func (v *View) deferFileKey(gtx layout.Context, previous focusSite, k key.Event) {
	k.State = key.Press
	v.nav.file = k
	if previous.tag != nil && previous.tag != (idleInput{}) {
		v.nav.last = previous
	}
	gtx.Execute(key.FocusCmd{Tag: fileInput{}})
}

// AppKit sends both halves together. Its text interpreter can consume
// the Command-Option-E press before it reaches Gio. The matching
// release still marks the end of the notation.
func (v *View) filePress(gtx layout.Context, k key.Event) bool {
	return k.State == key.Press || v.nativePanels && k.Name == overviewKey.Name &&
		k.Modifiers == overviewKey.Required && v.textFocused(gtx)
}

// Key commands are untagged. Process the ones before the click
// with their original control so a pending Paste or Return cannot
// reach the field that is about to open.
func (v *View) leaveControl(gtx layout.Context, previous focusSite) {
	filters := make([]event.Filter, 0, 2+len(editCommands)+len(leavingKeys))
	filters = append(filters, key.FocusFilter{Target: previous.tag})
	filters = append(filters, editCommands...)
	filters = append(filters, leavingKeys...)
	// Read Save alongside Undo when a file sheet takes focus. Both
	// must follow any reader press still waiting for its button.
	sheet := v.nav.file.Name != ""
	if (sheet || previous.adjustment > 0) && v.session.Path != "" {
		filters = append(filters, namedSave)
	}
	c := canvas{View: v, gtx: gtx}
	button := v.leavingButton(previous)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		switch k := ev.(type) {
		case key.FocusEvent:
			if !k.Focus {
				return
			}
		case key.Event:
			action := c.controlKey(&previous, button, k)
			if action == "" {
				continue
			}
			if sheet || action == "play" {
				v.queueCommand(MenuAction{Name: action, Version: v.menuVersion})
			} else {
				c.command(MenuAction{Name: action})
			}
		}
	}
}

// A later click or reader action takes precedence over opening another
// field. A press on an ordinary button still belongs to that button.
func (v *View) leavingButton(site focusSite) *widget.Clickable {
	button, _ := site.tag.(*widget.Clickable)
	if site.opensField {
		button = nil
	}
	v.nav.keepPress(button)
	return button
}

// Handle the original control's keys before giving focus to an editor.
// The caller orders any window command with surrounding file actions.
func (c canvas) controlKey(site *focusSite, button *widget.Clickable, k key.Event) string {
	if site.adjustment > 0 && c.editKey(*site, k) {
		return ""
	}
	switch k.Name {
	case key.NameReturn:
		c.nav.enter.handle(k, button)
	case key.NameSpace:
		if site.tag != (idleInput{}) {
			c.nav.space.handle(k, button)
		} else if c.spacePressed(k) {
			return "play"
		}
	case "S":
		if k.State == key.Press {
			return fileCommand(k)
		}
	case "Z":
		if k.State == key.Press {
			site.adjustment = 0
			return historyCommand(k)
		}
	}
	return ""
}

// A second field, a file command and a tap can all end a number
// before it has appeared. Stop reading at the first one.
func (v *View) afterNumber(gtx layout.Context, r *rowState, site focusSite) (event.Tag, fieldFocus) {
	if v.canReadTaps() && v.saveNotice.down.Kind == pointer.Press {
		v.saveNotice.next(gtx) // release of this number
		changed, tap := v.nextChange(gtx, focusSite{}, true)
		if changed {
			v.nav.last = site
			return fileInput{}, 0
		}
		if tap.Kind != pointer.Press {
			return nil, 0
		}
		if v.tapAt(tap) != (tapTarget{}) {
			retireFieldTap(gtx)
			return idleInput{}, keysOnly
		}
	}
	next := fieldClick(gtx, r)
	switch next.Kind {
	case pointer.Press:
		return &r.notation, 0
	case pointer.Release:
		if v.fileClick(gtx, next) {
			return fileInput{}, 0
		}
		if tag := v.nav.numberAt(next).tag; tag != site.tag {
			return tag, 0
		}
	}
	return nil, 0
}
