//go:build darwin && cgo && !ios

package native

/*
#cgo CFLAGS: -fobjc-arc -x objective-c -Wno-deprecated-declarations
#cgo LDFLAGS: -framework AppKit
#include <stdlib.h>
#include "menu_darwin.h"
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"

	"github.com/EfeKiziltas/syzygo/internal/buildinfo"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// AppKit has a single application menu. Clear the destination before a
// native handle is detached so a late sheet answer cannot target it.
var current atomic.Pointer[Window]

func (w *Window) closeApproved() {
	w.window.Run(func() { C.syzygoCloseApproved() })
}

func (w *Window) handle(e event.Event) {
	if _, changed := e.(app.ConfigEvent); changed && w.active {
		// Gio can reapply its minimum after a title or mode change.
		w.window.Run(func() { C.syzygoMinimum() })
	}
	native, ok := e.(app.AppKitViewEvent)
	if !ok {
		return
	}
	if w.active {
		current.CompareAndSwap(w, nil)
		w.window.Run(func() {
			C.syzygoUninstall()
			w.proposal = saveProposal{}
		})
		w.editor.NativePanels(false)
		w.editor.EnableAccess(false)
		w.mu.Lock()
		w.pending = nil
		w.mu.Unlock()
		w.active = false
	}
	if native.View == 0 {
		return
	}
	w.active = true
	w.editor.NativePanels(true)
	w.editor.EnableAccess(true)
	current.Store(w)
	w.menu = w.editor.Menu()
	w.window.Run(func() {
		version := C.CString(buildinfo.Version())
		defer C.free(unsafe.Pointer(version))
		C.syzygoInstall(C.uintptr_t(native.View), version, flag(w.menu.SoundLab))
		if w.menu.SoundLab {
			update(w.menu)
			return
		}
		for _, family := range instrument.Families {
			for i, p := range w.kit[family] {
				addPreset(family, p.Label, i)
			}
		}
		update(w.menu)
	})
}

func addPreset(f instrument.Family, label string, slot int) {
	family, title, sound := C.CString(string(f)), C.CString(f.Name()), C.CString(label)
	defer C.free(unsafe.Pointer(family))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(sound))
	C.syzygoPreset(family, title, sound, C.int(slot))
}

func flag(ok bool) C.int {
	if ok {
		return 1
	}
	return 0
}

func update(m ui.MenuState) {
	C.syzygoUpdateMenu(C.SyzygoMenu{version: C.uint64_t(m.Version), locked: flag(m.Locked), files: flag(m.Files), save: flag(m.Save),
		undo: flag(m.Undo), redo: flag(m.Redo), create: flag(m.New), playback: flag(m.Playback), playing: flag(m.Playing), text: flag(m.Text)})
}

func showPanel(p ui.PanelRequest) {
	title, path, name, ext := C.CString(p.Title), C.CString(p.Folder), C.CString(p.Filename), C.CString(p.Extension)
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(path))
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(ext))
	C.syzygoPanel(C.uint64_t(p.ID), flag(p.Open), title, path, name, ext)
}

func deliver(m message) {
	w := current.Load()
	if w == nil {
		return
	}
	w.enqueue(m)
}

//export syzygoAppearance
func syzygoAppearance(isLight C.int) {
	look := dark
	if isLight != 0 {
		look = light
	}
	deliver(message{look: look})
}

//export syzygoMenuCommand
func syzygoMenuCommand(version C.uint64_t, name, family *C.char, slot C.int) {
	deliver(message{action: ui.MenuAction{Version: uint64(version), Name: C.GoString(name), Family: instrument.Family(C.GoString(family)), Slot: int(slot)}})
}

//export syzygoPanelProposal
func syzygoPanelProposal(request C.uint64_t, path *C.char) {
	if w := current.Load(); w != nil {
		w.proposeSave(uint64(request), C.GoString(path))
	}
}

//export syzygoPanelAnswer
func syzygoPanelAnswer(request C.uint64_t, path *C.char) {
	if w := current.Load(); w != nil {
		w.enqueue(w.panelAnswer(uint64(request), C.GoString(path)))
	}
}
