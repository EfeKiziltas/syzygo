package ui

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
	tap       uint64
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
		for _, e := range batch.events {
			// A name or knob followed by Save can open a second
			// dialog. Let that edit decide what Escape cancels.
			if k, ok := e.(key.Event); ok && k.Name == "S" && k.State == key.Press {
				return false
			}
		}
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
func (item *AccessItem) takesTyping(action string) bool {
	return item != nil && (item.Role == "editor" || action == "press" && item.CanPress && item.OpensField)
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
// Keep keys with the last action, including a press that leaves a field.
func (v *View) keepReaderKeys(gtx layout.Context) {
	a := v.access
	if a == nil {
		return
	}
	if a.text.file.Name != "" {
		file := accessEvent{menu: a.text.file, typing: a.text.batches}
		v.collectReader(gtx, &file)
		a.text.batches = file.typing
		return
	}
	if len(a.pending) == 0 {
		// The last press can still be opening its editor. If a click
		// follows, collect the digits up to that click and keep the
		// next command waiting until the field accepts them.
		if a.text.id != 0 && a.committing && !v.modalOpen() && v.saveNotice.next(gtx).Kind != 0 {
			cmd := accessEvent{
				AccessAction: AccessAction{ID: a.text.id, Action: "press"},
				afterText:    true,
				typing:       a.text.batches,
			}
			if file := v.collectReader(gtx, &cmd); file.Name != "" {
				v.readerFile(gtx, 0, file)
			}
			a.text.batches = a.beforeClick(cmd.typing)
		}
		return
	}
	// A mouse click can precede the very first reader request. Keep
	// it ahead of that request, after any typing in the old field.
	// Wait until we finish reading the queue before changing its indices.
	var first readerKeys
	defer func() {
		if len(first) > 0 {
			a.pending = slices.Insert(a.pending, 0, first.click())
		}
	}()
	var last *accessEvent
	for i := range a.pending {
		cmd := &a.pending[i]
		if cmd.menu.Name != "" {
			// A pending button can open a name or knob. Let its field
			// read the first digits before Save starts a filename.
			if cmd.menu.Name == "save" {
				id := a.ids[v.nav.readerPress]
				if last != nil {
					id = last.ID
				}
				if item := a.item(id); item != nil && item.Role == "button" && item.OpensField {
					break
				}
			}
			if v.asksPath(cmd.menu.Name) {
				v.collectReader(gtx, cmd)
				return
			}
			break
		}
		// A request can wait across several frames. Read its marker once.
		if cmd.EndsText && !cmd.afterText {
			var file MenuAction
			cmd.afterText, file = v.finishReaderField(gtx, last, &first)
			if file.Name != "" {
				v.readerFile(gtx, i, file)
				return
			}
		}
		if cmd.ID != 0 && (cmd.EndsText || cmd.pointer || a.item(cmd.ID).takesTyping(cmd.Action)) {
			last = cmd
		}
	}
	if last == nil {
		return
	}
	if file := v.collectReader(gtx, last); file.Name != "" {
		v.readerFile(gtx, len(a.pending), file)
	}
}

// A shortcut between two reader actions belongs just after the
// preceding control. Undo and Redo must stay with that control.
func (cmd accessEvent) afterControl(c canvas, site focusSite) []accessEvent {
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
	return accessEvent{
		AccessAction: AccessAction{ID: keys[0].tap, Action: "press"},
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
			keys[i].tap = 0
			return slices.Clip(keys[:i+1])
		}
	}
	return keys
}

// Keep a complete click after the reader action and any intervening Save.
// The target must still be visible and enabled when its turn arrives.
func (v *View) readerTap(gtx layout.Context, down *pointer.Event, p pointer.Event) (uint64, MenuAction) {
	if p.Kind == pointer.Press {
		*down = p
		return 0, MenuAction{}
	}
	site, click := v.tapRelease(*down, p)
	*down = pointer.Event{}
	if click.Kind == 0 {
		return 0, MenuAction{}
	}
	var file MenuAction
	if site.opensField && v.asksPath(site.id) {
		file = MenuAction{Name: site.id, pointer: true}
	} else if v.buttonTap(site).button == nil {
		return 0, MenuAction{}
	}
	w := v.controls[site.id]
	id := v.access.ids[&w.Clickable]
	if id == 0 || !w.Clicked(gtx) {
		return 0, MenuAction{}
	}
	if click.Kind == pointer.Press {
		gtx.Event(presses(&w.secondary))
	}
	return id, file
}

