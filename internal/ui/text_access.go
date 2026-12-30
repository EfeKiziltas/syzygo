package ui

import (
	"slices"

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
	ended     bool // another reader action or a file sheet followed these keys
	events    []event.Event
	tabs      int
	escape    bool
}

type readerKeys []readerBatch

// Earlier frames may have supplied Save or Undo even if this one
// carried only the end of composition or a file shortcut.
func (keys readerKeys) end() {
	for i := range keys {
		keys[i].ended = true
	}
}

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
	stale   bool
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
	if cmd.Action == "press" && item.CanPress && item.OpensField {
		return item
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
		v.collectReader(gtx, nil, &a.text.batches, false)
		return
	}
	var last *accessEvent
	var item *AccessItem
	for i := range a.pending {
		cmd := &a.pending[i]
		if cmd.menu.Name != "" {
			if v.asksPath(cmd.menu.Name) {
				v.collectReader(gtx, nil, &cmd.typing, false)
				return
			}
			break
		}
		if field := v.readerField(cmd); field != nil {
			if cmd.EndsText && !cmd.afterText {
				// The same request can wait across several frames.
				var file string
				cmd.afterText, file = v.finishReaderField(gtx, last)
				if file != "" {
					v.readerFile(gtx, i, file)
					return
				}
			}
			last, item = cmd, field
		}
	}
	if last == nil {
		return
	}
	after := last.afterText || a.unmarked != nil
	if name := v.collectReader(gtx, item, &last.typing, after); name != "" {
		v.readerFile(gtx, len(a.pending), name)
	}
}

// Put a file sheet after the preceding edits. Give it any typing
// intended for the filename.
func (v *View) readerFile(gtx layout.Context, at int, name string) {
	file := accessEvent{menu: MenuAction{Version: v.menuVersion, Name: name}}
	v.collectReader(gtx, nil, &file.typing, false)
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
	case "open", "saveAs", "midi", "svg", "wav":
		return true
	case "save":
		return v.session.Path == ""
	}
	return false
}

func (v *View) readerFilters(tag event.Tag) []event.Filter {
	filters := []event.Filter{key.FocusFilter{Target: tag}}
	filters = append(filters, editCommands...)
	if v.lab == nil && !v.busy && !v.modalOpen() {
		filters = append(filters, saveKey, openKey, exportKey, overviewKey)
	}
	return filters
}

// Keys before the first reader action go to the current control. Between
// two actions, keep them with the field opened or selected by the first.
// Stop at the next composition boundary or a file shortcut opening a sheet.
func (v *View) finishReaderField(gtx layout.Context, prior *accessEvent) (ended bool, file string) {
	a, k := v.access, v.textInput
	site := v.nav.focused(gtx)
	if site.tag == nil {
		return false, ""
	}
	// Keyboard focus can already have moved since the last AppKit
	// publication. Read the input where Gio delivered it.
	id := a.ids[site.tag]
	field := a.item(id)
	active := field != nil && field.Role == "editor" && k != nil && k.field == site.tag
	opening := site.opensField && v.nav.readerPress != nil && site.tag == v.nav.readerPress
	var dest *readerKeys
	if prior != nil {
		dest = &prior.typing
	} else if opening || id != 0 && a.text.id == id {
		// The first action reached its button or selection. The
		// editor still needs to accept the keys that followed it.
		a.text.id = id
		dest = &a.text.batches
	}
	if a.unmarked == nil {
		a.desktop = TextRange{}
		if field != nil && field.Role == "editor" {
			a.desktop = field.Selection
		}
	}
	batch := readerBatch{selection: a.desktop, focused: active && prior != nil && prior.ID == id}
	filters := append(v.readerFilters(site.tag), leavingKeys...)
	c := canvas{View: v, gtx: gtx}
	var button *widget.Clickable
	if !active && dest == nil {
		button = v.leavingButton(site)
	}
	editing := false
read:
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if msg, ok := e.(key.Event); ok {
			name := fileCommand(msg)
			if name != "" && !v.filePress(gtx, msg) {
				continue
			}
			if v.asksPath(name) {
				file = name
				batch.ended = true
				break read
			}
			if dest == nil && !active {
				c.beforeReaderKey(&site, button, msg, name)
				continue
			}
		}
		if dest == nil && active {
			k.batch = append(k.batch, e)
		}
		switch msg := e.(type) {
		case key.EditEvent:
			editing = true
		case key.SelectionEvent:
			editing = false
			a.desktop = span(key.Range(msg))
		case key.CompositionEvent:
			// Gio also clears composition inside a normal insertion,
			// between the edit and the new selection.
			if !editing && msg.Start < 0 {
				batch.ended = true
				break read
			}
		}
		if dest != nil {
			batch.add(e)
		}
	}
	if batch.ended && active {
		a.unmarked = k.field
	}
	if dest != nil {
		if len(batch.events) > 0 {
			*dest = append(*dest, batch)
		}
		if batch.ended {
			dest.end()
		}
	}
	return batch.ended, file
}

