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

// Keep typing with the last consecutive action for this field until
// dispatch has rechecked visibility and focus. Another focused field
// still gets its own final digits before the reader takes over.
func (v *View) keepReaderKeys(gtx layout.Context) {
	a := v.access
	if a == nil || len(a.pending) == 0 {
		return
	}
	id := a.pending[0].ID
	item := a.editor(id)
	if item == nil {
		return
	}
	tag := v.nav.focused(gtx).tag
	if tag == nil {
		return
	}
	if _, ok := tag.(*widget.Editor); ok && a.ids[tag] != id {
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
	i := 0
	for i+1 < len(a.pending) && a.pending[i+1].ID == id {
		i++
	}
	last := &a.pending[i]
	last.typing = append(last.typing, readerBatch{item.Selection, item.Focused, keys})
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
	u.desktop, u.entering = prior.Selection, !prior.Focused
	a.text = readerInput{}
}
