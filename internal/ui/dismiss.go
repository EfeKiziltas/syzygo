package ui

import (
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/op"
)

// The same targets handle pointer, keyboard and reader activation.
const (
	closeNoticeID  = "alerts.close"
	cancelChoiceID = "choice/cancel"
	closeChoiceID  = "choice/close"
	cancelFileID   = "file.cancel"
	keepEditingID  = "quit.cancel"
)

// A dialog still owns the keystrokes that arrived while it covered
// the window. Leave Quit for the window's normal close check.
var dialogKeys = slices.Concat(editCommands, leavingKeys, []event.Filter{
	openKey, saveKey, exportKey, overviewKey, key.Filter{Name: "N", Required: key.ModShortcut},
})

// Process Cancel against the controls that are still on screen. Restore
// the editor's targets and reading order in the frame that uncovers it.
func (c canvas) beginControls() canvas {
	c.nav.begin(c.gtx, c.modalOpen())
	if !c.modalOpen() {
		return c
	}
	if !c.cancelModal() {
		c.gtx = c.gtx.Disabled()
		return c
	}
	c.discardDialogKeys()
	// A failed export can be waiting behind the instrument editor.
	// Keep the pattern covered until the retry is answered too.
	if c.modalOpen() {
		c.gtx = c.gtx.Disabled()
		return c
	}
	if c.nav.pointer {
		c.nav.back = focusSite{}
	}
	c.nav.scope(false)
	return c
}

func (c canvas) discardDialogKeys() {
	for {
		if _, ok := c.gtx.Event(dialogKeys...); !ok {
			return
		}
	}
}

func (c canvas) cancelModal() bool {
	switch {
	case c.session.Offer != nil:
		return false
	case c.details != nil:
		if !c.cancelled(closeNoticeID) {
			return false
		}
		c.details = nil
	case c.confirmClose:
		if !c.bound(c.question).cancelled(keepEditingID) {
			return false
		}
		// Keep editing answers any repeat that arrived while this
		// question was on screen. Still track Q until its release.
		c.takeClose(c.gtx)
		c.confirmClose = false
	case c.chooser != nil:
		if c.busy && c.working == shelfChange {
			return false
		}
		if !c.bound(c.chooser).cancelled(closeChoiceID, cancelChoiceID) {
			return false
		}
		// A menu Save queued for this edit cannot follow Cancel
		// back to the pattern in the same frame.
		if c.canSaveEdit() {
			c.retireMenu()
		}
		c.chooser = nil
	case c.busy && !c.waitingForSave():
		return false
	case c.dialog != nil && (!c.dialog.native || c.dialog.formats):
		if !c.bound(c.dialog).cancelled(cancelFileID) {
			return false
		}
		c.cancelDialog()
	default:
		return false
	}
	c.gtx.Execute(key.FocusCmd{})
	c.gtx.Execute(op.InvalidateCmd{})
	return true
}

func (c canvas) cancelled(ids ...string) bool {
	for _, id := range ids {
		if c.takeClick(c.controls[id]) {
			return true
		}
	}
	if c.canSaveEdit() {
		// Read Escape alongside Save. It can cancel the edit or
		// just the request for a filename that followed it.
		return false
	}
	for {
		ev, ok := c.gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			return false
		}
		if ev.(key.Event).State == key.Press {
			return true
		}
	}
}
