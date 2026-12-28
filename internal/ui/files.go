package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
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
)

func (a fileAction) ext() string {
	return [...]string{".json", ".json", ".wav", ".mid", ".svg"}[a]
}

type dialog struct {
	action   fileAction
	path     widget.Editor
	lastPath string
	message  string
	focus    bool
}

type fileResult struct {
	action  fileAction
	path    string
	p       document.Pattern
	summary string
	err     error
}

func (v *View) ask(a fileAction) {
	if v.busy || v.dialog != nil {
		return
	}
	home, _ := os.UserHomeDir()
	dir, stem := home, "pattern"
	if a == svgFile {
		stem = "overview"
	}
	if v.session.Path != "" {
		dir, stem = filepath.Dir(v.session.Path), storage.Stem(v.session.Path)
		if a == saveFile {
			stem += " copy"
		}
	}
	path := filepath.Join(dir, stem+a.ext())
	if a == openFile {
		path = dir + string(filepath.Separator)
	}
	v.dialog = newDialog(a, path)
}

func newDialog(a fileAction, path string) *dialog {
	d := &dialog{action: a, focus: true, lastPath: path}
	d.path.SingleLine = true
	d.path.Submit = true
	d.path.SetText(path)
	end := utf8.RuneCountInString(path)
	d.path.SetCaret(end, end)
	return d
}

func (c canvas) fileDialog(height int) {
	d := c.dialog
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(rgb(0x020304), 184))
	b := box{(c.width - 592) / 2, (height - 222) / 2, 592, 222}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	title, okLabel := "Export", "Export"
	detail := fmt.Sprintf("%s beats of the current mix. Use a new file name.", c.session.Editor.Pattern().ExportSpan())
	warn := false
	switch d.action {
	case openFile:
		title, okLabel = "Open pattern", "Open"
		detail = "Choose a Syzygy or Syzygo JSON pattern using the built-in kit."
		if c.session.Dirty() {
			warn = true
			detail = "Opening a pattern discards the current unsaved changes."
			okLabel = "Discard and open"
		}
	case saveFile:
		title, okLabel = "Save a copy", "Save"
		detail = "Use a new name. Only playable notes are saved."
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
				d.path.SetText(path)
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
	c.text(box{x, y, 300, 40}, title, 20, font.Bold, white, layout.W)
	col := grey
	if warn {
		col = warning
	}
	c.label(box{x, y + 41, 540, 27}, detail, 14, col)
	if d.focus {
		c.gtx.Execute(key.FocusCmd{Tag: &d.path})
		d.focus = false
	}
	submit := false
	for {
		ev, ok := d.path.Update(c.gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submit = !warn
		}
	}
	// SetText also emits ChangeEvent when restoring a failed path. Preserve
	// its explanation until the user actually changes that path.
	if current := d.path.Text(); current != d.lastPath {
		d.lastPath = current
		d.message = ""
	}
	c.editBox(box{x, y + 75, 544, 34}, &d.path, "File path", d.message != "")
	if d.message != "" {
		c.label(box{x, y + 115, 544, 26}, d.message, 13, warning)
	} else {
		c.label(box{x, y + 115, 544, 26}, "Enter or paste a path ending in "+d.action.ext(), 13, grey)
	}

	cancel := c.chip(box{x + 271, y + 154, 104, 34}, "file.cancel", "Cancel", "Cancel", false, mint)
	for {
		e, ok := c.gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if k, ok := e.(key.Event); ok && k.State == key.Press {
			cancel = true
		}
	}
	if c.chip(box{x + 385, y + 154, 159, 34}, "file.submit", okLabel, okLabel, true, mint) {
		submit = true
	}
	if c.busy {
		return
	}
	if cancel {
		c.dialog = nil
		c.closePending = false
		c.gtx.Execute(key.FocusCmd{})
		c.gtx.Execute(op.InvalidateCmd{})
	} else if submit {
		c.submit()
		c.gtx.Execute(op.InvalidateCmd{})
	}
}

func (d *dialog) filename() (string, error) {
	path := d.path.Text()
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
	v.busy = true
	result := fileResult{action: v.dialog.action, path: path, p: v.session.Editor.Pattern()}
	if result.action != openFile {
		v.dialog = nil
	} else {
		v.dialog.message = "Opening pattern…"
	}
	kit := v.session.Kit
	source := v.session.Path
	go func() {
		if result.action == openFile {
			result.p, result.err = storage.Load(path, kit)
		} else {
			result.summary, result.err = app.WriteFrom(source, path, result.p, kit)
		}
		v.jobs <- result
		v.invalidate()
	}()
}

func (v *View) finishJob(gtx layout.Context) {
	select {
	case r := <-v.jobs:
		v.busy = false
		if r.err != nil {
			v.closePending = false
			v.dialog = newDialog(r.action, r.path)
			v.dialog.message = r.err.Error()
			if errors.Is(r.err, os.ErrExist) {
				v.dialog.message = "This name is taken. Give the new file a different name."
			}
			return
		}
		if v.closePending {
			defer func() { v.closePending = false; v.CloseApproved = v.RequestClose() }()
		}
		if r.action == openFile {
			v.dialog = nil
			v.session.Open(r.p, r.path)
			v.inspector, v.page = 0, 0
			v.tempo = nil
			v.list.Position = layout.Position{}
			clear(v.rows)
			clear(v.controls)
			clear(v.sliders)
			v.notice = ""
			gtx.Execute(key.FocusCmd{})
			return
		}
		if r.action == saveFile {
			v.session.Saved(r.p, r.path)
		}
		v.notice = r.summary + "   ·   " + storage.Display(filepath.Base(r.path))
		v.noticeUntil = gtx.Now.Add(30 * time.Second)
	default:
	}
}

// Close lets a started write finish before the process exits.
func (v *View) Close() error {
	if v.busy {
		return (<-v.jobs).err
	}
	return nil
}
