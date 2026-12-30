package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

type fileAction int

const (
	openFile fileAction = iota
	saveFile
	wavFile
	midiFile
	svgFile
	loadSample
	shelfChange
)

func (a fileAction) ext() string {
	return [...]string{".json", ".json", ".wav", ".mid", ".svg", ".wav"}[a]
}

type dialog struct {
	native, formats bool
	panelID         uint64
	protected       bool
	action          fileAction
	path            widget.Editor
	history         textHistory
	lastPath        string
	message         string
	focus           bool
	original        string
	replace         *storage.Target
	target          document.SoundTarget
}

type fileResult struct {
	action   fileAction
	path     string
	replace  *storage.Target
	p        document.Pattern
	summary  string
	shelf    storage.Shelf
	reloaded bool
	renamed  string
	err      error
}

func (v *View) ask(a fileAction) {
	if !v.busy && v.dialog == nil && !v.CloseApproved {
		v.startDialog(a)
	}
}

// Export on the toolbar offers a choice before the native sheet.
// The portable file dialog already includes the formats.
func (c canvas) chooseExport() {
	if c.dialog != nil || c.CloseApproved {
		return
	}
	c.menuFile(wavFile)
	if c.dialog != nil && c.nativePanels {
		c.dialog.formats = true
	}
}

// A dialog present during Save belongs to a later file command. Save
// itself releases its dialog as soon as the worker takes the snapshot.
func (v *View) waitingForSave() bool {
	return v.busy && v.working == saveFile && v.dialog != nil
}

// A named Save and a file shortcut can arrive in one frame. Reserve
// the focus and filename for that shortcut. TakePanel and submit
// both wait for the write to finish.
func (c canvas) menuFile(a fileAction) {
	if !c.busy || c.filesReady && c.working == saveFile && !c.windowClose && !c.closePending {
		c.startDialog(a)
	}
}

func (v *View) startDialog(a fileAction) {
	home, _ := os.UserHomeDir()
	dir, stem := home, "pattern"
	if a == svgFile {
		stem = "overview"
	}
	if v.session.Path != "" {
		dir, stem = filepath.Dir(v.session.Path), storage.Stem(v.session.Path)
		if a == saveFile && !v.nativePanels {
			stem += " copy"
		}
	}
	path := filepath.Join(dir, stem+a.ext())
	if isRead(a) {
		path = dir + string(filepath.Separator)
	}
	v.dialog = newDialog(a, path)
	v.dialog.native = v.nativePanels
}

func newDialog(a fileAction, path string) *dialog {
	d := &dialog{action: a, focus: true, lastPath: storage.Display(path), original: path}
	path = d.lastPath
	d.path.SingleLine = true
	d.path.Submit = true
	d.history.open(&d.path, path)
	end := utf8.RuneCountInString(path)
	d.path.SetCaret(end, end)
	return d
}

// A native sheet can leave a path field for a question or retry.
func (v *View) hasPathField() bool {
	d := v.dialog
	return d != nil && !d.native && !d.formats
}

// A path request and a mouse click can arrive in either order. Observe
// presses and releases in window coordinates without taking the click
// away from its button, just as on the toolbar.
func (c canvas) watchPath(b box) {
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, savePress{})
	c.gtx.Event(tapEvents)
}

