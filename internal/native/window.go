// Package native connects the single Gio editor window to platform
// services. A native event never edits the document on the platform thread.
package native

import (
	"sync"

	"gioui.org/app"
	"gioui.org/io/event"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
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
	proposal       saveProposal // AppKit thread only

	mu      sync.Mutex
	pending []message
}

type message struct {
	look    appearance
	action  ui.MenuAction
	access  ui.AccessAction
	panel   uint64
	path    string
	replace *storage.Target
}

// AppKit can alter the filename or ask whether to replace an existing
// file. Capture the proposed destination before it asks that question.
type saveProposal struct {
	id       uint64
	path     string
	existing *storage.Target
}

func (w *Window) proposeSave(id uint64, path string) {
	w.proposal = saveProposal{id: id, path: path}
	if path != "" {
		// On a failed lookup the worker may only create a new file.
		// It handles diagnostics and any further question.
		w.proposal.existing, _ = storage.Replacement(path)
	}
}

func (w *Window) panelAnswer(id uint64, path string) message {
	p := w.proposal
	m := message{panel: id, path: path}
	if p.id == id {
		if p.path == path {
			m.replace = p.existing
		}
		w.proposal = saveProposal{}
	}
	return m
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

// NextEvent owns the lifetime of the single editor window.
func (w *Window) NextEvent() event.Event {
	return w.translate(w.window.Event())
}

func (w *Window) requestClose() bool {
	// A red-button close comes through Gio, outside the AppKit message
	// queue. Deliver earlier edits before the window stops accepting input.
	w.BeforeFrame()
	return w.editor.WindowClose()
}

// AppKit can retain the view after close. On X11 the driver is already
// gone after detachment and another Event can initialise a second window.
// Treat detachment as final only after the editor has approved closing.
func (w *Window) translate(e event.Event) event.Event {
	if cfg, ok := e.(app.ConfigEvent); ok && !cfg.Config.Focused {
		w.editor.WindowBlur()
	}
	w.handle(e)
	if view, ok := e.(app.ViewEvent); ok {
		if view.Valid() {
			detectRepeat(view)
		} else if w.closing {
			e = app.DestroyEvent{}
			w.handle(e)
		}
	}
	return e
}

// BeforeFrame delivers actions in native event order. Gio drains final
// edits before applying any menu commands to the pattern.
func (w *Window) BeforeFrame() {
	w.apply(w.take())
}

func (w *Window) take() []message {
	w.mu.Lock()
	items := w.pending
	w.pending = nil
	w.mu.Unlock()
	return items
}

func (w *Window) apply(items []message) {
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
	access, refresh := w.editor.TakeAccess()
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
			publishAccess(access)
		}
		if pick {
			showPanel(panel)
		}
	})
}
