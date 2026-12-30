package ui

import (
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// MenuState is a copy of the last frame's menu availability. A native
// menu never reads the document from the AppKit thread.
type MenuState struct {
	SoundLab                                                      bool
	Version                                                       uint64
	Locked, Files, Save, Undo, Redo, New, Playback, Playing, Text bool
}

type MenuAction struct {
	Version uint64
	Name    string
	Family  instrument.Family
	Slot    int
	pointer bool // A toolbar click delayed by a reader edit.
}

func (v *View) Menu() MenuState {
	if v.lab != nil {
		return v.labMenu()
	}
	editor := v.session.Editor
	locked := v.modalOpen() || v.CloseApproved
	files := !locked && !v.busy
	text := !(v.dialog != nil && v.dialog.action == openFile && v.session.Dirty()) && v.typing && !v.confirmClose && v.session.Offer == nil && v.details == nil
	return MenuState{
		Version: v.menuVersion, Locked: locked, Files: files, Save: files || v.canSaveEdit(),
		Undo: text || !locked && editor.CanUndo(), Redo: text || !locked && editor.CanRedo(),
		New:      !locked && len(editor.Pattern().Tracks) < document.MaxTracks,
		Playback: !locked && (v.ready || v.outputError != nil), Playing: v.session.WantPlay, Text: text,
	}
}

// A sheet, a new target or a replacement output retires the menu.
// Changing just the Play title must not cancel a queued Save or Undo.
func (v *View) retireMenu() {
	v.menuVersion++
	v.actionsSince = v.menuVersion
}

func (v *View) syncMenu() {
	blocked := v.modalOpen()
	switch {
	case blocked != v.menuBlocked:
		v.retireMenu()
	case v.session.WantPlay != v.menuPlaying:
		v.menuVersion++
	default:
		return
	}
	v.menuBlocked = blocked
	v.menuPlaying = v.session.WantPlay
	if v.lab != nil {
		v.lab.stopSince = v.menuVersion
	}
}

func (v *View) currentMenu(action MenuAction) bool {
	if action.Version >= v.menuVersion {
		return action.Version == v.menuVersion
	}
	if action.Name != "play" {
		return action.Version >= v.actionsSince
	}
	// A Sound Lab save replaces the draft and retires its commands.
	// Stop still belongs to the same uninterrupted playback. Opening a
	// question, stopping or starting again ends that interval.
	return v.lab != nil && v.menuPlaying && v.session.WantPlay && action.Version >= v.lab.stopSince
}

// QueueMenu runs on the window goroutine. Recheck the version again
// after draining the last text, pointer and file events of this frame.
func (v *View) QueueMenu(action MenuAction) {
	if action.Name == "quit" {
		v.WindowClose()
		return
	}
	if !v.currentMenu(action) || v.windowClose || v.CloseApproved {
		return
	}
	if v.modalOpen() && !(action.Name == "save" && v.canSaveEdit()) {
		return
	}
	v.queueCommand(action)
}

// Keyboard shortcuts share the menu's position in the reader queue.
// Stop stays immediate. Escape must retire hidden controls before
// the reader can act on them.
func (v *View) queueCommand(action MenuAction) {
	if !v.access.busy() || action.Name == "escape" || action.Name == "play" && v.session.WantPlay {
		v.menuEvents = append(v.menuEvents, action)
		return
	}
	v.access.pending = append(v.access.pending, accessEvent{menu: action})
}

// A file command can arrive in the same frame as more presses on
// the old window. Stop remains available. Leave earlier reader edits
// enabled until the file command reaches the front of their queue.
func (c canvas) patternInput() layout.Context {
	ready := c.fileCommandReady()
	if !ready && (c.nav.file.Name == "" || c.access.busy()) {
		c.playInput()
		return c.gtx
	}
	if c.session.WantPlay {
		c.playClick()
	}
	if ready {
		c.applyMenu(1)
	}
	return c.gtx.Disabled()
}

func (c canvas) fileCommandReady() bool {
	if len(c.menuEvents) == 0 {
		return false
	}
	first := c.menuEvents[0]
	return first.pointer || c.nav.queuedFile && c.asksPath(first.Name)
}

func (c canvas) playClick() {
	// Read the button from the previous frame before opening a file
	// sheet. This also paints a fresh Stop target on the Play frame.
	if c.bound(c.session.WantPlay).takeClick(c.controls["play"]) {
		c.command(MenuAction{Name: "play"})
	}
}

func (c canvas) playInput() {
	c.playClick()
	// With no keyboard focus we can read free Space now. Keep the
	// shortcuts in order and give focused controls first refusal.
	if !c.modalOpen() && keysFree(c.gtx) {
		c.shortcuts(key.Event{}, c.session.Editor.Pattern())
	}
	// Never move Play ahead of an earlier command such as Open.
	n := 0
	for n < len(c.menuEvents) && c.menuEvents[n].Name == "play" {
		n++
	}
	c.applyMenu(n)
}

// A toolbar click may complete an earlier reader action. Put it
// before any native or keyboard commands waiting for that change.
func (c canvas) toolbar(name string) {
	c.menuEvents = slices.Insert(c.menuEvents, 0, MenuAction{Version: c.menuVersion, Name: name})
}

func (c canvas) applyMenu(n int) {
	for _, a := range c.menuEvents[:n] {
		if c.currentMenu(a) {
			c.command(a)
		}
	}
	c.menuEvents = slices.Delete(c.menuEvents, 0, n)
}

func (c canvas) command(a MenuAction) {
	if c.modalOpen() || c.CloseApproved {
		if a.Name == "save" && c.canSaveEdit() {
			c.chooser.save = true
		}
		return
	}
	if a.pointer {
		// A click on a file button frees Space for playback, even
		// when an earlier reader action had focus until this frame.
		c.nav.pointer = true
		c.pointerFocus(c.gtx)
		c.endEdit()
	}
	// A file command can wait behind a reader edit. The filename
	// and an early Cancel belong to that command alone.
	var path readerKeys
	if c.access != nil && c.access.text.file == a {
		path = c.access.text.batches
		if path.cancelled() {
			return
		}
	}
	switch a.Name {
	case "escape":
		c.order.held = ""
		if c.focused || c.typing {
			c.releaseFocus(c.gtx)
		} else {
			c.inspector = 0
			c.masterEQ = false
		}
		c.gtx.Execute(op.InvalidateCmd{})
		return
	case "play":
		// The menu, Space and the button can all operate the same frame.
		if c.changedOutput || c.playPressed {
			return
		}
		c.playPressed = true
		if c.session.WantPlay {
			c.cancelAuditions()
		}
	}
	if c.lab != nil {
		c.labCommand(a)
		return
	}
	switch a.Name {
	case "open":
		c.menuFile(openFile)
	case "save":
		c.save()
	case "saveAs":
		c.menuFile(saveFile)
	case "midi":
		c.menuFile(midiFile)
	case "wav":
		c.menuFile(wavFile)
	case "export":
		c.chooseExport()
	case "svg":
		c.menuFile(svgFile)
	case "undo", "redo":
		// Text editors consume the shortcut through Gio, including when
		// AppKit forwards a menu selection with the text field focused.
		if c.textFocused(c.gtx) {
			return
		}
		c.patternHistory(a.Name)
	case "new":
		if len(c.session.Editor.Pattern().Tracks) >= document.MaxTracks {
			return
		}
		if a.Family == "" {
			c.browse(newInstrument, document.Track{})
			return
		}
		presets := c.session.Kit[a.Family]
		if a.Slot < 0 || a.Slot >= len(presets) {
			return
		}
		c.endEdit()
		c.gtx.Execute(key.FocusCmd{})
		c.editResult(c.makeTrack(presets[a.Slot]))
	case "play":
		c.togglePlay()
	default:
		return
	}
	if c.dialog != nil && !c.dialog.native {
		c.dialog.history.first = path
	}
	c.gtx.Execute(op.InvalidateCmd{})
}

// A menu command and a key delivered to a control share the same
// pattern history. The caller has already resolved any text focus.
func (c canvas) patternHistory(name string) {
	c.endEdit()
	editor := c.session.Editor
	before := editor.Pattern()
	if name == "undo" {
		editor.Undo()
	} else {
		editor.Redo()
	}
	// A restored track may now be far outside the viewport. Bring
	// it back before the list retires the currently focused control.
	site := c.nav.last
	if i := site.row - 1; c.reveal == 0 && i >= 0 && i < len(before.Tracks) && c.gtx.Focused(site.tag) {
		id := before.Tracks[i].ID
		if editor.Pattern().Index(id) != i {
			c.reveal = id
		}
	}
}

func (v *View) textFocused(gtx layout.Context) bool {
	if v.number != nil && gtx.Focused(&v.number.field) {
		return true
	}
	r := v.rows[v.inspector]
	return r != nil && gtx.Focused(&r.notation)
}

func (c canvas) makeTrack(preset *instrument.Preset) error {
	e := c.session.Editor
	id, err := e.NewInstrument(preset, c.nameTaken)
	if err != nil {
		return err
	}
	c.inspector = 0
	c.row(id).making = true
	c.reveal = id
	if c.canPreview() && !c.session.WantPlay {
		p := e.Pattern()
		c.session.Listen(p.Tracks[p.Index(id)])
	}
	return nil
}
