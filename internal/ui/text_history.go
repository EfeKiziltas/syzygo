package ui

import (
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

// Gio records SetText as an undoable edit, including the first time a
// field is shown. Keep the starting value and user edits separate from
// assignments by the document. Position zero is always a real value.
type textHistory struct {
	entries []fieldValue
	at      int
}

type fieldValue struct {
	text          string
	caret, anchor int
}

const textUndoLimit = 100

func (h *textHistory) open(e *widget.Editor, value string) {
	e.SetText(value)
	*h = textHistory{entries: []fieldValue{{text: e.Text()}}}
}

// read consumes field shortcuts before Gio can undo the opening value.
// Finish any typing in this frame first, as for Save or leaving a field.
func (h *textHistory) read(gtx layout.Context, e *widget.Editor, access *accessState) (changed, submitted bool) {
	var moves []int
	for {
		ev, ok := gtx.Event(key.Filter{Focus: e, Name: "Z", Required: key.ModShortcut, Optional: key.ModShift})
		if !ok {
			break
		}
		k := ev.(key.Event)
		if k.State == key.Press {
			direction := -1
			if k.Modifiers.Contain(key.ModShift) {
				direction = 1
			}
			moves = append(moves, direction)
		}
	}
	for {
		ev, ok := e.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			submitted = true
		case widget.ChangeEvent:
			changed = true
		}
	}
	if changed {
		value := e.Text()
		if value != h.entries[h.at].text {
			h.entries = slices.Delete(h.entries, h.at+1, len(h.entries))
			if len(h.entries) == textUndoLimit+1 {
				h.entries = slices.Delete(h.entries, 0, 1)
			}
			h.entries = append(h.entries, fieldValue{text: value})
			h.at = len(h.entries) - 1
		}
	}
	h.entries[h.at].caret, h.entries[h.at].anchor = e.Selection()
	if len(moves) == 0 {
		return changed, submitted
	}
	// A reader can send a selection and replacement before the next
	// frame. Keep Undo behind those edits and tied to the same field.
	if access != nil && len(access.pending) > 0 && access.ids[e] != 0 {
		access.pending = append(access.pending, accessEvent{
			AccessAction: AccessAction{ID: access.ids[e]},
			moveText:     func() bool { return h.move(e, moves) },
		})
		return changed, submitted
	}
	moved := h.move(e, moves)
	return moved || changed, submitted
}

func (h *textHistory) move(e *widget.Editor, moves []int) bool {
	before := h.at
	for _, move := range moves {
		h.at = min(len(h.entries)-1, max(0, h.at+move))
	}
	if h.at == before {
		return false
	}
	value := h.entries[h.at]
	e.SetText(value.text)
	e.SetCaret(value.caret, value.anchor)
	return true
}
