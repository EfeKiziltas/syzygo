package ui

import (
	"bytes"
	"io"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
)

// The desktop can send a command and the next letter in one frame.
// The letter can still carry the insertion point from the previous frame.
// Keep presses, keys and clipboard replies in arrival order so Gio can
// apply preceding commands before we correct that replacement range.
type textKeys struct {
	field     *widget.Editor
	clipboard *byte
	seen      bool
	filters   []event.Filter
	batch     []event.Event
	router    input.Router
	ops       op.Ops
}

// Match Gio's single-line editor commands. Undo and Redo belong to
// textHistory. Leave pointer input and window shortcuts with the window.
var editCommands = func() []event.Filter {
	var filters []event.Filter
	add := func(required, optional key.Modifiers, names ...key.Name) {
		for _, name := range names {
			filters = append(filters, key.Filter{Name: name, Required: required, Optional: optional})
		}
	}
	add(key.ModShortcut, 0, "X", "A", "V", "C")
	add(key.ModShortcut, key.ModShift, "Z")
	add(0, key.ModShift, key.NameEnter, key.NameReturn, key.NamePageUp, key.NamePageDown)
	add(0, key.ModShortcut|key.ModShift, key.NameHome, key.NameEnd)
	add(0, key.ModShortcutAlt|key.ModShift, key.NameDeleteForward, key.NameDeleteBackward)
	add(0, key.ModShortcutAlt|key.ModShift|key.ModCtrl, key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow)
	return filters
}()

// A change of focus supersedes earlier Tab and Escape presses.
// Space in a text field arrives with a separate edit event.
var tabAndSpace = []event.Filter{
	withRelease(nil, key.NameTab),
	withRelease(nil, key.NameSpace),
}
var leavingKeys = append(tabAndSpace, withRelease(nil, key.NameEscape))

// Escape cancels a dialog before its field can submit. Only the
// instrument editor needs to keep Escape in order with a named Save.
func (v *View) readerExitKeys() []event.Filter {
	if v.modalOpen() && !v.canSaveEdit() {
		return tabAndSpace
	}
	return leavingKeys
}

func (k *textKeys) pasteFilter() transfer.TargetFilter {
	return transfer.TargetFilter{Target: k.clipboard, Type: "application/text"}
}

func newTextKeys(e *widget.Editor) *textKeys {
	// Clipboard replies go to this edit alone. Gio can retain the tag
	// until the reply arrives, so keep it independent of the editor.
	k := &textKeys{field: e, clipboard: new(byte)}
	k.filters = []event.Filter{
		key.FocusFilter{Target: e},
		presses(fieldPress{e}),
		k.pasteFilter(),
	}
	k.filters = append(k.filters, editCommands...)

	// Reuse a single Gio target for this field. Only actual changes of
	// focus from the window should reset the input method.
	event.Op(&k.ops, e)
	k.router.Event(k.filters...)
	k.router.Frame(&k.ops)
	k.router.Source().Execute(key.FocusCmd{Tag: e})
	k.router.Event(key.FocusFilter{Target: e})
	return k
}

type fieldFocus uint8

const (
	sameField     fieldFocus = 0
	enteringField fieldFocus = 1 << 0
	leavingField  fieldFocus = 1 << 1
	pressedField  fieldFocus = 1 << 2
	fromButton    fieldFocus = 1 << 3
	keysOnly      fieldFocus = 1 << 4 // leave later pointer input for its own control
)

// One field can receive several groups of edits between two redraws.
// Keep track of which changes still need to go into its history.
type fieldUpdate struct {
	field                      *widget.Editor
	history                    *textHistory
	access                     *accessState
	desktop                    TextRange
	typed                      time.Time
	entering                   bool
	changed, submitted, edited bool
}

// A pattern field can commit a playable change and save it before
// the next keystroke. An instrument field only commits on request.
type fieldActions struct {
	commit func(*fieldValue)
	save   func(bool)
	choice *choiceInput
	path   *pathInput
}

func (u *fieldUpdate) read(ctx layout.Context, record bool, actions fieldActions) {
	for {
		ev, ok := u.field.Update(ctx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			u.submitted = true
		case widget.ChangeEvent:
			u.changed, u.edited = true, true
		}
	}
	if record {
		u.history.record(u.field, u.edited, u.typed)
		// Before another edit can inherit the playable value,
		// record the result of this one, even within a frame.
		if u.edited && actions.commit != nil {
			actions.commit(u.history.current())
		}
		u.typed = time.Time{}
		u.edited = false
	}
}

