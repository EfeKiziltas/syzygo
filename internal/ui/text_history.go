package ui

import (
	"slices"

	"gioui.org/widget"
)

// Gio records SetText as an undoable edit, including the first time a
// field is shown. Keep the starting value and user edits separate from
// assignments by the document. Position zero is always a real value.
type textHistory struct {
	entries   []fieldValue
	at        int
	clipboard *byte
}

type fieldValue struct {
	text, original string
	caret, anchor  int
}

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
func (h *textHistory) draft(e *widget.Editor) string {
	text := e.Text()
	entry := &h.entries[h.at]
	if entry.original != "" && entry.text == text {
		return entry.original
	}
	return text
}

// Record typing up to the next command or the end of the frame.
func (h *textHistory) record(e *widget.Editor, changed bool) {
	caret, anchor := e.Selection()
	if changed {
		value := e.Text()
		if e.Filter == "" && e.MaxLen > 0 && e.Len() == e.MaxLen {
			// A full field can be a short slice of a very large paste.
			// Free Gio's copy. Our history and input tag stay in place.
			*e = widget.Editor{SingleLine: e.SingleLine, Submit: e.Submit, MaxLen: e.MaxLen}
			e.SetText(value)
			e.SetCaret(caret, anchor)
		}
		if value != h.entries[h.at].text {
			h.entries[h.at].selectRemoved(value, caret, anchor)
			h.entries = slices.Delete(h.entries, h.at+1, len(h.entries))
			if len(h.entries) == textUndoLimit+1 {
				h.entries = slices.Delete(h.entries, 0, 1)
			}
			h.entries = append(h.entries, fieldValue{text: value})
			h.at = len(h.entries) - 1
		}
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
