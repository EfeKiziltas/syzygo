package ui

import (
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

// RequestClose runs on the window goroutine. Recheck the latest document
// once any outstanding file operation has completed.
func (v *View) RequestClose() bool {
	if v.CloseApproved {
		return true
	}
	if v.confirmClose {
		return false
	}
	if v.busy {
		v.closePending = true
		return false
	}
	if v.lab != nil {
		return v.closeLab()
	}
	if v.session.Offer != nil || !v.session.AskOnQuit() {
		v.CloseApproved = true
		return true
	}
	v.session.Stop()
	v.pendingKnob = nil
	v.chooser = nil
	v.details = nil
	v.dialog = nil
	v.openAfterSave = ""
	v.confirmClose = true
	v.question++
	v.discardRisk, v.discardHint = "", ""
	if v.home != nil {
		if risk := v.home.ReviewQuit(v.session); risk != nil {
			v.discardHint = risk.Error()
		}
	}
	v.invalidate()
	return false
}

func (c canvas) closeDialog(height int) {
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	b := box{(c.width - 700) / 2, (height - 175) / 2, 700, 175}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	c.text(box{x, y, 490, 42}, "Save changes before closing?", 20, font.Bold, foreground, layout.W)
	message := "Discard leaves your saved file alone and resumes these edits as Untitled."
	if c.home == nil {
		message = "Discarding changes will lose edits made since the last save."
	}
	for _, t := range c.session.Editor.Pattern().Tracks {
		if t.Error != "" {
			message = "Finish the highlighted notation before saving and closing. Discard may lose unfinished text."
			break
		}
	}
	if c.discardHint != "" {
		message = c.discardHint
	}
	label := "Discard"
	if c.discardRisk != "" {
		message = c.discardRisk
		label = "Quit anyway"
	}
	c.paragraph(x, y+47, 650, message, 14, font.Normal, grey)
	c.expose("question", box{x, y, 650, 95}, AccessItem{Role: "text", Label: "Save changes before closing? " + message})
	discard := c.chip(box{x, y + 101, 133, 34}, "quit.discard", label, label+" and quit", false, warning)
	cancel := c.chip(box{x + 367, y + 101, 116, 34}, "quit.cancel", "Cancel", "Keep editing", false, mint)
	save := c.chip(box{x + 493, y + 101, 159, 34}, "quit.save", "Save", "Save before closing", true, mint)
	for {
		e, ok := c.gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if k, ok := e.(key.Event); ok && k.State == key.Press {
			cancel = true
		}
	}
	if cancel {
		discard, save = false, false
	}
	if discard && c.home != nil {
		if err := c.home.Discard(c.session); err != nil && c.discardRisk != err.Error() {
			c.discardRisk = err.Error()
			c.question++
			c.gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	if cancel || save || discard {
		c.confirmClose = false
		c.gtx.Execute(key.FocusCmd{})
		c.gtx.Execute(op.InvalidateCmd{})
		c.CloseApproved = discard
		if save {
			c.closePending = true
			c.save()
		}
	}
}

// WindowClose defers a native close to the next frame so the text and
// pointer events already in Gio's queue are included in the decision.
func (v *View) WindowClose() bool {
	if v.CloseApproved {
		return true
	}
	v.windowClose = true
	v.invalidate()
	return false
}

func (v *View) closeInput(gtx layout.Context) {
	requested := v.windowClose
	v.windowClose = false
	for {
		ev, ok := gtx.Event(withRelease(nil, "Q"))
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok {
			if k.State == key.Press && k.Modifiers == key.ModShortcut && !v.quitHeld {
				requested = true
			}
			v.quitHeld = k.State == key.Press
		}
	}
	if !requested {
		return
	}
	if v.access.busy() || len(v.menuEvents) != 0 {
		// Gio may still need to consume a reader press. In Sound Lab,
		// the reader may also just have released a queued Save or Undo.
		v.windowClose = true
		gtx.Execute(op.InvalidateCmd{})
		return
	}
	if d := v.chooser; v.lab != nil && d != nil && (d.mode == setKnob || d.mode == renameSound || d.mode == renameInstrument) {
		canvas{View: v, gtx: gtx}.commitField(d)
		if v.chooser != nil {
			// Invalid text stays available to correct or cancel.
			return
		}
	}
	v.endEdit()
	v.pendingKnob = nil
	v.order.cancel()
	v.RequestClose()
}
