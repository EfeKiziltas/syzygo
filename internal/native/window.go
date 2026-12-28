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
	window         *app.Window
	editor         *ui.View
	kit            instrument.Kit
	active         bool
	menu           ui.MenuState
	stopAppearance func()

	mu      sync.Mutex
	pending []message
}

type message struct {
	look    appearance
	action  ui.MenuAction
	access  ui.AccessAction
	panel   uint64
	path    string
	replace bool
}

type appearance byte

const (
	dark appearance = iota + 1
	light
)

func (w *Window) enqueue(m message) {
	w.mu.Lock()
	w.pending = append(w.pending, m)
	w.mu.Unlock()
	w.window.Invalidate()
}

func New(w *app.Window, view *ui.View, kit instrument.Kit) *Window {
	return &Window{window: w, editor: view, kit: kit}
}

// BeforeFrame delivers actions in native event order. Gio drains final
// edits before applying any menu commands to the pattern.
func (w *Window) BeforeFrame() {
	w.mu.Lock()
	items := w.pending
	w.pending = nil
	w.mu.Unlock()
	for _, m := range items {
		if m.look != 0 {
			w.editor.SetLight(m.look == light)
		} else if !w.active {
			continue
		} else if m.panel != 0 {
			w.editor.AnswerPanel(m.panel, m.path, m.replace)
		} else if m.access.ID != 0 {
			w.editor.QueueAccess(m.access)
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
	tree, refresh := w.editor.TakeAccess()
	if state == w.menu && !pick && !refresh {
		return
	}
	changed := state != w.menu
	w.menu = state
	w.window.Run(func() {
		if changed {
			update(state)
		}
		if refresh {
			publishAccess(tree)
		}
		if pick {
			showPanel(panel)
		}
	})
}
