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
		v.problems["Session"] = "App data unavailable. " + storage.Display(err.Error())
		return
	}
	v.home = app.StartHome(dir, v.session, v.invalidate)
	v.shelfPath = filepath.Join(dir, "instruments.json")
	v.shelf, err = storage.ReadShelf(v.shelfPath)
	if err != nil {
		v.shelfIssue = storage.Display(err.Error())
		v.problems["Instruments"] = v.shelfIssue
	}
}

func (c canvas) recoveryDialog(height int) {
	p := c.session.Offer
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(rgb(0x020304), 184))
	b := box{(c.width - 600) / 2, (height - 196) / 2, 600, 196}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	c.text(box{x, y, 548, 42}, "Recover an unsaved pattern?", 20, font.Bold, white, layout.W)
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

// Show file, sound and local storage problems independently. A completed
// export cannot obscure the Retry button or retire an unrelated warning.
func (c canvas) status(y int) int {
	start := y
	line := func(text string, col ink) {
		c.fill(box{0, y, c.width, 30}, 0, panel)
		c.label(box{18, y, c.width - 125, 30}, text, 13, col)
	}
	if c.outputError != nil {
		text := storage.Display(c.outputError.Error())
		line("Audio unavailable · "+text, warning)
		if c.chip(box{c.width - 106, y + 2, 88, 26}, "retry", "Retry", "Retry audio output", false, mint) {
			c.Retry = true
			c.outputError = nil
		}
		c.hint(box{c.width - 106, y + 2, 88, 26}, "retry", text)
		y += 30
	} else if !c.ready {
		line("Preparing kit and audio output…", grey)
		y += 30
	}
	for _, topic := range []string{"Session", "Recovery", "Copy", "Settings", "Samples", "Instruments"} {
		if problem := c.problems[topic]; problem != "" {
			line(topic+" · "+problem, warning)
			if c.iconButton(box{c.width - 46, y, 30, 30}, "dismiss."+topic, "Dismiss "+topic+" warning", closeIcon, true) {
				delete(c.problems, topic)
			}
			y += 30
		}
	}
	if c.busy {
		msg := [...]string{"Opening pattern…", "Saving pattern…", "Preparing audio…", "Exporting MIDI…", "Exporting overview…", "Loading WAV…", "Updating my instruments…"}[c.working]
		if c.working == wavFile {
			if n := c.percent.Load(); n > 0 {
				msg = fmt.Sprintf("Exporting WAV · %d%%", n)
			}
		}
		if c.closePending {
			msg += "   ·   Waiting to close"
		}
		line(msg, grey)
		y += 30
	} else if c.notice != "" {
		if c.gtx.Now.Before(c.noticeUntil) {
			line(c.notice, mint)
			if c.iconButton(box{c.width - 46, y, 30, 30}, "notice", "Dismiss file notice", closeIcon, true) {
				c.notice = ""
			}
			c.gtx.Execute(op.InvalidateCmd{At: c.noticeUntil})
			y += 30
		} else {
			c.notice = ""
		}
	}
	return y - start
}
