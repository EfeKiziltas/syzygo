//go:build darwin && cgo && !ios

package native

/*
#include "access_darwin.h"
*/
import "C"

import (
	"image"
	"strings"
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Pass only numeric fields and string offsets across the boundary. AppKit
// takes copies during the call. A frame with no changes makes no call.
func publishAccess(update ui.AccessUpdate) {
	tree := update.Items
	nodes := make([]C.SyzygoAccessItem, len(tree))
	var positions []C.SyzygoTextPosition
	text := make([]byte, 0, len(tree)*48)
	put := func(s string) C.size_t {
		offset := len(text)
		text = append(text, strings.ReplaceAll(s, "\x00", "�")...)
		text = append(text, 0)
		return C.size_t(offset)
	}
	for i, item := range tree {
		b := item.Bounds
		nodes[i] = C.SyzygoAccessItem{
			serial: C.uint64_t(item.ID), x: C.int(b.Min.X), y: C.int(b.Min.Y),
			width: C.int(b.Dx()), height: C.int(b.Dy()),
			selected: flag(item.Selected), focused: flag(item.Focused), pressable: flag(item.CanPress),
			number: C.double(item.Number), low: C.double(item.Min), high: C.double(item.Max),
			role: put(item.Role), label: put(item.Label), value: put(item.Value), hint: put(item.Hint),
		}
		if item.Role == "editor" {
			nodes[i].start = C.size_t(utf16Offset(item.Value, item.Selection.Start))
			nodes[i].end = C.size_t(utf16Offset(item.Value, item.Selection.End))
			if layout := item.Text; layout != nil {
				nodes[i].visibleStart = C.size_t(utf16Offset(item.Value, layout.Visible.Start))
				nodes[i].visibleEnd = C.size_t(utf16Offset(item.Value, layout.Visible.End))
				nodes[i].offset = C.size_t(len(positions))
				positions = appendPositions(positions, item.Value, layout.Positions)
				nodes[i].positions = C.size_t(len(positions)) - nodes[i].offset
			}
		}
	}
	C.syzygoAccessItems(unsafe.SliceData(nodes), C.size_t(len(nodes)),
		(*C.char)(unsafe.Pointer(unsafe.SliceData(text))), unsafe.SliceData(positions), flag(update.Partial))
}

// Both halves of a UTF-16 surrogate pair point to the same glyph. The
// last entry is the insertion point after the final character.
func appendPositions(dst []C.SyzygoTextPosition, text string, src []ui.TextPosition) []C.SyzygoTextPosition {
	box := func(r image.Rectangle) C.SyzygoTextBox {
		return C.SyzygoTextBox{x: C.int(r.Min.X), y: C.int(r.Min.Y), width: C.int(r.Dx()), height: C.int(r.Dy())}
	}
	i := 0
	for _, r := range text {
		p := C.SyzygoTextPosition{character: box(src[i].Character), caret: box(src[i].Caret)}
		dst = append(dst, p)
		if r > 0xffff {
			dst = append(dst, p)
		}
		i++
	}
	return append(dst, C.SyzygoTextPosition{caret: box(src[i].Caret)})
}

//export syzygoAccessAction
func syzygoAccessAction(serial C.uint64_t, action, value *C.char) {
	deliver(message{access: ui.AccessAction{ID: uint64(serial), Action: C.GoString(action), Value: C.GoString(value)}})
}

//export syzygoAccessSelection
func syzygoAccessSelection(serial C.uint64_t, before *C.char, start, end C.size_t, replacement *C.char) {
	text := C.GoString(before)
	from, ok := runeOffset(text, int(start))
	to, valid := runeOffset(text, int(end))
	if !ok || !valid || from > to {
		return
	}
	action := ui.AccessAction{
		ID: uint64(serial), Action: "select", Before: text,
		Selection: ui.TextRange{Start: from, End: to},
	}
	// A non-nil empty string deletes the selection.
	if replacement != nil {
		action.Action, action.Value = "replace", C.GoString(replacement)
	}
	deliver(message{access: action})
}
