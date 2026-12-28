//go:build !darwin || !cgo || ios

package native

import (
	"gioui.org/io/event"

	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// Other platforms use the in-window file chooser and keyboard commands.
func (*Window) Event(event.Event) {}
func update(ui.MenuState)         {}
func showPanel(ui.PanelRequest)   {}