func (c canvas) fileDialog(height int) {
	d := c.dialog
	c.protectDialog()
	if d.formats {
		c.exportFormats(height)
		return
	}
	if d.native {
		// A click can have a deferred request for focus. Clear it
		// before Gio delivers any remaining text to the next frame,
		// even if the sheet closes before another redraw.
		c.gtx.Execute(key.FocusCmd{})
		return
	}
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	b := box{(c.width - 592) / 2, (height - 222) / 2, 592, 222}
	if c.access != nil && c.gtx.Enabled() {
		defer c.watchPath(b)
	}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	// Read typing and paste before changing the extension.
	_, submitted := c.dialogField(&d.path, &d.history, &d.focus, fieldActions{})
	title, okLabel := "Export", "Export"
	detail := fmt.Sprintf("%s beats of the current mix. Choose a destination.", c.session.Editor.Pattern().ExportSpan())
	warn := false
	switch d.action {
	case loadSample:
		title, okLabel = "Load WAV", "Load"
		detail = "Use an uncompressed recording of up to 50 MiB. Keep the first 10 seconds."
	case openFile:
		title, okLabel = "Open pattern", "Open"
		detail = "Choose a Syzygy or Syzygo JSON pattern."
		if c.session.Dirty() {
			warn = true
			detail = "Opening a pattern discards the current unsaved changes."
			okLabel = "Discard and open"
		}
	case saveFile:
		title, okLabel = "Save As", "Save"
		detail = "Save the playable pattern. Unfinished text stays in the editor."
	default:
		for i, a := range []fileAction{wavFile, midiFile, svgFile} {
			label := []string{"WAV", "MIDI", "SVG"}[i]
			if c.chip(box{x + 309 + i*80, y + 6, 74, 28}, "file."+label, label, label, d.action == a, mint) && d.action != a {
				src := d.path.Text()
				path := strings.TrimSuffix(src, filepath.Ext(src)) + a.ext()
				if c.session.Path == "" && (filepath.Base(src) == "pattern"+d.action.ext() || filepath.Base(src) == "overview.svg") {
					stem := "pattern"
					if a == svgFile {
						stem = "overview"
					}
					path = filepath.Join(filepath.Dir(src), stem+a.ext())
				}
				d.history.open(&d.path, path)
				d.path.SetCaret(utf8.RuneCountInString(path), utf8.RuneCountInString(path))
				d.action = a
				d.message = ""
			}
		}
	}
	if d.action == svgFile {
		title = "Export overview"
		detail = "Light SVG of the whole cycle, including all written tracks."
		if c.session.Score.Hidden != "" {
			detail = c.session.Score.Hidden
			warn = true
		}
	}
	waiting := c.waitingForSave()
	if waiting {
		detail = "Waiting for Save to finish…"
	}
	c.text(box{x, y, 300, 40}, title, 20, font.Bold, foreground, layout.W)
	col := grey
	if warn {
		col = warning
	}
	c.readLabel("file.detail", box{x, y + 41, 540, 27}, detail, 14, col)
	submit := submitted && !warn && d.replace == nil
	// SetText also emits ChangeEvent when restoring a failed path. Preserve
	// its explanation until the user actually changes that path.
	if current := d.path.Text(); current != d.lastPath {
		d.lastPath = current
		d.replace = nil
		d.original = ""
		d.message = ""
	}
	help := "Enter or paste a path ending in " + d.action.ext()
	col = grey
	if d.message != "" {
		help, col = d.message, warning
	}
	c.editBox(box{x, y + 75, 544, 34}, &d.path, "File path", help, d.message != "")
	c.readLabel("file.help", box{x, y + 115, 544, 26}, help, 13, col)

	if d.replace != nil {
		okLabel = "Replace"
	}
	saveFirst := !waiting && d.action == openFile && warn && c.chip(box{x, y + 154, 155, 34}, "file.saveFirst", "Save and open", "Save before opening", false, mint)
	c.chip(box{x + 271, y + 154, 104, 34}, cancelFileID, "Cancel", "Cancel", false, mint)
	if waiting {
		return
	}
	// A pending Replace belongs to this destination and format. A new
	// name needs a fresh Save or Export, even inside the same dialog.
	accept := c.bound(struct {
		dialog  *dialog
		action  fileAction
		replace *storage.Target
	}{d, d.action, d.replace})
	if accept.chip(box{x + 385, y + 154, 159, 34}, "file.submit", okLabel, okLabel, true, mint) {
		submit = true
	}
	if c.busy {
		return
	}
	if saveFirst {
		path, err := d.filename()
		if err != nil {
			d.message = err.Error()
			return
		}
		c.openAfterSave = path
		c.dialog = nil
		c.save()
		c.gtx.Execute(op.InvalidateCmd{})
	} else if submit {
		c.submit()
		c.gtx.Execute(op.InvalidateCmd{})
	}
}