func (c canvas) dialogField(e *widget.Editor, h *textHistory, opening *bool, actions fieldActions) (bool, bool) {
	focus := sameField
	if *opening {
		if len(h.first) == 0 {
			h.first = c.access.keysForPress(c.nav.back.tag)
		}
		*opening = !c.focusField(e)
		focus = enteringField
	}
	return c.readKeys(c.gtx, e, h, focus, actions)
}

func (v *View) readKeys(gtx layout.Context, e *widget.Editor, h *textHistory, focus fieldFocus, actions fieldActions) (bool, bool) {
	u := fieldUpdate{field: e, history: h, access: v.access, desktop: selection(e), entering: focus&enteringField != 0}
	if !gtx.Focused(e) && focus&leavingField == 0 {
		u.read(gtx, true, actions)
		return u.changed, u.submitted
	}
	// A pad edit can replace the field's history without replacing
	// the widget. Either that change or a new focus needs a fresh tag.
	if v.textInput == nil || h.clipboard != v.textInput.clipboard {
		h.breakTyping()
		v.textInput = newTextKeys(e)
		h.clipboard = v.textInput.clipboard
	}
	k := v.textInput
	k.seen = true
	// The first digits can precede the reader's press reaching
	// this field. Do not start a second Undo step on the redraw.
	if focus&enteringField != 0 {
		h.breakTyping()
	}
	u.afterReader(gtx, k, actions)
	click := k.collect(gtx, focus, actions)
	if (click >= 0 || focus&pressedField != 0) && focus&leavingField != 0 {
		v.finishFieldClick(gtx, e)
	}
	batch := k.batch
	if click > 0 {
		u.apply(gtx, k, batch[:click], actions, true)
		batch = batch[click:]
	}
	if click >= 0 {
		h.breakTyping()
	}
	if click >= 0 || focus&enteringField != 0 {
		readMargin(gtx, e)
	}
	// Apply the click before keys that depend on its selection. When
	// leaving for a tap, keep any later click for the return to this field.
	if focus&keysOnly == 0 || click >= 0 || focus&pressedField != 0 {
		u.read(gtx, len(batch) == 0, actions)
	}
	if len(batch) > 0 {
		u.apply(gtx, k, batch, actions, focus&leavingField != 0)
	}
	clear(k.batch)
	k.batch = k.batch[:0]
	return u.changed, u.submitted
}

var namedSave event.Filter = key.Filter{Name: "S", Required: key.ModShortcut}

func (k *textKeys) collect(gtx layout.Context, focus fieldFocus, actions fieldActions) int {
	// The clipboard needs a filter only. Registering a hit area here
	// would cover the window and interfere with dragging a track.
	filters := k.filters
	// A second click can advance Gio past the digits intended for
	// a number before its editor takes focus. Keep those digits.
	if focus&fromButton != 0 {
		filters = append(filters, key.FocusFilter{Target: fieldButton{}})
	}
	if actions.choice != nil {
		filters = append(filters, namedSave, escapeKey)
	}
	if actions.save != nil {
		filters = append(filters, namedSave)
		// After a tap or file request, keep later pointer events
		// with the new control.
		if focus&keysOnly == 0 {
			filters = append(filters, presses(savePress{}))
		}
	}
	if focus&leavingField != 0 {
		filters = append(filters, leavingKeys...)
	}
	if actions.path != nil {
		for _, w := range actions.path.buttons {
			if w != nil {
				filters = append(filters, fileRelease(w))
			}
		}
	}
	click := -1
	entered := focus&enteringField == 0
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return click
		}
		if path := actions.path; path != nil && path.afterPress(gtx, ev) {
			continue
		}
		if p, ok := ev.(pointer.Event); ok {
			if p.Kind == pointer.Press && p.Buttons.Contain(pointer.ButtonPrimary) && focus&pressedField == 0 && click < 0 {
				click = len(k.batch)
			} else if p.Kind == pointer.Press && actions.save != nil {
				k.batch = append(k.batch, ev)
			}
			continue
		}
		k.batch = append(k.batch, ev)
		if f, ok := ev.(key.FocusEvent); ok && focus&leavingField != 0 {
			// A new target can receive a reset before it gains focus.
			if entered && !f.Focus {
				return click
			}
			entered = f.Focus
		}
	}
}

func moreInput(events []event.Event) bool {
	for _, ev := range events {
		switch msg := ev.(type) {
		case key.EditEvent, transfer.DataEvent, pointer.Event:
			return true
		case key.Event:
			if msg.State == key.Press {
				return true
			}
		}
	}
	return false
}

