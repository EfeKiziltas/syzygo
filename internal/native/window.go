// Package native connects the single Gio editor window to platform
// services. A native event never edits the document on the platform thread.
package native

import (
	"sync"

	"gioui.org/app"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

type Window struct {
	window *app.Window
	editor *ui.View
	kit    instrument.Kit
	active bool
	menu   ui.MenuState

	mu      sync.Mutex
	pending []message
}

type message struct {
	action  ui.MenuAction
	panel   uint64
	path    string
	replace bool
}

func New(w *app.Window, view *ui.View, kit instrument.Kit) *Window {
	return &Window{window: w, editor: view, kit: kit}
}

// BeforeFrame delivers actions in native event order. Gio drains final
// edits before applying any menu commands to the pattern.
func (w *Window) BeforeFrame() {
	if !w.active {
		return
	}
	w.mu.Lock()
	items := w.pending
	w.pending = nil
	w.mu.Unlock()
	for _, m := range items {
		if m.panel != 0 {
			w.editor.AnswerPanel(m.panel, m.path, m.replace)
		} else {
			w.editor.QueueMenu(m.action)
		}
	}
}

func (w *Window) AfterFrame() {
	if !w.active {
		return
	}
	state := w.editor.Menu()
	panel, pick := w.editor.TakePanel()
	if state == w.menu && !pick {
		return
	}
	w.menu = state
	w.window.Run(func() {
		update(state)
		if pick {
			showPanel(panel)
		}
	})
}
