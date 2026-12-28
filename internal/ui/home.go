package ui

import (
	"fmt"
	"path/filepath"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Tests opt in with a temporary directory. A plain View has no access to the
// user's settings, session or recovery files.
func (v *View) StartHome(dir string, err error) {
	if err != nil {
		v.alerts.post("Session", failure, "App data unavailable. "+err.Error())
		return
	}
	v.home = app.StartHome(dir, v.session, v.invalidate)
	v.shelfPath = filepath.Join(dir, "instruments.json")
	v.shelf, err = storage.ReadShelf(v.shelfPath)
	if err != nil {
		v.shelfIssue = storage.Display(err.Error())
		v.alerts.post("Instruments", failure, v.shelfIssue)
	}
}

func (c canvas) recoveryDialog(height int) {
	p := c.session.Offer
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	b := box{(c.width - 600) / 2, (height - 196) / 2, 600, 196}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	c.expose("recovery", box{x, y, 548, 109}, AccessItem{Role: "text", Label: fmt.Sprintf("Recover an unsaved pattern? %d BPM, %d tracks. Restore opens an edited Untitled pattern.", p.BPM, len(p.Tracks))})
	c.text(box{x, y, 548, 42}, "Recover an unsaved pattern?", 20, font.Bold, foreground, layout.W)
	c.label(box{x, y + 44, 546, 28}, fmt.Sprintf("%d BPM · %s · %s", p.BPM, countLabel(len(p.Tracks), "track"), p.ExportSpan().Label("beat")+" for export"), 14, mint)
	c.label(box{x, y + 72, 546, 28}, "Restore opens an edited Untitled pattern. Your saved file stays intact.", 14, grey)
	discard := c.chip(box{x, y + 125, 153, 34}, "recovery.discard", "Discard copy", "Discard recovery copy", false, warning)
	restore := c.chip(box{x + 393, y + 125, 157, 34}, "recovery.restore", "Restore", "Restore unsaved pattern", true, mint)
	if discard || restore {
		c.session.AnswerRecovery(restore)
		c.gtx.Execute(key.FocusCmd{})
		c.gtx.Execute(op.InvalidateCmd{})
	}
}
