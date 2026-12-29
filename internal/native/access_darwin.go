//go:build darwin && cgo && !ios

package native

/*
#include "access_darwin.h"
*/
import "C"

import (
	"strings"
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Pass only numeric fields and string offsets across the boundary. AppKit
// takes copies during the call. A frame with no changes makes no call.
func publishAccess(tree []ui.AccessItem) {
	nodes := make([]C.SyzygoAccessItem, len(tree))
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
	}
	C.syzygoAccessItems(unsafe.SliceData(nodes), C.size_t(len(nodes)), (*C.char)(unsafe.Pointer(unsafe.SliceData(text))))
}

//export syzygoAccessAction
func syzygoAccessAction(serial C.uint64_t, action, value *C.char) {
	deliver(message{access: ui.AccessAction{ID: uint64(serial), Action: C.GoString(action), Value: C.GoString(value)}})
}
