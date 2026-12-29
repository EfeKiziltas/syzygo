//go:build linux && !android && cgo && !nox11

package native

/*
#cgo pkg-config: x11
#include <X11/XKBlib.h>
*/
import "C"

import "gioui.org/app"

// Classic X11 sends a synthetic release before each repeated press.
// Ask for only the physical release on this connection so holding
// Space cannot toggle a control repeatedly. Other clients are unaffected.
func detectRepeat(view app.ViewEvent) {
	if x, ok := view.(app.X11ViewEvent); ok && x.Display != nil {
		var supported C.int
		C.XkbSetDetectableAutoRepeat((*C.Display)(x.Display), C.True, &supported)
	}
}