func (u *fieldUpdate) apply(gtx layout.Context, k *textKeys, batch []event.Event, actions fieldActions, beforeClickOrExit bool) {
	e := u.field
	in := gtx
	in.Source = k.router.Source()
	// A negative range cannot describe a field. This distinguishes no
	// input method update from clearing the last character or selection.
	none := key.Range{Start: -1, End: -1}
	in.Execute(key.SelectionCmd{Tag: e, Range: none})
	in.Execute(key.SnippetCmd{Tag: e, Snippet: key.Snippet{Range: none}})
	opening, initial := u.entering, u.desktop
	command, shifted := opening || u.desktop != selection(e), false
	adjust := 0
	for i, ev := range batch {
		if actions.path != nil && actions.path.enter && u.submitted {
			break
		}
		if actions.choice != nil && actions.choice.take(ev) {
			continue
		}
		switch msg := ev.(type) {
		case pointer.Event:
			// A press marks a later click for Save. The actual
			// control still owns it, including its effect on focus.
			continue
		case key.Event:
			if msg.State != key.Press {
				continue
			}
			// A cut, deletion or Undo must stay separate from the
			// typing before and after it, even in a single frame.
			u.read(in, true, actions)
			u.history.breakTyping()
			command = true
			switch msg.Name {
			case "S":
				// A file job can start whilst a reader edit waits.
				if actions.save != nil {
					actions.save(beforeClickOrExit || moreInput(batch[i+1:]))
				} else if actions.choice != nil {
					actions.choice.save(e.Text())
				}
				continue
			case "Z":
				delta := -1
				if msg.Modifiers.Contain(key.ModShift) {
					delta = 1
				}
				u.history.step(e, u.access, delta)
				continue
			case "V":
				gtx.Execute(clipboard.ReadCmd{Tag: k.clipboard})
				continue
			}
		case key.EditEvent:
			// A later digit may be out of range. Keep the last
			// playable value even when there was no redraw.
			if command || shifted || !u.typed.IsZero() {
				u.read(in, true, actions)
			}
			if command || shifted {
				// With deferred focus, the first letters can span
				// two desktop selections. The old field's range is
				// followed by the new field's initial caret. Both
				// precede the text already entered in this batch.
				r := span(msg.Range)
				if u.entering || r == u.desktop || opening && shifted && r == initial {
					current := selection(e)
					adjust += r.Start - current.Start
					msg.Range = key.Range{Start: current.Start, End: current.End}
					ev = msg
				} else {
					// Keep an explicit edit elsewhere, such as a
					// spelling correction, at the requested position.
					opening = false
				}
				u.entering, command = false, false
				shifted = adjust != 0
			}
			// A replacement or an input method edit elsewhere starts a
			// new step. A click may already have moved the insertion point.
			if msg.Range.Start != msg.Range.End || !shifted && msg.Range.Start != u.desktop.Start {
				u.history.breakTyping()
			}
			if msg.Text != "" {
				u.typed = gtx.Now
			}
			if e.MaxLen > 0 && len(msg.Text) > e.MaxLen {
				text, n := inputText(e, msg.Text)
				msg.Text = text
				adjust += n
				ev = msg
			}
		case key.SelectionEvent:
			u.entering = false
			u.desktop = span(key.Range(msg))
			if adjust != 0 {
				msg.Start -= adjust
				msg.End -= adjust
				ev = msg
				adjust = 0
			} else {
				command, shifted = false, false
			}
		case transfer.DataEvent:
			u.read(in, true, actions)
			u.history.breakTyping()
			pasteField(e, msg)
			command = true
			continue
		}
		k.router.Queue(ev)
		// Let Gio recognise Return, keypad Enter or a submitted line
		// before a later edit changes the destination.
		if actions.path != nil && actions.path.enter {
			u.read(in, false, actions)
		}
	}
	u.read(in, true, actions)
	k.finish(gtx)
}

func span(r key.Range) TextRange {
	return TextRange{min(r.Start, r.End), max(r.Start, r.End)}
}

// Send Gio's copy, cut and input method updates to the real window.
func (k *textKeys) finish(gtx layout.Context) {
	e := k.field
	r := &k.router
	if mime, b, ok := r.WriteClipboard(); ok {
		gtx.Execute(clipboard.WriteCmd{Type: mime, Data: io.NopCloser(bytes.NewReader(b))})
	}
	state := r.EditorState()
	if s := state.Selection; s.Start >= 0 {
		gtx.Execute(key.SelectionCmd{Tag: e, Range: s.Range, Caret: s.Caret, CompositionBounds: s.CompositionBounds})
	}
	if state.Snippet.Start >= 0 {
		gtx.Execute(key.SnippetCmd{Tag: e, Snippet: state.Snippet})
	}
	if r.TextInputState() == input.TextInputOpen {
		gtx.Execute(key.SoftKeyboardCmd{Show: true})
	}
	r.Frame(&k.ops)
}