func (d *dialog) filename() (string, error) {
	path := d.path.Text()
	if d.original != "" && path == storage.Display(d.original) {
		path = d.original
	}
	if strings.HasPrefix(path, "~/") {
		dir, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(dir, path[2:])
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != d.action.ext() && !(d.action == midiFile && ext == ".midi") {
		return "", fmt.Errorf("use a file name ending in %s", d.action.ext())
	}
	return filepath.Abs(path)
}

// Save As always asks for a destination. Save on a named document
// compares the disk contents before replacing that file.
func (v *View) save() {
	v.savePattern(v.session.Editor.Pattern())
}

func (v *View) savePattern(p document.Pattern) {
	if v.busy || v.dialog != nil || v.CloseApproved {
		return
	}
	if v.session.Path == "" {
		v.ask(saveFile)
		return
	}
	last := v.session.SavePoint()
	v.startFile(saveFile, v.session.Path, p, &last, nil)
}

// File IO only sees the snapshot captured on submission. Keep the dialog
// over the editor during Open to avoid discarding a subsequent edit.
func (v *View) submit() {
	if v.busy {
		return
	}
	if v.dialog.action == svgFile && v.session.Score.Hidden != "" {
		v.dialog.message = v.session.Score.Hidden
		return
	}
	path, err := v.dialog.filename()
	if err != nil {
		v.dialog.lastPath = v.dialog.path.Text()
		v.dialog.message = err.Error()
		return
	}
	if v.dialog.action == loadSample {
		before, err := v.session.Editor.Selected(v.dialog.target)
		if err != nil {
			v.dialog.message = err.Error()
			return
		}
		if err := v.session.Editor.LoadSample(v.dialog.target, path); err != nil {
			v.dialog.message = err.Error()
			return
		}
		v.session.ReloadSample()
		v.hearChange(before)
		v.dialog = nil
		v.invalidate()
		return
	}
	v.startFile(v.dialog.action, path, v.session.Editor.Pattern(), nil, v.dialog.replace)
}

func (v *View) startFile(action fileAction, path string, p document.Pattern, last *document.Pattern, replace *storage.Target) {
	if v.busy || v.CloseApproved {
		return
	}
	result := fileResult{action: action, path: path, p: p}
	if result.action != openFile {
		v.dialog = nil
	} else {
		v.dialog.message = "Opening pattern…"
	}
	kit := v.session.Kit
	job := app.FileJob{LocalDir: v.session.LocalDir, Source: v.session.Path, Path: path, Pattern: result.p, Kit: kit, Check: last, Replace: replace}
	if action == wavFile {
		job.Progress = func(n int) { v.percent.Store(int32(n)); v.invalidate() }
	}
	v.runJob(result, func(result *fileResult) {
		if result.action == openFile {
			result.p, result.err = storage.Load(path, kit)
		} else {
			result.summary, result.err = job.Run()
			if errors.Is(result.err, os.ErrExist) {
				// Keep the version behind the question, even if a different
				// file arrives before the window handles the reply.
				target, err := storage.Replacement(path)
				if err != nil {
					result.err = err
				} else {
					result.replace = target
				}
			}
		}
	})
}

// Each worker has one result slot, including on an unexpected early exit.
// The window can always stop waiting and let the drummer retry.
func (v *View) runJob(result fileResult, run func(*fileResult)) {
	v.busy = true
	v.working = result.action
	v.percent.Store(0)
	go func() {
		complete := false
		defer func() {
			if cause := recover(); cause != nil {
				result.err = fmt.Errorf("file operation failed unexpectedly (%v)", cause)
			} else if !complete {
				result.err = errors.New("the file operation ended before it finished. Try again")
			}
			v.jobs <- result
			v.invalidate()
		}()
		run(&result)
		complete = true
	}()
}

func (v *View) finishJob(gtx layout.Context) {
	select {
	case r := <-v.jobs:
		v.busy = false
		if r.err != nil {
			// A close request may still be in Gio or AppKit's queue
			// on the frame that brings the failure. Show it first.
			v.takeClose(gtx)
			v.closePending = false
		}
		if r.action == shelfChange {
			v.finishShelf(r, gtx)
			return
		}
		if r.action == wavFile {
			v.session.RefreshSamples()
		}
		if r.err != nil {
			v.dialog = newDialog(r.action, r.path)
			v.openAfterSave = ""
			v.dialog.message = storage.Display(r.err.Error())
			v.alerts.post(r.action.topic(), failure, v.dialog.message)
			if r.replace != nil {
				v.dialog.message = "Name taken. Choose a different name or click Replace."
				v.dialog.replace = r.replace
			}
			return
		}
		if r.action == openFile {
			v.dialog = nil
			if storage.Reserved(v.session.LocalDir, r.path) {
				v.session.Restore(r.p, false)
			} else {
				v.session.Open(r.p, r.path)
			}
			v.inspector, v.page = 0, 0
			v.number = nil
			v.edit = editGesture{}
			v.drag, v.released = nil, nil
			v.order.cancel()
			v.list.Position = layout.Position{}
			v.scroll = nil
			clear(v.rows)
			clear(v.controls)
			clear(v.sliders)
			delete(v.alerts, "Action")
			gtx.Execute(key.FocusCmd{})
			return
		}
		if r.action == saveFile {
			v.session.Saved(r.p, r.path)
		}
		level := information
		if r.action == saveFile {
			for _, row := range r.p.Tracks {
				if row.Error != "" {
					level = caution
					break
				}
			}
		}
		v.alerts.post(r.action.topic(), level, r.summary+"   ·   "+filepath.Base(r.path))
	default:
	}
}

// Evaluate a delayed Open or Quit only after this frame's edits have
// landed. A draft or another edit must keep the window open.
func (v *View) afterFile() {
	if v.busy || v.dialog != nil || v.chooser != nil || v.confirmClose || v.CloseApproved {
		return
	}
	if v.closePending {
		v.closePending = false
		v.openAfterSave = ""
		v.CloseApproved = v.RequestClose()
	} else if path := v.openAfterSave; path != "" {
		v.openAfterSave = ""
		if !v.session.Dirty() {
			v.dialog = newDialog(openFile, path)
			v.submit()
		} else {
			v.alerts.post("Action", caution, v.alerts.text("Action")+". Finish editing before opening another pattern.")
		}
	}
}

// Close lets a started write finish before the process exits.
func (v *View) Close() error {
	if v.lab != nil {
		v.lab.audio.Close()
		return v.lab.work.Wait()
	}
	var err error
	if v.busy {
		r := <-v.jobs
		v.busy = false
		err = r.err
		if err == nil && r.action == saveFile {
			v.session.Saved(r.p, r.path)
		}
	}
	if v.home != nil {
		err = errors.Join(err, v.home.Close(v.session, v.CloseApproved))
		v.home = nil
	}
	return err
}
