//go:build darwin && cgo && !ios && appkitcheck

package native

/*
#include <stdlib.h>
#include <stdint.h>
const char *syzygoCheck(uintptr_t view, const char *step, const char *expected, const char *version, char **suggested);
*/
import "C"

import (
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/buildinfo"
)

// This bridge is compiled only for the opt-in AppKit test. The test
// operates the same menu, window and sheets used by the desktop app.
func checkWindow(view uintptr, step, expected string) (result, proposed string) {
	name, want, version := C.CString(step), C.CString(expected), C.CString(buildinfo.Version())
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(want))
	defer C.free(unsafe.Pointer(version))
	var suggested *C.char
	msg := C.syzygoCheck(C.uintptr_t(view), name, want, version, &suggested)
	defer C.free(unsafe.Pointer(suggested))
	return C.GoString(msg), C.GoString(suggested)
}
