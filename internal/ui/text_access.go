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

func (a *accessState) item(id uint64) *AccessItem {
	for i := range a.items {
		if a.items[i].ID == id {
			return &a.items[i]
		}
	}
	return nil
}

// The last published field can still be a button or slider. Use the
// same targets that open a field on Return or a click.
func (v *View) readerField(cmd *accessEvent) *AccessItem {
	item := v.access.item(cmd.ID)
	if item == nil || item.Role == "editor" {
		return item
	}
	if cmd.Action == "press" && item.CanPress {
		for _, site := range v.nav.sites {
			if site.opensField && v.access.ids[site.tag] == cmd.ID {
				return item
			}
		}
	}
	return nil
}

// A dialog remembers its initiating button for Cancel. Match that
// same button before handing any early typing to the new field.
func (a *accessState) keysForPress(tag event.Tag) readerKeys {
	if a != nil && a.text.id != 0 && a.ids[tag] == a.text.id {
		return a.text.batches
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
		if field := v.readerField(cmd); field != nil {
			last, item = cmd, field
		}
	}
	if last == nil {
		return
	}
	if last.FromField != 0 {
		v.finishReaderField(gtx, last.FromField)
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

// Pressing a different control ends text composition through AppKit.
// Put all keys up to that point in the old editor's normal input batch.
// Only the matching editor can hand later typing to the new field.
func (v *View) finishReaderField(gtx layout.Context, id uint64) {
	k := v.textInput
	if k == nil || !gtx.Focused(k.field) || v.access.ids[k.field] != id {
		return
	}
	filters := []event.Filter{key.FocusFilter{Target: k.field}}
	filters = append(filters, editCommands...)
	if v.session.Path != "" && v.lab == nil && !v.busy {
		filters = append(filters, namedSave)
	}
	editing := false
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		k.batch = append(k.batch, e)
		switch msg := e.(type) {
		case key.EditEvent:
			editing = true
		case key.SelectionEvent:
			editing = false
		case key.CompositionEvent:
			// Gio also clears composition inside a normal insertion,
			// between the edit and the new selection.
			if !editing && msg.Start < 0 {
				v.access.leaving = k.field
				return
			}
		}
	}
}

// Save and Undo before the end of composition still belong to the
// previous field, ahead of the reader request that took focus away.
func (a *accessState) beforeKeys(e *widget.Editor) bool {
	return a != nil && a.leaving != e && len(a.pending) > 0
}

// A nil item denotes the filename. AppKit handles its own keyboard
// input, so consume stray keys from Gio while a sheet is opening.
func (v *View) collectReader(gtx layout.Context, item *AccessItem, dest *readerKeys) string {
	tag := v.nav.focused(gtx).tag
	var b readerBatch
	filters := []event.Filter{key.FocusFilter{Target: tag}}
	if item != nil {
		if tag == nil {
			return ""
		}
		// Until the old field has finished, its last digits stay there.
		if field, ok := tag.(*widget.Editor); ok && field != v.access.leaving && v.access.ids[field] != item.ID {
			return ""
		}
	}
	dialog := item == nil || item.Role == "button"
	if dialog {
		filters = append(filters, dialogKeys...)
	} else {
		b.selection = item.Selection
		b.focused = item.Role == "editor" && item.Focused && !v.access.resetFocus
		filters = append(filters, editCommands...)
		if v.lab == nil && !v.busy && !v.modalOpen() {
			filters = append(filters, saveKey, openKey, exportKey, overviewKey)
		}
		// Tab and Escape after a change of editor follow the new
		// field. An earlier Escape can still close track settings.
		if item.Role == "slider" || v.access.leaving != nil {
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
			if dialog && (name != "" || k.Name == "N") {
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
		prior = a.item(a.text.id)
		if prior == nil || prior.Role != "editor" {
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
