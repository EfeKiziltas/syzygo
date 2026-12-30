package ui

import (
	"slices"
	"time"

	"gioui.org/widget"
)

// Gio records SetText as an undoable edit, including the first time a
// field is shown. Keep the starting value and user edits separate from
// assignments by the document. Position zero is always a real value.
type textHistory struct {
	first     readerKeys // held until the field receives keyboard focus
	entries   []fieldValue
	at        int
	clipboard *byte
	typed     time.Time
}

type fieldValue struct {
	text, original string
	caret, anchor  int
	// A partially typed number may be out of range. Keep the last
	// accepted value alongside the digits for Undo and Redo.
	number int
}

func (h *textHistory) current() *fieldValue { return &h.entries[h.at] }

// Gio can deliver a selection and replacement in one update. If we
// only saw a caret, highlight the changed span on Undo. The new caret
// tells us which suffix to keep, even amongst identical rests.
func (v *fieldValue) selectRemoved(text string, caret, anchor int) {
	if v.caret != v.anchor || caret != anchor || v.text == "" {
		return
	}
	before, after := []rune(v.text), []rune(text)
	end := len(before) - (len(after) - caret)
	if end <= 0 || !slices.Equal(before[end:], after[caret:]) {
		return
	}
	start := 0
	for start < min(end, caret) && before[start] == after[start] {
		start++
	}
	if start < end {
		v.caret, v.anchor = end, start
	}
}

const textUndoLimit = 100

func (h *textHistory) open(e *widget.Editor, value string) {
	e.SetText(value)
	*h = textHistory{entries: []fieldValue{{text: e.Text(), original: value}}}
}

// Gio displays line breaks as spaces in a single-line field. Focusing a
// resumed draft or undoing back to it must preserve the original text.
func (v *fieldValue) draft() string {
	if v.original != "" {
		return v.original
	}
	return v.text
}

func (h *textHistory) breakTyping() { h.typed = time.Time{} }

// Keep consecutive insertions together even when the window redraws
// between them. A zero time is a separate edit, such as a cut or paste.
func (h *textHistory) record(e *widget.Editor, changed bool, typed time.Time) {
	caret, anchor := e.Selection()
	last := h.current()
	if changed {
		value := e.Text()
		if e.Filter == "" && e.MaxLen > 0 && e.Len() == e.MaxLen {
			// A full field can be a short slice of a very large paste.
			// Free Gio's copy. Our history and input tag stay in place.
			*e = widget.Editor{SingleLine: e.SingleLine, Submit: e.Submit, MaxLen: e.MaxLen}
			e.SetText(value)
			e.SetCaret(caret, anchor)
		}
		if value != last.text {
			if !typed.IsZero() && !h.typed.IsZero() && typed.Sub(h.typed) < typingPause {
				last.text = value
			} else {
				last.selectRemoved(value, caret, anchor)
				next := fieldValue{text: value, number: last.number}
				h.entries = slices.Delete(h.entries, h.at+1, len(h.entries))
				if len(h.entries) == textUndoLimit+1 {
					h.entries = slices.Delete(h.entries, 0, 1)
				}
				h.entries = append(h.entries, next)
				h.at = len(h.entries) - 1
			}
			h.typed = typed
		}
	} else if caret != last.caret || anchor != last.anchor {
		h.breakTyping()
	}
	h.entries[h.at].caret, h.entries[h.at].anchor = caret, anchor
}

func (h *textHistory) step(e *widget.Editor, access *accessState, delta int) {
	// A reader can send a selection and replacement before the next
	// frame. Keep Undo behind those edits and tied to the same field.
	if access != nil && len(access.pending) > 0 && access.ids[e] != 0 {
		access.pending = append(access.pending, accessEvent{
			AccessAction: AccessAction{ID: access.ids[e]},
			moveText:     func() bool { return h.move(e, delta) },
		})
		return
	}
	h.move(e, delta)
}

func (h *textHistory) move(e *widget.Editor, delta int) bool {
	h.breakTyping()
	next := h.at + delta
	if next < 0 || next >= len(h.entries) {
		return false
	}
	h.at = next
	value := h.entries[h.at]
	e.SetText(value.text)
	e.SetCaret(value.caret, value.anchor)
	return true
}