// A named Save or a key on a button still belongs to the layout
// before the reader moved to a field.
func (c canvas) beforeReaderKey(site *focusSite, button *widget.Clickable, k key.Event, name string) {
	if k.Name == key.NameEscape {
		c.shortcut(k)
		return
	}
	if name == "" {
		name = c.controlKey(site, button, k)
	}
	if name != "" {
		c.menuEvents = append(c.menuEvents, MenuAction{Name: name, Version: c.menuVersion})
	}
}

// Save and Undo in the active field or with a selection already being
// applied must run before the next reader request.
func (a *accessState) beforeKeys(e *widget.Editor) bool {
	return a != nil && a.unmarked != e && len(a.pending) > 0
}

// A nil item denotes the filename. AppKit handles its own keyboard
// input, so consume stray keys from Gio while a sheet is opening.
func (v *View) collectReader(gtx layout.Context, item *AccessItem, dest *readerKeys, afterText bool) string {
	tag := v.nav.focused(gtx).tag
	var b readerBatch
	var filters []event.Filter
	if item != nil {
		if tag == nil {
			return ""
		}
		// Until the old field has finished, its last digits stay there.
		if field, ok := tag.(*widget.Editor); ok && !afterText && v.access.ids[field] != item.ID {
			return ""
		}
	}
	dialog := item == nil || item.Role == "button"
	if dialog {
		filters = append([]event.Filter{key.FocusFilter{Target: tag}}, dialogKeys...)
	} else {
		b.selection = item.Selection
		b.focused = item.Role == "editor" && item.Focused && !v.access.resetFocus
		if b.focused && tag == v.access.unmarked {
			// Earlier typing can have moved the insertion point
			// since AppKit last saw this field.
			b.selection = v.access.desktop
		}
		filters = v.readerFilters(tag)
		// Tab and Escape after a change of editor follow the new
		// field. An earlier Escape can still close track settings.
		if item.Role == "slider" || afterText {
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
	if file != "" {
		dest.end()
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
	}
	// An accepted selection starts a new Undo step. An outdated
	// request must not split consecutive letters in the same word.
	if prior == nil || !a.text.stale {
		u.history.breakTyping()
		u.apply(gtx, k, nil, actions, false)
	}
	a.committing = false
	for _, b := range batches {
		u.desktop, u.entering = b.selection, !b.focused
		// A menu command can already be waiting. Only a composition
		// boundary establishes that these keys came before it.
		active := a.unmarked
		if b.ended {
			a.unmarked = u.field
		}
		u.apply(gtx, k, b.events, actions, true)
		a.unmarked = active
		u.submitted = u.submitted || b.escape
		a.tabs += b.tabs
	}
	u.desktop, u.entering = TextRange{}, true
	if prior != nil {
		a.text = readerInput{}
		u.desktop, u.entering = prior.Selection, !prior.Focused || a.resetFocus
	}
}
