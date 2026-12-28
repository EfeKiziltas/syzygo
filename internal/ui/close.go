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
	if v.busy {
		v.closePending = true
		return false
	}
	if v.CloseApproved || !v.session.Dirty() {
		return true
	}
	v.session.WantPlay = false
	v.session.Player.Stop()
	v.dialog = nil
	v.openAfterSave = ""
	v.confirmClose = true
	v.invalidate()
	return false
}

func (c canvas) closeDialog(height int) {
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(rgb(0x020304), 184))
	b := box{(c.width - 540) / 2, (height - 175) / 2, 540, 175}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	c.text(box{x, y, 490, 42}, "Save changes before closing?", 20, font.Bold, white, layout.W)
	message := "Discarding changes will lose edits made since the last save."
	for _, t := range c.session.Editor.Pattern().Tracks {
		if t.Error != "" {
			message = "Saving keeps playable notes only. Unfinished text will be lost."
			break
		}
	}
	c.label(box{x, y + 46, 494, 28}, message, 14, grey)
	discard := c.chip(box{x, y + 101, 121, 34}, "quit.discard", "Discard", "Discard and quit", false, warning)
	cancel := c.chip(box{x + 207, y + 101, 116, 34}, "quit.cancel", "Cancel", "Keep editing", false, mint)
	save := c.chip(box{x + 333, y + 101, 159, 34}, "quit.save", "Save", "Save before closing", true, mint)
	for {
		e, ok := c.gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if k, ok := e.(key.Event); ok && k.State == key.Press {
			cancel = true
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
