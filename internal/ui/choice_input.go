package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
)

// Save can fall between two digits. On a named pattern the second
// digit still belongs to the field. For Untitled it starts a filename.
type choiceInput struct {
	untitled bool
	atSave   *string
	escape   bool
	path     readerBatch
}

var escapeKey = key.Filter{Name: key.NameEscape}

func (in *choiceInput) save(text string) {
	if in.atSave == nil && !in.escape {
		in.atSave = &text
	}
}

// Keep Escape in order with Save, including when both the edit and
// the request for a filename can finish before the next redraw.
func (in *choiceInput) take(e event.Event) bool {
	if k, ok := e.(key.Event); ok && k.Name == key.NameEscape {
		in.escape = in.escape || k.State == key.Press
		return true
	}
	if in.escape {
		return true
	}
	if in.untitled && in.atSave != nil {
		in.path.add(e)
		return true
	}
	return false
}

func (c canvas) readChoice(d *chooser) bool {
	var actions fieldActions
	if c.canSaveEdit() {
		actions.choice = &choiceInput{untitled: c.session.Path == ""}
	}
	changed, submitted := c.dialogField(&d.field, &d.history, &d.focus, actions)
	if changed {
		d.message = ""
	}
	in := actions.choice
	if in == nil || d.focus {
		return submitted
	}
	// Tab can leave focus on Apply or Cancel instead of the field.
	for {
		e, ok := c.gtx.Event(namedSave, escapeKey)
		if !ok {
			break
		}
		if !in.take(e) && e.(key.Event).State == key.Press {
			d.save = true
		}
	}
	if d.save {
		d.save = false
		in.save(d.field.Text())
	}
	if in.atSave == nil {
		if in.escape {
			c.dismissChoice()
		}
		return submitted
	}
	if err := c.editInstrument(d, *in.atSave); err != nil {
		c.choiceResult(d, err)
		return false
	}
	if in.untitled {
		c.dismissChoice()
		if !in.escape {
			c.save()
			c.focusSavePath(in.path)
		}
		return false
	}
	c.save()
	if in.escape || *in.atSave == d.field.Text() {
		c.dismissChoice()
		return false
	}
	// Later typing stays in the field. Apply or Quit can accept that
	// edit separately, after the worker took its snapshot.
	row, err := c.session.Editor.Selected(d.target)
	if err != nil {
		c.choiceResult(d, err)
		return false
	}
	d.row = row
	return submitted
}

// Hold the keyboard for the portable file prompt until its first
// layout. Gio drops typing sent to a window without a focus target.
func (c canvas) focusSavePath(path readerBatch) {
	d := c.dialog
	if d == nil || d.native {
		return
	}
	if len(path.events) != 0 {
		d.history.first = readerKeys{path}
	}
	event.Op(c.gtx.Ops, &d.path)
	c.gtx.Event(key.FocusFilter{Target: &d.path})
	c.gtx.Execute(key.FocusCmd{Tag: &d.path})
}
