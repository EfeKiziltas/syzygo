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
	if gtx.Focused(nil) || gtx.Focused(fieldButton{}) {
		v.releaseFocus(gtx)
	}
	// The idle input has no bounds or pointer actions.
	defer clip.Rect(image.Rectangle{}).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, idleInput{})
	gtx.Event(key.FocusFilter{Target: idleInput{}})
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

// Buttons open their fields on release. Reserve input on press
// so earlier keys stay with the control that had focus. The
// same handover lets Undo reach the pattern before entering notation.
func (v *View) fieldTransfer(gtx layout.Context, r *rowState) (number, notation fieldFocus, shortcut key.Event) {
	toNotes := r != nil && !gtx.Focused(&r.notation) && firstPress(gtx, presses(fieldPress{&r.notation}))
	if !toNotes && !firstPress(gtx, pointer.Filter{Target: fieldButton{}, Kinds: pointer.Press | pointer.Release}) {
		shortcut = v.fileShortcut(gtx)
		if shortcut.Name == "" {
			return sameField, sameField, shortcut
		}
	}
	previous := v.nav.focused(gtx)
	gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
	switch {
	case v.number != nil && previous.tag == &v.number.field:
		number = leavingField
	case r != nil && previous.tag == &r.notation:
		notation = leavingField
	case previous.tag != nil:
		v.leaveControl(gtx, previous)
	}
	if toNotes {
		gtx.Execute(key.FocusCmd{Tag: &r.notation})
		notation = enteringField
	}
	return number, notation, shortcut
}

// A file shortcut can arrive between typing into the current part
// and typing a filename. Save on a named pattern has no text field.
func (v *View) fileShortcut(gtx layout.Context) key.Event {
	if v.lab != nil || v.busy {
		return key.Event{}
	}
	save := saveKey
	if v.session.Path != "" {
		save.Required, save.Optional = key.ModShortcut|key.ModShift, 0
	}
	// AppKit replays Export Overview without Option to avoid starting
	// an accent. Only listen for that handoff inside a native text edit.
	var overviewMenu event.Filter
	if v.nativePanels && v.textFocused(gtx) {
		overviewMenu = key.Filter{Name: "E", Required: key.ModCommand | key.ModCtrl}
	}
	for {
		ev, ok := gtx.Event(save, openKey, exportKey, overviewKey, overviewMenu)
		if !ok {
			return key.Event{}
		}
		if k := ev.(key.Event); k.State == key.Press {
			if k.Name == "E" && k.Modifiers == key.ModCommand|key.ModCtrl {
				k.Modifiers = overviewKey.Required
			}
			return k
		}
	}
}

func firstPress(gtx layout.Context, filter pointer.Filter) bool {
	for {
		ev, ok := gtx.Event(filter)
		if !ok {
			return false
		}
		if p := ev.(pointer.Event); p.Kind == pointer.Release || p.Kind == pointer.Press && p.Buttons.Contain(pointer.ButtonPrimary) {
			return true
		}
	}
}

// Key commands are untagged. Process the ones before the click
// with their original control so a pending Paste or Return cannot
// reach the field that is about to open.
func (v *View) leaveControl(gtx layout.Context, previous focusSite) {
	filters := make([]event.Filter, 0, 1+len(editCommands)+len(leavingKeys))
	filters = append(filters, key.FocusFilter{Target: previous.tag})
	filters = append(filters, editCommands...)
	filters = append(filters, leavingKeys...)
	c := canvas{View: v, gtx: gtx}
	button, _ := previous.tag.(*widget.Clickable)
	// A later click takes precedence over opening another field.
	if previous.opensField {
		button = nil
	}
	v.nav.keepPress(button)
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
			switch k.Name {
			case key.NameReturn:
				v.nav.enter.handle(k, button)
			case key.NameSpace:
				if previous.tag == (idleInput{}) {
					c.shortcut(k)
				} else {
					v.nav.space.handle(k, button)
				}
			case "Z":
				if k.State == key.Press {
					name := "undo"
					if k.Modifiers.Contain(key.ModShift) {
						name = "redo"
					}
					c.command(MenuAction{Name: name})
					previous.adjustment = 0
				}
			default:
				if i := previous.adjustment; i > 0 {
					c.nudgeKey(previous.tag, &v.nav.adjustments[i-1], k)
				}
			}
		}
	}
}
