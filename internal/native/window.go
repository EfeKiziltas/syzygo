// Package native connects the single Gio editor window to platform
// services. A native event never edits the document on the platform thread.
package native

import (
	"sync"

	"gioui.org/app"
	"gioui.org/io/event"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

type Window struct {
	window         *app.Window
	editor         *ui.View
	kit            instrument.Kit
	active         bool
	closing        bool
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
	first := len(w.pending) == 0
	w.pending = append(w.pending, m)
	w.mu.Unlock()
	if first {
		// Invalidate holds Gio's invalidation mutex. On the AppKit thread
		// it can synchronously re-enter the event loop, which needs the
		// same mutex. Wake on a Go thread once per batch of native events.
		go w.window.Invalidate()
	}
}

func New(w *app.Window, view *ui.View, kit instrument.Kit) *Window {
	return &Window{window: w, editor: view, kit: kit}
}

// NextEvent owns the lifetime of the single editor window. AppKit can
// keep the native view alive after the window has closed. Its detachment
// ends an approved close even if the final deallocation happens later.
// A transient detachment during normal use must leave the editor running.
func (w *Window) NextEvent() event.Event {
	e := w.window.Event()
	attached := w.active
	w.handle(e)
	if attached && !w.active && w.closing {
		return app.DestroyEvent{}
	}
	return e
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
	if w.editor.CloseApproved {
		if !w.closing {
			w.closing = true
			w.closeApproved()
		}
		return
	}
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
