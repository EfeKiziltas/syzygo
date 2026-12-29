//go:build linux && !android

package native

import (
	"testing"

	"gioui.org/app"
)

func TestCloseOnDetachment(t *testing.T) {
	for _, detach := range []app.ViewEvent{app.X11ViewEvent{}, app.WaylandViewEvent{}} {
		stopped := false
		w := &Window{stopAppearance: func() { stopped = true }}
		if _, ok := w.translate(detach).(app.ViewEvent); !ok || stopped {
			t.Fatal("transient view change closed the window")
		}
		w.closing = true
		if _, ok := w.translate(detach).(app.DestroyEvent); !ok || !stopped {
			t.Fatal("another Event would initialise a new window")
		}
	}
}
