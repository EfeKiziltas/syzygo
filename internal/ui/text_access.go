package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

// The reader can select a step just before the drummer types. Each
// redraw in between can change the selection sent to the desktop.
type readerBatch struct {
	selection TextRange
	focused   bool
	events    []event.Event
}

type readerInput struct {
	id      uint64
	batches []readerBatch
}

// This is the last published field. The reader may already have moved
// the caret in the widget since the window laid out that text.
func (a *accessState) editor(id uint64) *AccessItem {
	for i := range a.items {
		item := &a.items[i]
		if item.ID == id && item.Role == "editor" {
			return item
		}
	}
	return nil
}

// The reader can visit other controls on the way to a selection.
// Keep typing with the last field request before the next command.
// Another focused field still gets its own final digits.
func (v *View) keepReaderKeys(gtx layout.Context) {
	a := v.access
	if a == nil || len(a.pending) == 0 {
		return
	}
	var last *accessEvent
	var item *AccessItem
	for i := range a.pending {
		cmd := &a.pending[i]
		if cmd.menu.Name != "" {
			break
		}
		if field := a.editor(cmd.ID); field != nil {
			last, item = cmd, field
		}
	}
	if last == nil {
		return
	}
	tag := v.nav.focused(gtx).tag
	if tag == nil {
		return
	}
	if _, ok := tag.(*widget.Editor); ok && a.ids[tag] != last.ID {
		return
	}
	filters := append([]event.Filter{key.FocusFilter{Target: tag}}, editCommands...)
	if v.lab == nil && v.session.Path != "" && !v.busy && !v.modalOpen() {
		filters = append(filters, namedSave)
	}
	var keys []event.Event
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if _, focus := ev.(key.FocusEvent); !focus {
			keys = append(keys, ev)
		}
	}
	if len(keys) == 0 {
		return
	}
	last.typing = append(last.typing, readerBatch{item.Selection, item.Focused && !a.resetFocus, keys})
}

func (u *fieldUpdate) afterReader(gtx layout.Context, k *textKeys, actions fieldActions) {
	a := u.access
	if a == nil || a.text.id == 0 || a.ids[u.field] != a.text.id {
		return
	}
	prior := a.editor(a.text.id)
	if prior == nil {
		return
	}
	// Record the reader's selection or replacement in its own Undo step
	// before applying keys. Use the same input router as normal typing.
	u.history.breakTyping()
	u.apply(gtx, k, nil, actions, false)
	a.committing = false
	for _, b := range a.text.batches {
		u.desktop, u.entering = b.selection, !b.focused
		u.apply(gtx, k, b.events, actions, true)
	}
	u.desktop, u.entering = prior.Selection, !prior.Focused || a.resetFocus
	a.text = readerInput{}
}