func (dest *readerKeys) tapped(b *readerBatch, id uint64) {
	b.tap = id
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

func (v *View) readerFilters(tag event.Tag) []event.Filter {
	filters := []event.Filter{key.FocusFilter{Target: tag}}
	return v.withReaderFiles(append(filters, editCommands...))
}

func (v *View) withReaderFiles(filters []event.Filter) []event.Filter {
	if v.lab == nil && !v.busy && !v.modalOpen() {
		filters = append(filters, saveKey, openKey, exportKey, overviewKey)
	} else if v.canSaveEdit() {
		filters = append(filters, namedSave)
	}
	return filters
}

// Keys before the first reader action go to the current control. Keep
// the keys between two actions with the target of the first.
// Stop at the next composition boundary or a file shortcut opening a sheet.
func (v *View) finishReaderField(gtx layout.Context, prior *accessEvent, first *readerKeys) (ended bool, file MenuAction) {
	a, k := v.access, v.textInput
	site := v.nav.focused(gtx)
	if site.tag == nil {
		return false, MenuAction{}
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
	var down pointer.Event
	if !active && dest == nil {
		button = v.leavingButton(site)
	}
	filters = append(filters, tapEvents)
	editing := false
read:
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if p, ok := e.(pointer.Event); ok {
			// A click before the reader moved focus must reach
			// its own control before Save takes a snapshot.
			if dest == nil && p.Kind == pointer.Press {
				site.adjustment = 0
			}
			id, action := v.readerTap(gtx, &down, p)
			if action.Name != "" {
				file = action
				batch.ended = true
				break read
			}
			if id != 0 {
				if dest == nil {
					dest = first
				}
				dest.tapped(&batch, id)
			}
			continue
		}
		if msg, ok := e.(key.Event); ok {
			name := fileCommand(msg)
			if name != "" && !v.filePress(gtx, msg) {
				continue
			}
			if v.asksPath(name) {
				file.Name = name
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
	if name == "" || name == "save" && site.adjustment > 0 {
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

// A file command owns the filename. AppKit handles typing in a system
// sheet, so consume stray keys while it opens. The toolbar's Export
// button opens the format picker in Gio first, where Escape still works.
func (v *View) collectReader(gtx layout.Context, cmd *accessEvent) MenuAction {
	site := v.nav.focused(gtx)
	tag := site.tag
	var b readerBatch
	var down pointer.Event
	var filters []event.Filter
	var item *AccessItem
	var afterText, takesTyping bool
	if cmd.menu.Name == "" {
		item = v.access.item(cmd.ID)
		if tag == nil || item == nil {
			return MenuAction{}
		}
		afterText = cmd.afterText || v.access.unmarked != nil
		takesTyping = item.takesTyping(cmd.Action)
		// Until the old field has finished, its last digits stay there.
		if field, ok := tag.(*widget.Editor); ok && !afterText && v.access.ids[field] != item.ID {
			return MenuAction{}
		}
	}
	dialog := item == nil || item.Role == "button" && takesTyping
	switch {
	case dialog:
		filters = append([]event.Filter{key.FocusFilter{Target: tag}}, dialogKeys...)
	case !takesTyping:
		// A press on Mute can leave focus in the notation until the
		// next layout. Keep the old field from taking a later shortcut.
		if v.lab != nil || v.modalOpen() && !v.canSaveEdit() {
			return MenuAction{}
		}
		filters = v.withReaderFiles([]event.Filter{undoKey})
		if afterText {
			filters = append(filters, tapEvents)
		}
		if afterText && (site.adjustment > 0 || item.Role == "slider") {
			// Only the new control can use an arrow after the marker.
			filters = append(filters, adjustmentKeys[:]...)
		}
	default:
		b.selection = item.Selection
		b.focused = item.Role == "editor" && item.Focused && !v.access.resetFocus
		if b.focused && tag == v.access.unmarked {
			// Earlier typing can have moved the insertion point
			// since AppKit last saw this field.
			b.selection = v.access.desktop
		}
		filters = append(v.readerFilters(tag), tapEvents)
		// Tab and Escape after a change of editor follow the new
		// field. An earlier Escape can still close track settings.
		if item.Role == "slider" || afterText {
			filters = append(filters, leavingKeys...)
		}
	}
	var file MenuAction
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if item == nil && v.nativePanels && cmd.menu.Name != "export" {
			continue
		}
		if p, ok := e.(pointer.Event); ok {
			id, action := v.readerTap(gtx, &down, p)
			if action.Name != "" {
				file = action
				break
			}
			if id != 0 {
				cmd.typing.tapped(&b, id)
			}
			continue
		}
		if k, ok := e.(key.Event); ok {
			name := fileCommand(k)
			if b.escape && name == "save" {
				continue
			}
			if dialog && (name != "" || k.Name == "N") {
				// A reader press can open an instrument field. Keep
				// Save with the first digits for that field to check.
				if item != nil && name == "save" && v.lab == nil && !v.busy {
					b.add(e)
				}
				continue
			}
			if v.asksPath(name) && v.filePress(gtx, k) {
				file.Name = name
				break
			}
		}
		b.add(e)
	}
	if len(b.events) != 0 || b.escape || b.tabs != 0 {
		cmd.typing = append(cmd.typing, b)
	}
	if file.Name != "" {
		cmd.typing.end()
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
		// A portable filename can follow an instrument edit even
		// when there is no native accessibility tree.
		for _, b := range u.history.first {
			u.apply(gtx, k, b.events, actions, true)
		}
		u.history.first = nil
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
	for _, b := range a.beforeClick(batches) {
		u.desktop, u.entering = b.selection, !b.focused
		// A menu command can already be waiting. Only a composition
		// boundary establishes that these keys came before it.
		active := a.unmarked
		if b.ended {
			a.unmarked = u.field
		}
		u.apply(gtx, k, b.events, actions, true)
		a.unmarked = active
		if actions.choice != nil {
			actions.choice.escape = actions.choice.escape || b.escape
		} else {
			u.submitted = u.submitted || b.escape
		}
		a.tabs += b.tabs
	}
	u.desktop, u.entering = TextRange{}, true
	if prior != nil {
		a.text = readerInput{}
		u.desktop, u.entering = prior.Selection, !prior.Focused || a.resetFocus
	}
}
