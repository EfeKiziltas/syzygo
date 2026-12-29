package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// MenuState is a copy of the last frame's menu availability. A native
// menu never reads the document from the AppKit thread.
type MenuState struct {
	SoundLab                                                bool
	Version                                                 uint64
	Locked, Files, Undo, Redo, New, Playback, Playing, Text bool
}

type MenuAction struct {
	Version uint64
	Name    string
	Family  instrument.Family
	Slot    int
}

func (v *View) Menu() MenuState {
	if v.lab != nil {
		return v.labMenu()
	}
	editor := v.session.Editor
	locked := v.modalOpen() || v.CloseApproved
	text := !(v.dialog != nil && v.dialog.action == openFile && v.session.Dirty()) && v.typing && !v.confirmClose && v.session.Offer == nil && v.details == nil
	return MenuState{
		Version: v.menuVersion, Locked: locked, Files: !locked && !v.busy,
		Undo: text || !locked && editor.CanUndo(), Redo: text || !locked && editor.CanRedo(),
		New:      !locked && len(editor.Pattern().Tracks) < document.MaxTracks,
		Playback: !locked && (v.ready || v.outputError != nil), Playing: v.session.WantPlay, Text: text,
	}
}

func (v *View) syncMenu() {
	// A delayed command still belongs to the displayed Play or Stop.
	// Changing that title retires events from the previous menu.
	if blocked := v.modalOpen(); blocked != v.menuBlocked || v.session.WantPlay != v.menuPlaying {
		v.menuBlocked = blocked
		v.menuPlaying = v.session.WantPlay
		v.menuVersion++
		if v.lab != nil {
			v.lab.stopSince = v.menuVersion
		}
	}
}

func (v *View) currentMenu(action MenuAction) bool {
	if action.Version == v.menuVersion {
		return true
	}
	// A Sound Lab save replaces the draft and retires its commands.
	// Stop still belongs to the same uninterrupted playback. Opening a
	// question, stopping or starting again ends that interval.
	return v.lab != nil && action.Name == "play" && v.menuPlaying && v.session.WantPlay &&
		action.Version >= v.lab.stopSince && action.Version < v.menuVersion
}

// QueueMenu runs on the window goroutine. Recheck the version again
// after draining the last text, pointer and file events of this frame.
func (v *View) QueueMenu(action MenuAction) {
	if action.Name == "quit" {
		v.WindowClose()
		return
	}
	if !v.currentMenu(action) || v.windowClose || v.modalOpen() || v.CloseApproved {
		return
	}
	if !v.deferMenu(action) {
		v.menuEvents = append(v.menuEvents, action)
	}
}

// Keyboard shortcuts share the menu's position in the reader queue.
// Stop must remain immediate, even with buffered reader input.
func (v *View) deferMenu(action MenuAction) bool {
	if !v.access.busy() || action.Name == "play" && v.session.WantPlay {
		return false
	}
	v.access.pending = append(v.access.pending, accessEvent{menu: action})
	return true
}

func (c canvas) menuInput() {
	// Read the button from the previous frame before opening a file
	// sheet. This also paints a fresh Stop target on the Play frame.
	if b := c.controls["play"]; b != nil && b.enabled && c.gtx.Enabled() && b.binding == c.session.WantPlay && b.Clicked(c.gtx) {
		c.nav.pointer = b.pointerClick(c.gtx.Now)
		c.endEdit()
		c.command(MenuAction{Name: "play"})
	}
	for _, a := range c.menuEvents {
		if c.modalOpen() || c.CloseApproved || !c.currentMenu(a) {
			continue
		}
		c.command(a)
	}
	clear(c.menuEvents)
	c.menuEvents = c.menuEvents[:0]
}

func (c canvas) command(a MenuAction) {
	if c.modalOpen() || c.CloseApproved {
		return
	}
	if a.Name == "play" {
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
		c.ask(openFile)
	case "save":
		c.save()
	case "saveAs":
		c.ask(saveFile)
	case "midi":
		c.ask(midiFile)
	case "wav":
		c.ask(wavFile)
	case "svg":
		c.ask(svgFile)
	case "undo", "redo":
		// Text editors consume the shortcut through Gio, including when
		// AppKit forwards a menu selection with the text field focused.
		if c.textFocused(c.gtx) {
			return
		}
		c.endEdit()
		editor := c.session.Editor
		before := editor.Pattern()
		if a.Name == "undo" {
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
	c.gtx.Execute(op.InvalidateCmd{})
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
