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
	tabs      int
	escape    bool
}

type readerKeys []readerBatch

func (keys readerKeys) cancelled() bool {
	for _, batch := range keys {
		if batch.escape {
			return true
		}
	}
	return false
}

type readerInput struct {
	id      uint64
	file    MenuAction
	batches readerKeys
}

// This is the last published field. A press on an editable number
// opens the text field in place of its slider on the next layout.
func (a *accessState) editor(id uint64, press bool) *AccessItem {
	for i := range a.items {
		item := &a.items[i]
		if item.ID == id && (item.Role == "editor" || press && item.Role == "slider" && item.CanPress) {
			return item
		}
	}
	return nil
}

// The reader can visit other controls on the way to a selection.
// Keep typing with the last field request before the next command.
func (v *View) keepReaderKeys(gtx layout.Context) {
	a := v.access
	if a == nil {
		return
	}
	if a.text.file.Name != "" {
		v.collectReader(gtx, nil, &a.text.batches)
		return
	}
	var last *accessEvent
	var item *AccessItem
	for i := range a.pending {
		cmd := &a.pending[i]
		if cmd.menu.Name != "" {
			if v.asksPath(cmd.menu.Name) {
				v.collectReader(gtx, nil, &cmd.typing)
				return
			}
			break
		}
		if field := a.editor(cmd.ID, cmd.Action == "press"); field != nil {
			last, item = cmd, field
		}
	}
	if last == nil {
		return
	}
	if name := v.collectReader(gtx, item, &last.typing); name != "" {
		file := accessEvent{menu: MenuAction{Version: v.menuVersion, Name: name}}
		v.collectReader(gtx, nil, &file.typing)
		a.pending = append(a.pending, file)
	}
}

// A named Save leaves the field open. Other file commands start a
// separate run of typing, even when the dialog is still waiting.
func (v *View) asksPath(name string) bool {
	if v.lab != nil {
		return false
	}
	switch name {
	case "open", "saveAs", "midi", "svg", "wav":
		return true
	case "save":
		return v.session.Path == ""
	}
	return false
}

// A nil item denotes the filename. AppKit handles its own keyboard
// input, so consume stray keys from Gio while a sheet is opening.
func (v *View) collectReader(gtx layout.Context, item *AccessItem, dest *readerKeys) string {
	tag := v.nav.focused(gtx).tag
	var b readerBatch
	filters := []event.Filter{key.FocusFilter{Target: tag}}
	if item == nil {
		filters = append(filters, dialogKeys...)
	} else {
		// Leave a different focused field its own last digits.
		if _, ok := tag.(*widget.Editor); tag == nil || ok && v.access.ids[tag] != item.ID {
			return ""
		}
		b.selection = item.Selection
		b.focused = item.Role == "editor" && item.Focused && !v.access.resetFocus
		filters = append(filters, editCommands...)
		if v.lab == nil && !v.busy && !v.modalOpen() {
			filters = append(filters, saveKey, openKey, exportKey, overviewKey)
		}
		if item.Role == "slider" {
			filters = append(filters, leavingKeys...)
		}
	}
	var file string
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if item == nil && v.nativePanels {
			continue
		}
		if k, ok := e.(key.Event); ok {
			name := fileCommand(k)
			if item == nil && (name != "" || k.Name == "N") {
				continue
			}
			if v.asksPath(name) && v.filePress(gtx, k) {
				file = name
				break
			}
		}
		b.add(e)
	}
	if len(b.events) != 0 || b.escape || b.tabs != 0 {
		*dest = append(*dest, b)
	}
	return file
}

func (b *readerBatch) add(e event.Event) {
	switch k := e.(type) {
	case key.FocusEvent:
		return
	case key.Event:
		switch k.Name {
		case key.NameTab:
			b.tabs += tabStep(k)
			return
		case key.NameEscape:
			b.escape = b.escape || k.State == key.Press
			return
		case key.NameSpace:
			// The separate edit event carries the space.
			return
		}
	}
	b.events = append(b.events, e)
}

func (u *fieldUpdate) afterReader(gtx layout.Context, k *textKeys, actions fieldActions) {
	a := u.access
	if a == nil {
		return
	}
	batches := u.history.first
	var prior *AccessItem
	if len(batches) > 0 {
		u.history.first = nil
	} else {
		if a.text.id == 0 || a.ids[u.field] != a.text.id {
			return
		}
		prior = a.editor(a.text.id, false)
		if prior == nil {
			return
		}
		batches = a.text.batches
		a.text = readerInput{}
	}
	// Record the reader's selection or replacement in its own Undo step
	// before applying keys. Use the same input router as normal typing.
	u.history.breakTyping()
	u.apply(gtx, k, nil, actions, false)
	a.committing = false
	for _, b := range batches {
		u.desktop, u.entering = b.selection, !b.focused
		u.apply(gtx, k, b.events, actions, true)
		u.submitted = u.submitted || b.escape
		a.tabs += b.tabs
	}
	u.desktop, u.entering = TextRange{}, true
	if prior != nil {
		u.desktop, u.entering = prior.Selection, !prior.Focused || a.resetFocus
	}
}
