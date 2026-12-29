package ui

import (
	"bytes"
	"io"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
)

// The desktop can send a command and the next letter in one frame.
// The letter can still carry the insertion point from the previous frame.
// Keep keys and clipboard replies in arrival order so Gio can apply the
// preceding commands before we correct that replacement range.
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
func newTextKeys(e *widget.Editor) *textKeys {
	// Clipboard replies go to this edit alone. Gio can retain the tag
	// until the reply arrives, so keep it independent of the editor.
	k := &textKeys{field: e, clipboard: new(byte)}
	k.filters = []event.Filter{
		key.FocusFilter{Target: e},
		transfer.TargetFilter{Target: k.clipboard, Type: "application/text"},
	}
	add := func(required, optional key.Modifiers, names ...key.Name) {
		for _, name := range names {
			k.filters = append(k.filters, key.Filter{Focus: e, Name: name, Required: required, Optional: optional})
		}
	}
	add(key.ModShortcut, 0, "X", "A", "V", "C")
	add(key.ModShortcut, key.ModShift, "Z")
	add(0, key.ModShift, key.NameEnter, key.NameReturn, key.NamePageUp, key.NamePageDown)
	add(0, key.ModShortcut|key.ModShift, key.NameHome, key.NameEnd)
	add(0, key.ModShortcutAlt|key.ModShift, key.NameDeleteForward, key.NameDeleteBackward)
	add(0, key.ModShortcutAlt|key.ModShift|key.ModCtrl, key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow)

	// Reuse a single Gio target for this field. Only actual changes of
	// focus from the window should reset the input method.
	event.Op(&k.ops, e)
	k.router.Event(k.filters...)
	k.router.Frame(&k.ops)
	k.router.Source().Execute(key.FocusCmd{Tag: e})
	k.router.Event(key.FocusFilter{Target: e})
	return k
}

func (v *View) readField(gtx layout.Context, e *widget.Editor, h *textHistory) (changed, submitted bool) {
	var edited bool
	read := func(ctx layout.Context, record bool) {
		for {
			ev, ok := e.Update(ctx)
			if !ok {
				break
			}
			switch ev.(type) {
			case widget.SubmitEvent:
				submitted = true
			case widget.ChangeEvent:
				changed = true
				edited = true
			}
		}
		if record {
			h.record(e, edited)
			edited = false
		}
	}
	if !gtx.Focused(e) {
		read(gtx, true)
		return
	}
	// A pad edit can replace the field's history without replacing
	// the widget. Either that change or a new focus needs a fresh tag.
	if v.textInput == nil || h.clipboard != v.textInput.clipboard {
		v.textInput = newTextKeys(e)
		h.clipboard = v.textInput.clipboard
	}
	k := v.textInput
	k.seen = true
	// The clipboard needs a filter only. Registering a hit area here
	// would cover the window and interfere with dragging a track.
	for {
		ev, ok := gtx.Event(k.filters...)
		if !ok {
			break
		}
		k.batch = append(k.batch, ev)
	}
	read(gtx, len(k.batch) == 0)
	if len(k.batch) > 0 {
		k.apply(gtx, h, v.access, read)
	}
	return
}

func (k *textKeys) apply(gtx layout.Context, h *textHistory, access *accessState, read func(layout.Context, bool)) {
	e := k.field
	in := gtx
	in.Source = k.router.Source()
	// A negative range cannot describe a field. This distinguishes no
	// input method update from clearing the last character or selection.
	none := key.Range{Start: -1, End: -1}
	in.Execute(key.SelectionCmd{Tag: e, Range: none})
	in.Execute(key.SnippetCmd{Tag: e, Snippet: key.Snippet{Range: none}})
	desktop := selection(e)
	command, shifted := false, false
	adjust := 0
	for _, ev := range k.batch {
		switch msg := ev.(type) {
		case key.Event:
			if msg.State != key.Press {
				continue
			}
			// A cut, deletion or Undo must stay separate from the
			// typing before and after it, even in a single frame.
			read(in, true)
			command = true
			switch msg.Name {
			case "Z":
				delta := -1
				if msg.Modifiers.Contain(key.ModShift) {
					delta = 1
				}
				h.step(e, access, delta)
				continue
			case "V":
				gtx.Execute(clipboard.ReadCmd{Tag: k.clipboard})
				continue
			}
		case key.EditEvent:
			if command || shifted {
				read(in, command)
				// An explicit edit elsewhere (such as a spelling
				// correction) still addresses its own text.
				if span(msg.Range) == desktop {
					current := selection(e)
					adjust += desktop.Start - current.Start
					msg.Range = key.Range{Start: current.Start, End: current.End}
					ev = msg
				}
				command = false
				shifted = adjust != 0
			}
			if e.MaxLen > 0 && len(msg.Text) > e.MaxLen {
				text, n := inputText(e, msg.Text)
				msg.Text = text
				adjust += n
				ev = msg
			}
		case key.SelectionEvent:
			desktop = span(key.Range(msg))
			if adjust != 0 {
				msg.Start -= adjust
				msg.End -= adjust
				ev = msg
				adjust = 0
			} else {
				command, shifted = false, false
			}
		case transfer.DataEvent:
			read(in, true)
			pasteField(e, msg)
			command = true
			continue
		}
		k.router.Queue(ev)
	}
	clear(k.batch)
	k.batch = k.batch[:0]
	read(in, true)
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
