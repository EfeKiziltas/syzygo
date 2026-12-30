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
		text = append(text, s...)
		text = append(text, 0)
		return C.size_t(offset)
	}
	spoken := func(s string) C.size_t { return put(strings.ReplaceAll(s, "\x00", "�")) }
	for i, item := range tree {
		b := item.Bounds
		nodes[i] = C.SyzygoAccessItem{
			serial: C.uint64_t(item.ID), x: C.int(b.Min.X), y: C.int(b.Min.Y),
			width: C.int(b.Dx()), height: C.int(b.Dy()),
			selected: flag(item.Selected), focused: flag(item.Focused), pressable: flag(item.CanPress),
			opensField: flag(item.OpensField),
			number:     C.double(item.Number), low: C.double(item.Min), high: C.double(item.Max),
			role: put(item.Role), label: spoken(item.Label), hint: spoken(item.Hint),
			value: put(item.Value), valueBytes: C.size_t(len(item.Value)),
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

// A draft can contain a pasted null character. Copy all the UTF-8 bytes
// before returning to AppKit so the next edit can check the exact draft.
func fieldText(data unsafe.Pointer, length C.size_t) string {
	return string(unsafe.Slice((*byte)(data), length))
}

//export syzygoAccessAction
func syzygoAccessAction(serial C.uint64_t, action *C.char, value unsafe.Pointer, length C.size_t, endText C.int) {
	deliver(message{access: ui.AccessAction{
		ID: uint64(serial), EndsText: endText != 0, Action: C.GoString(action), Value: fieldText(value, length),
	}})
}

//export syzygoAccessSelection
func syzygoAccessSelection(serial C.uint64_t, before unsafe.Pointer, length, start, end C.size_t,
	replacement unsafe.Pointer, size C.size_t, replace, endText C.int) {
	text := fieldText(before, length)
	from, ok := runeOffset(text, int(start))
	to, valid := runeOffset(text, int(end))
	if !ok || !valid || from > to {
		return
	}
	action := ui.AccessAction{
		ID: uint64(serial), EndsText: endText != 0, Action: "select", Before: text,
		Selection: ui.TextRange{Start: from, End: to},
	}
	// Empty replacement data deletes the selection.
	if replace != 0 {
		action.Action, action.Value = "replace", fieldText(replacement, size)
	}
	deliver(message{access: action})
}
