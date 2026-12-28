//go:build !darwin || !cgo || ios

package native

import (
	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/system"

	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Other platforms use the in-window file chooser and keyboard commands.
func (w *Window) handle(ev event.Event) {
	if _, done := ev.(app.DestroyEvent); done {
		if w.stopAppearance != nil {
			w.stopAppearance()
		}
		return
	}
	if w.stopAppearance == nil {
		w.stopAppearance = watchAppearance(func(a appearance) { w.enqueue(message{look: a}) })
	}
}
func update(ui.MenuState)           {}
func showPanel(ui.PanelRequest)     {}
func publishAccess([]ui.AccessItem) {}

func (w *Window) closeApproved() { w.window.Perform(system.ActionClose) }
