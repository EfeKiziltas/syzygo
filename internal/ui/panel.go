package ui

import (
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// PanelRequest is a one-shot request for the platform's open or save
// sheet. The original, unshortened path belongs to the operating system.
type PanelRequest struct {
	ID                                 uint64
	Open                               bool
	Title, Folder, Filename, Extension string
}

// NativePanels enables system sheets. The portable path entry remains
// available for retries with diagnostics, and for other platforms.
func (v *View) NativePanels(enabled bool) { v.nativePanels = enabled }

func (v *View) protectDialog() {
	d := v.dialog
	if !d.protected && v.home != nil {
		v.home.Protect(v.session)
		d.protected = true
	}
}

// TakePanel runs after the complete frame has been submitted. Forcing
// recovery here also covers a Save requested on the last event of a frame.
func (v *View) TakePanel() (PanelRequest, bool) {
	d := v.dialog
	if d == nil || !d.native || d.panelID != 0 || d.formats || v.CloseApproved || v.busy {
		return PanelRequest{}, false
	}
	v.protectDialog()
	v.panelSerial++
	d.panelID = v.panelSerial
	open := isRead(d.action)
	dir, file := filepath.Split(d.original)
	if open {
		file = ""
	}
	title := [...]string{"Open Pattern", "Save Pattern", "Export WAV", "Export MIDI", "Export Overview", "Load WAV"}[d.action]
	return PanelRequest{ID: d.panelID, Open: open, Title: title, Folder: filepath.Clean(dir), Filename: file, Extension: strings.TrimPrefix(d.action.ext(), ".")}, true
}

// AnswerPanel ignores delayed replies from obsolete sheets. Only the OS
// confirmation for this exact destination permits replacing a file.
func (v *View) AnswerPanel(id uint64, path string, replace *storage.Target) {
	d := v.dialog
	if d == nil || !d.native || id == 0 || d.panelID != id || v.CloseApproved {
		return
	}
	v.menuVersion++
	if path == "" {
		v.cancelDialog()
		return
	}
	next := newDialog(d.action, path)
	next.protected = true
	next.target = d.target
	v.dialog = next
	if d.action == openFile && v.session.Dirty() {
		// Retain the same Save and open / Discard and open question as
		// portable file entry. A selection alone never discards edits.
		next.focus = false
		return
	}
	if !isRead(d.action) {
		next.replace = replace
	}
	v.submit()
}

func isRead(a fileAction) bool { return a == openFile || a == loadSample }

func (v *View) cancelDialog() {
	v.dialog = nil
	v.closePending = false
	v.openAfterSave = ""
}

func (c canvas) exportFormats(height int) {
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	b := box{(c.width - 486) / 2, (height - 162) / 2, 486, 162}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	c.text(box{b.x + 24, b.y + 12, 360, 36}, "Export", 20, font.Bold, foreground, layout.W)
	cancel := c.iconButton(box{b.x + b.w - 54, b.y + 8, 32, 32}, "file.cancel", "Cancel", closeIcon, true)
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
		c.cancelDialog()
		c.gtx.Execute(op.InvalidateCmd{})
		return
	}
	for i, action := range []fileAction{wavFile, midiFile, svgFile} {
		label := [...]string{"WAV audio", "MIDI notes", "SVG overview"}[i]
		if c.chip(box{b.x + 24 + 149*i, b.y + 66, 139, 36}, "file."+strings.ToUpper(action.ext()[1:]), label, label, false, mint) {
			c.dialog = nil
			c.ask(action)
			c.gtx.Execute(op.InvalidateCmd{})
			return
		}
	}
	c.readLabel("file.scope", box{b.x + 24, b.y + 111, b.w - 48, 30}, "Audio and MIDI use the mix. The score includes muted tracks.", 13, grey)
}
