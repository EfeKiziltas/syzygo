//go:build darwin && cgo && !ios && appkitcheck

package native

/*
#include <stdlib.h>
#include <stdint.h>
const char *syzygoCheck(uintptr_t view, const char *step, const char *expected, const char *version);
*/
import "C"

import (
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/buildinfo"
)

// This bridge is compiled only for the opt-in AppKit test. The test
// operates the same menu, window and sheets used by the desktop app.
func checkWindow(view uintptr, step, expected string) string {
	name, want, version := C.CString(step), C.CString(expected), C.CString(buildinfo.Version())
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(want))
	defer C.free(unsafe.Pointer(version))
	return C.GoString(C.syzygoCheck(C.uintptr_t(view), name, want, version))
}
