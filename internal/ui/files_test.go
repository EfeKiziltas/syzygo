package ui

import (
	"bytes"
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) finishFile(t *testing.T) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for w.busy {
		select {
		case <-w.wake:
			w.frame()
		case <-timeout:
			t.Fatal("file operation failed to notify the window")
		}
	}
	w.frame()
}

func TestSaveEditOpen(t *testing.T) {
	w := window(t, 1200, 820)
	file := filepath.Join(t.TempDir(), "Ride test.json")
	w.click(279, 203, pointer.ButtonPrimary)
	w.click(990, 24, pointer.ButtonPrimary)
	if w.dialog == nil || w.dialog.action != saveFile {
		t.Fatal("Save a copy did not open")
	}
	w.dialog.path.SetText(file)
	w.frame()
	w.click(854, 490, pointer.ButtonPrimary)
	w.finishFile(t)
	if w.session.Dirty() || !w.session.Editor.CanUndo() || w.session.Title() != "Ride test" {
		t.Fatal("save lost the path or history", w.session.Title())
	}
	saved, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	w.session.Editor.Undo()
	w.ask(saveFile)
	w.dialog.path.SetText(file)
	w.submit()
	w.finishFile(t)
	if w.dialog == nil || !strings.Contains(w.dialog.message, "taken") || !w.session.Dirty() {
		t.Fatal("collision was not explained, or cleared the edited state")
	}
	if after, err := os.ReadFile(file); err != nil || !bytes.Equal(saved, after) {
		t.Fatal("overwrote the prior pattern")
	}
	w.shortcut(key.NameEscape, 0)
	w.ask(openFile)
	w.dialog.path.SetText(file)
	w.frame()
	w.frame()
	w.shortcut(key.NameReturn, 0)
	if w.dialog == nil || w.busy {
		t.Fatal("Return discarded changes without confirmation")
	}
	w.click(279, 203, pointer.ButtonPrimary)
	if !w.session.Dirty() {
		t.Fatal("click leaked through dialog")
	}
	w.click(848, 491, pointer.ButtonPrimary)
	w.finishFile(t)
	if w.dialog != nil || w.session.Dirty() || w.session.Editor.CanUndo() || w.session.Editor.Pattern().Tracks[0].Cell != "g.x.x.." {
		t.Fatal("reopen failed or kept the previous history")
	}
}

func TestPendingSaveAndQuit(t *testing.T) {
	w := window(t, 1200, 820)
	file := filepath.Join(t.TempDir(), "One.json")
	w.session.Editor.EditTrack(4, func(t *document.Track) { t.Type("Xxx"); t.Type("Xxx?") })
	w.ask(saveFile)
	w.dialog.path.SetText(file)
	w.submit()
	w.session.Editor.EditTrack(3, func(t *document.Track) { t.Muted = true })
	if w.RequestClose() {
		t.Fatal("closed before outstanding write")
	}
	w.finishFile(t)
	p, err := storage.Load(file, w.session.Kit)
	if err != nil {
		t.Fatal(err)
	}
	if p.Tracks[3].Cell != "Xxx" || p.Tracks[2].Muted || p.Tracks[3].Error != "" {
		t.Fatal("file was not a playable snapshot from submission")
	}
	if !w.confirmClose || w.CloseApproved || !w.session.Dirty() || w.session.Editor.Pattern().Tracks[3].Draft != "Xxx?" {
		t.Fatal("quit did not see later changes")
	}
	w.shortcut(key.NameEscape, 0)
	if w.confirmClose || w.CloseApproved {
		t.Fatal("cancel lost work")
	}
	if w.RequestClose() {
		t.Fatal("edited file should prompt again")
	}
	w.frame()
	w.controls["quit.discard"].Click()
	w.frame()
	if !w.CloseApproved || !w.RequestClose() {
		t.Fatal("explicit discard did not close")
	}
}

func TestFailedOpenAndRetry(t *testing.T) {
	w := window(t, 1000, 736)
	file := filepath.Join(t.TempDir(), "Broken.json")
	if err := os.WriteFile(file, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	before := w.session.Editor
	w.ask(openFile)
	w.dialog.path.SetText(file)
	w.submit()
	w.finishFile(t)
	if w.dialog == nil || w.dialog.message == "" || w.session.Editor != before {
		t.Fatal("malformed file lost the current document or error")
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut("E", key.ModShortcut|key.ModShift)
	if w.dialog == nil || w.dialog.action != wavFile {
		t.Fatal("expected audio export")
	}
	w.dialog.path.SetText(filepath.Join(filepath.Dir(file), "beat.json"))
	w.submit()
	if w.busy || w.dialog.message == "" {
		t.Fatal("extension mismatch accepted")
	}
	w.dialog.path.SetText(filepath.Join(filepath.Dir(file), "beat.wav"))
	w.controls["file.MIDI"].Click()
	w.frame()
	if w.dialog.action != midiFile || filepath.Ext(w.dialog.path.Text()) != ".mid" {
		t.Fatal("switching file type lost the name")
	}
	dest := w.dialog.path.Text()
	w.submit()
	w.finishFile(t)
	data, err := os.ReadFile(dest)
	if err != nil || !bytes.HasPrefix(data, []byte("MThd")) {
		t.Fatal("invalid MIDI export", err)
	}
	if w.session.Path != "" || w.session.Editor != before {
		t.Fatal("export changed original file identity")
	}
}

func TestOrdinarySaveAndExplicitReplacement(t *testing.T) {
	w := window(t, 1000, 736)
	dir := t.TempDir()
	dest := filepath.Join(dir, "Song.json")
	w.ask(saveFile)
	w.dialog.path.SetText(dest)
	w.submit()
	w.finishFile(t)
	saved, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	// Reformatting is not an edit to a beat.
	if err = os.WriteFile(dest, append([]byte("\n  "), saved...), 0600); err != nil {
		t.Fatal(err)
	}
	w.session.Editor.Change(func(p *document.Pattern) { p.BPM = 121 })
	w.shortcut("S", key.ModShortcut)
	w.finishFile(t)
	p, err := storage.Load(dest, w.session.Kit)
	if err != nil || p.BPM != 121 || w.session.Dirty() || !w.session.Editor.CanUndo() {
		t.Fatal("ordinary save", err)
	}
	// A future format must survive the ordinary save.
	future := []byte(`{"version":99}`)
	if err = os.WriteFile(dest, future, 0600); err != nil {
		t.Fatal(err)
	}
	w.session.Editor.Undo()
	w.shortcut("S", key.ModShortcut)
	w.finishFile(t)
	if w.dialog == nil || !strings.Contains(w.dialog.message, "changed") || !w.session.Dirty() {
		t.Fatal("missed outside change")
	}
	if b, _ := os.ReadFile(dest); !bytes.Equal(b, future) {
		t.Fatal("damaged newer file")
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut("S", key.ModShortcut|key.ModShift)
	if w.dialog == nil || w.dialog.action != saveFile {
		t.Fatal("Save As")
	}
	w.dialog.path.SetText(dest)
	w.submit()
	w.finishFile(t)
	w.shortcut(key.NameReturn, 0)
	if w.dialog == nil || w.busy || w.dialog.replace == nil || w.dialog.original != dest {
		t.Fatal("implicit Replace")
	}
	w.activate(t, "file.submit")
	w.finishFile(t)
	if p, err = storage.Load(dest, w.session.Kit); err != nil || p.BPM != 100 || w.session.Dirty() {
		t.Fatal("explicit Replace failed", err)
	}
	if err = os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	w.session.Editor.Redo()
	w.shortcut("S", key.ModShortcut)
	w.finishFile(t)
	if p, err = storage.Load(dest, w.session.Kit); err != nil || p.BPM != 121 {
		t.Fatal("could not recreate a missing file", err)
	}
}

func TestDelayedReplaceCannotSaveADifferentPath(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	dir := t.TempDir()
	path := filepath.Join(dir, "Original.json")
	copyPath := filepath.Join(dir, "Copy.json")
	original := []byte("keep this")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	w.ask(saveFile)
	w.dialog.path.SetText(path)
	w.submit()
	w.finishFile(t)
	replace := w.accessItem(t, "button", "Replace")
	field := w.accessItem(t, "editor", "File path")
	w.QueueAccess(AccessAction{ID: field.ID, Action: "set", Value: copyPath})
	w.assisted(replace.ID, "press", "")
	if w.busy || w.dialog == nil || w.dialog.replace != nil || w.session.Path != "" {
		t.Fatal("delayed Replace applied to a different file")
	}
	if _, err := os.Stat(copyPath); !os.IsNotExist(err) {
		t.Fatal("copy was created before confirmation", err)
	}
	w.assisted(w.accessItem(t, "button", "Save").ID, "press", "")
	w.finishFile(t)
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, original) || w.session.Path != copyPath {
		t.Fatal("wrong file after Save", string(b), err, w.session.Path)
	}
}

func TestUndoCorrectionDuringPlayback(t *testing.T) {
	w := window(t, 1000, 736)
	s := w.session
	s.Attach(new(app.Library))
	s.Path = filepath.Join(t.TempDir(), "Groove.json")
	if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	w.activate(t, "play")
	w.activate(t, "1/sound")
	e := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: e})
	w.frame()
	out := make([]float32, 256)
	check := func(text, part string) {
		t.Helper()
		s.Player.Render(out)
		live := s.Player.State()
		row := s.Editor.Pattern().Tracks[0]
		if !live.Playing || string(live.Plan.Parts[0].Cell) != part || string(row.Cell) != part ||
			e.Text() != text || row.Notation() != text {
			t.Fatal("wanted", text, "playing", part, "got", e.Text(), row.Cell, live.Playing)
		}
	}
	w.typeText(t, e, "x.g")
	w.typeText(t, e, "x?g")
	check("x?g", "x.g")
	w.typeText(t, e, "g")
	check("g", "g")
	// Field Undo restores only the text. An invalid draft still
	// plays the latest valid correction, as in Syzygy.
	w.shortcut("Z", key.ModShortcut)
	check("x?g", "g")
	w.shortcut("S", key.ModShortcut)
	w.finishFile(t)
	p, err := storage.Load(s.Path, s.Kit)
	if err != nil || p.Tracks[0].Cell != "g" || !s.Dirty() {
		t.Fatal("Save should write the last playable part and leave the draft open", err)
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	check("g", "g")
	if s.Dirty() {
		t.Fatal("Redo should match the saved notes")
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut("Z", key.ModShortcut)
	s.Player.Render(out)
	if p := s.Player.State(); !p.Playing || p.Plan.Parts[0].Cell != "X.x.x.." {
		t.Fatal("Undo outside the field should restore the original part")
	}
}

func TestDraftSaveAndOpen(t *testing.T) {
	w := window(t, 1200, 820)
	dir := t.TempDir()
	first := filepath.Join(dir, "first.json")
	second := filepath.Join(dir, "second.json")
	for _, name := range []string{second, first} {
		w.ask(saveFile)
		w.dialog.path.SetText(name)
		w.submit()
		w.finishFile(t)
	}
	w.session.Editor.EditTrack(2, func(row *document.Track) { row.Type("gX"); row.Type("gX?") })
	w.ask(openFile)
	w.dialog.path.SetText(second)
	w.frame()
	w.activate(t, "file.saveFirst")
	w.finishFile(t)
	if w.session.Path != first || !w.session.Dirty() || !strings.Contains(w.alerts.text("Action"), "track 2") || w.session.Editor.Pattern().Tracks[1].Draft != "gX?" {
		t.Fatal("opened over draft", w.alerts.text("Action"))
	}
	p, err := storage.Load(first, w.session.Kit)
	if err != nil || p.Tracks[1].Cell != "gX" {
		t.Fatal("missed playable change", err)
	}
	w.session.Editor.EditTrack(2, func(row *document.Track) { row.Type("gX") })
	if w.session.Dirty() {
		t.Fatal("correcting to saved notes should clear edited mark")
	}
	w.session.Editor.Change(func(p *document.Pattern) { p.BPM = 84 })
	w.ask(openFile)
	w.dialog.path.SetText(second)
	w.frame()
	w.activate(t, "file.saveFirst")
	w.finishFile(t)
	if w.session.Path != second || w.session.Editor.Pattern().BPM != 100 || w.session.Editor.CanUndo() {
		t.Fatal("did not switch to selected file")
	}
	if p, err := storage.Load(first, w.session.Kit); err != nil || p.BPM != 84 {
		t.Fatal("missing save", err)
	}
}

func TestWorkerExitKeepsWindowUsable(t *testing.T) {
	for _, fail := range []func(*fileResult){
		func(*fileResult) { runtime.Goexit() },
		func(*fileResult) { panic("test writer failure") },
	} {
		w := window(t, 1000, 736)
		w.session.Attach(new(app.Library))
		w.activate(t, "play")
		w.session.Player.Render(make([]float32, 32))
		file := filepath.Join(t.TempDir(), "song.mid")
		w.runJob(fileResult{action: midiFile, path: file}, fail)
		if w.RequestClose() {
			t.Fatal("closed before worker returned")
		}
		w.finishFile(t)
		if w.CloseApproved || w.closePending || w.dialog == nil || w.dialog.message == "" || w.busy || !w.session.Player.State().Playing {
			t.Fatal("failed worker left stale state")
		}
		w.Output(errors.New("device changed"))
		w.frame()
		if w.dialog == nil || w.dialog.message == "" {
			t.Fatal("device error hid write failure")
		}
		w.Output(nil)
		w.submit()
		w.finishFile(t)
		if _, err := os.Stat(file); err != nil || w.dialog != nil || w.CloseApproved {
			t.Fatal("second attempt", err)
		}
	}
}

func TestEditInExportCompletionFrame(t *testing.T) {
	w := window(t, 1000, 736)
	w.session.Attach(new(app.Library))
	w.activate(t, "play")
	w.session.Player.Render(make([]float32, 256))
	file := filepath.Join(t.TempDir(), "beat.wav")
	initial := w.session.Editor.Pattern()
	started, release := make(chan struct{}), make(chan struct{})
	w.runJob(fileResult{action: wavFile, p: initial, path: file}, func(r *fileResult) {
		close(started)
		<-release
		r.summary = "Exported"
	})
	<-started
	w.ask(midiFile)
	w.frame()
	if !w.busy || w.dialog != nil {
		t.Fatal("overlapping operation")
	}
	w.controls["1/step1"].Click()
	w.frame()
	w.session.Player.Render(make([]float32, 256))
	if !w.session.Player.State().Playing || w.session.Editor.Pattern().Equal(initial) {
		t.Fatal("editing blocked")
	}
	w.session.Editor.Undo()
	if w.RequestClose() {
		t.Fatal("quit did not wait for export")
	}
	close(release)
	select {
	case result := <-w.jobs:
		if !result.p.Equal(initial) {
			t.Fatal("mutated snapshot")
		}
		w.jobs <- result
	case <-time.After(4 * time.Second):
		t.Fatal("missing result")
	}
	w.controls["1/step0"].Click()
	w.frame()
	if !w.confirmClose || w.CloseApproved || !w.session.Dirty() {
		t.Fatal("missed edit on final frame")
	}
}

func TestExportRefreshesWorkingSample(t *testing.T) {
	w := window(t, 1000, 736)
	w.session.Attach(new(app.Library))
	// Open the starter before choosing the recording. Keep synthesis of
	// the four factory sounds out of the wait for the missing-file reply,
	// especially on a race-instrumented Mac.
	w.frame()
	dir := t.TempDir()
	file := filepath.Join(dir, "own.wav")
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.File = file; t.Solo = true })
	w.frame()
	w.finishSamples(t)
	if w.alerts.text("Samples") == "" {
		t.Fatal("expected missing WAV warning")
	}
	row := w.session.Editor.Pattern().Tracks[0]
	w.session.Listen(row)
	w.frame()
	var fallback [256]float32
	w.session.Player.Render(fallback[:])
	if fallback == [256]float32{} {
		t.Fatal("missing WAV did not fall back to the kit sound")
	}
	// Let the ride finish before comparing the first two recovered frames.
	w.session.Stop()
	w.finishTail(t)
	w.alerts.post("Recovery", failure, "independent")
	src := []byte("RIFF\x28\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x80\xbb\x00\x00\x01\x00\x08\x00data\x04\x00\x00\x00\xC0\x80\x80\x80")
	if err := os.WriteFile(file, src, 0600); err != nil {
		t.Fatal(err)
	}
	w.ask(wavFile)
	dst := filepath.Join(dir, "out.wav")
	w.dialog.path.SetText(dst)
	w.submit()
	w.finishFile(t)
	w.finishSamples(t)
	if w.alerts.text("Samples") != "" || w.alerts.text("Recovery") == "" || w.percent.Load() != 100 {
		t.Fatal("stale notice or progress", w.alerts, w.percent.Load())
	}
	var buf [32]float32
	row = w.session.Editor.Pattern().Tracks[0]
	w.session.Listen(row)
	w.frame()
	for _, action := range []string{"Listen", "Play"} {
		if action == "Play" {
			w.activate(t, "play")
			w.finishSamples(t)
		}
		w.session.Player.Render(buf[:])
		if buf[0] != .25*row.Gain() || buf[1] != 0 {
			t.Fatal("wrong first sound after recovery", action, buf)
		}
	}
}

func TestFileFieldOnOpeningFrame(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct {
		name   string
		key    key.Name
		mod    key.Modifiers
		action fileAction
	}{
		{"open", "O", 0, openFile},
		{"save", "S", 0, saveFile},
		{"save as", "S", key.ModShift, saveFile},
		{"MIDI", "E", 0, midiFile},
		{"WAV", "E", key.ModShift, wavFile},
		{"SVG", "E", key.ModAlt, svgFile},
		{"first save button", "", 0, saveFile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.frame()
			if tc.key == "" {
				w.controls["save"].Click()
			} else {
				w.queueShortcut(tc.key, key.ModShortcut|tc.mod)
			}
			// This can still carry the selection from the previous frame.
			w.router.Queue(key.EditEvent{Text: "T"}, key.SelectionEvent{Start: 1, End: 1})
			w.frame()
			d := w.dialog
			if d == nil || d.action != tc.action {
				t.Fatal("wrong dialog")
			}
			w.accessItem(t, "editor", "File path")
			if !w.router.Source().Focused(&d.path) {
				t.Error("file path did not receive focus in the opening frame")
			}
			start, n := d.path.Text(), d.path.Len()
			suffix := tc.action.ext()
			if tc.action == openFile {
				suffix = string(filepath.Separator)
			}
			if !strings.HasSuffix(start, suffix+"T") {
				t.Fatal("misplaced first letter", start)
			}
			w.router.Queue(key.EditEvent{Range: key.Range{Start: n, End: n}, Text: "r"})
			w.frame()
			if d.path.Text() != start+"r" {
				t.Fatal("lost the next letter")
			}
			w.shortcut(key.NameEscape, 0)
			if w.dialog != nil || w.busy || w.session.Dirty() {
				t.Fatal("Escape should cancel without edits or file access")
			}
		})
	}
}

func TestReaderPathBeforeOpen(t *testing.T) {
	for _, when := range []string{"cancel immediately", "cancel after typing"} {
		t.Run(when, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.saveStarter(t)
			w.focusButton(t, "play")
			button := w.accessItem(t, "button", "Open pattern")
			w.QueueAccess(AccessAction{ID: button.ID, Action: "press"})
			w.router.Queue(key.EditEvent{Text: "Drum"}, key.SelectionEvent{Start: 4, End: 4})
			if when == "cancel immediately" {
				w.queueShortcut(key.NameEscape, 0)
			}
			for range 3 {
				w.frame()
				if when == "cancel immediately" && w.dialog != nil {
					t.Fatal("opened an already cancelled dialog")
				}
			}
			if when == "cancel after typing" {
				path := w.accessItem(t, "editor", "File path")
				if !path.Focused || path.Value != filepath.Join(filepath.Dir(w.session.Path), "Drum") {
					t.Fatal("lost the first letters", path)
				}
				w.shortcut(key.NameEscape, 0)
			}
			w.wantFocus(t, "open")
			if w.dialog != nil || w.busy || w.session.WantPlay || w.session.Dirty() {
				t.Fatal("Cancel must leave the session unchanged")
			}
		})
	}
}

func TestTypeAcrossOpen(t *testing.T) {
	for _, via := range []string{"click", "shortcut", "reader", "native request"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1200, 820)
			dir := filepath.Join(t.TempDir(), "Été 🥁")
			w.session.Path = filepath.Join(dir, "Starter.json")
			w.NativePanels(via == "native request")
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			open := w.accessItem(t, "button", "Open pattern")
			// Type a ghost before opening the dialog and a name afterwards.
			// The desktop hasn't yet seen the change of field.
			w.router.Queue(key.EditEvent{Range: w.router.EditorState().Selection.Range, Text: "g"},
				key.SelectionEvent{Start: 1, End: 1})
			switch via {
			case "click":
				mid := open.Bounds.Min.Add(open.Bounds.Max).Div(2)
				w.queueClick(mid.X, mid.Y, pointer.ButtonPrimary, 0)
			case "reader":
				w.QueueAccess(AccessAction{ID: open.ID, Action: "press"})
				w.frame()
			default:
				w.queueShortcut("O", key.ModShortcut)
			}
			w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "Drum"},
				key.SelectionEvent{Start: 5, End: 5})
			w.frame()
			w.frame()
			if got := w.session.Editor.Pattern().Tracks[0].Notation(); got != "g" {
				t.Fatal("notation after Open", got)
			}
			if via == "native request" {
				p, ok := w.TakePanel()
				if !ok || !p.Open || p.Folder != dir || p.Filename != "" {
					t.Fatal("wrong sheet", p)
				}
				w.AnswerPanel(p.ID, "", nil)
			} else {
				f := w.accessItem(t, "editor", "File path")
				n := w.dialog.path.Len()
				if !f.Focused || f.Value != filepath.Join(dir, "Drum") || f.Selection != (TextRange{n, n}) {
					t.Fatal("wrong path or selection", f.Value, f.Selection)
				}
				w.shortcut("Z", key.ModShortcut)
				if w.dialog.path.Text() != dir+string(filepath.Separator) {
					t.Fatal("Undo did not restore the folder")
				}
				w.shortcut(key.NameEscape, 0)
			}
			if w.dialog != nil || w.busy || w.session.Editor.Pattern().Tracks[0].Notation() != "g" {
				t.Fatal("Cancel changed the pattern or started a file operation")
			}
		})
	}
}

// A number can gain and lose focus between redraws. The filename
// must not contribute any digits to the edit.
func TestOpenNumberThenSave(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, via := range []string{"click", "Return", "Space", "reader", "immediate reader"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.frame()
			tempo := w.accessItem(t, "slider", "Master tempo")
			switch via {
			case "click":
				mid := tempo.Bounds.Min.Add(tempo.Bounds.Max).Div(2)
				w.queueClick(mid.X, mid.Y, pointer.ButtonPrimary, 0)
			case "reader", "immediate reader":
				w.QueueAccess(AccessAction{ID: tempo.ID, Action: "press"})
				if via == "reader" {
					w.frame()
				}
			case "Return":
				w.focusButton(t, "tempo")
				w.queueShortcut(key.NameReturn, 0)
			case "Space":
				w.focusButton(t, "tempo")
				w.queueShortcut(key.NameSpace, 0)
			}
			w.router.Queue(key.EditEvent{Text: "97"}, key.SelectionEvent{Start: 2, End: 2})
			w.queueShortcut("S", key.ModShortcut)
			w.router.Queue(key.EditEvent{Range: key.Range{Start: 2, End: 2}, Text: "kit4"},
				key.SelectionEvent{Start: 6, End: 6})
			if via == "immediate reader" {
				for range 3 {
					w.frame()
				}
			}
			w.frame()
			f := w.accessItem(t, "editor", "File path")
			if !f.Focused || !strings.HasSuffix(f.Value, ".jsonkit4") || w.session.Editor.Pattern().BPM != 97 {
				t.Fatal("lost tempo or filename", w.session.Editor.Pattern().BPM, f.Value, f.Focused)
			}
			w.shortcut(key.NameEscape, 0)
			w.wantFocus(t, "tempo")
			w.shortcut("Z", key.ModShortcut)
			if w.session.Editor.Pattern().BPM != 100 || w.session.Dirty() || w.session.WantPlay {
				t.Fatal("Cancel and Undo should restore the original tempo in silence")
			}
		})
	}
}

func TestOpenAfterReaderSelection(t *testing.T) {
	for _, via := range []string{
		"path", "native request", "overview release", "early Cancel",
		"replacement during Open", "redraw before Open",
	} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			late := via == "replacement during Open" || via == "redraw before Open"
			w.NativePanels(via == "native request" || via == "overview release" || late)
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			f := field()
			if via == "overview release" {
				w.assisted(f.ID, "focus", "")
				w.shortcut("A", key.ModShortcut)
			}
			span := TextRange{2, 3}
			selectStep := AccessAction{ID: f.ID, Action: "select", Before: f.Value, Selection: span}
			if late {
				w.readerText(selectStep)
				w.typeBeforeRedraw()("g")
			} else {
				w.QueueAccess(selectStep)
				w.insertRune('g')
			}
			if via == "redraw before Open" {
				w.frame()
			}
			if via == "overview release" {
				// AppKit can consume the press in its text interpreter.
				w.router.Queue(key.Event{Name: "E", Modifiers: key.ModShortcut | key.ModAlt, State: key.Release})
			} else {
				w.queueShortcut("O", key.ModShortcut)
			}
			w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "kit4"},
				key.SelectionEvent{Start: 5, End: 5})
			if via == "early Cancel" {
				w.queueShortcut(key.NameEscape, 0)
			}
			if late {
				// The sheet is opening. Neither the filename nor a
				// replacement from the old field can change this part.
				w.readerText(AccessAction{ID: f.ID, Action: "set", Value: "x"})
			}
			for range 5 {
				w.frame()
			}
			dir := filepath.Dir(w.session.Path)
			switch via {
			case "overview release":
				p, ok := w.TakePanel()
				if !ok || p.Extension != "svg" || p.Folder != dir {
					t.Fatal("wrong overview sheet", p)
				}
				w.AnswerPanel(p.ID, "", nil)
			case "native request", "replacement during Open", "redraw before Open":
				p, ok := w.TakePanel()
				if !ok || !p.Open || p.Folder != dir || p.Filename != "" {
					t.Fatal("wrong sheet", p)
				}
				w.AnswerPanel(p.ID, "", nil)
			case "path":
				path := w.accessItem(t, "editor", "File path")
				if !path.Focused || path.Value != filepath.Join(dir, "kit4") {
					t.Fatal("wrong filename", path.Value)
				}
				w.shortcut(key.NameEscape, 0)
			}
			w.frame()
			if w.dialog != nil || w.busy || w.session.WantPlay {
				t.Fatal("Cancel left a dialog open or started work")
			}
			if got := field(); !got.Focused || got.Value != "X.g.x.." || got.Selection != (TextRange{3, 3}) {
				t.Fatal("expected only the ghost after Cancel", got)
			}
			w.shortcut("Z", key.ModShortcut)
			if got := field(); got.Value != f.Value || got.Selection != span || w.session.Dirty() {
				t.Fatal("Undo did not select the original x", got)
			}
		})
	}
}

// Hold the completion for several redraws so even a fast local write
// exercises the wait for Save. The caller returns it to w.jobs.
func (w *testWindow) holdSave(t *testing.T) fileResult {
	t.Helper()
	if !w.busy || w.working != saveFile {
		t.Fatal("expected a pending Save")
	}
	select {
	case result := <-w.jobs:
		return result
	case <-time.After(5 * time.Second):
		t.Fatal("Save never finished")
		return fileResult{}
	}
}

func TestSaveAndOpenWithReader(t *testing.T) {
	for _, step := range []struct{ commands, interrupt, saved, live string }{
		{"S", "", "g", "g"},
		{"ZS", "", "X.x.x..", "X.x.x.."},
		{"SZ", "", "g", "X.x.x.."},
		{"SZ", "change output", "g", "X.x.x.."},
		{"SZ", "quit", "g", "X.x.x.."},
		{"SZ", "select first", "X.g.x..", "X.x.x.."},
	} {
		t.Run(strings.TrimSpace(step.commands+" "+step.interrupt), func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.NativePanels(true)
			w.activate(t, "1/sound")
			line := w.accessItem(t, "editor", "Track 1 notation")
			if step.interrupt == "select first" {
				w.readerText(AccessAction{ID: line.ID, Action: "select", Before: line.Value, Selection: TextRange{2, 3}})
			} else {
				w.assisted(line.ID, "focus", "")
				w.shortcut("A", key.ModShortcut)
			}
			w.typeBeforeRedraw()("g")
			for _, name := range step.commands {
				w.queueShortcut(key.Name(string(name)), key.ModShortcut)
			}
			w.queueShortcut("O", key.ModShortcut)
			if step.interrupt == "select first" {
				w.frame() // Deliver the reader selection.
			} else {
				w.readerText(AccessAction{ID: line.ID, Action: "set", Value: "x"})
			}
			w.frame()
			result := w.holdSave(t)
			switch step.interrupt {
			case "change output":
				w.Output(nil)
			case "quit":
				w.WindowClose()
			}
			for range 4 {
				w.frame()
			}
			if w.dialog != nil || w.CloseApproved {
				t.Fatal("Open or Quit overtook Save")
			}
			w.jobs <- result
			for range 3 {
				w.frame()
			}
			panel, ok := w.TakePanel()
			if step.interrupt == "" || step.interrupt == "select first" {
				if !ok || !panel.Open {
					t.Fatal("missing Open after Save")
				}
				w.AnswerPanel(panel.ID, "", nil)
				w.frame()
				if step.interrupt == "select first" {
					f := w.accessItem(t, "editor", "Track 1 notation")
					if !f.Focused || f.Selection != (TextRange{2, 3}) {
						t.Fatal("Undo and Cancel lost the selected stroke", f)
					}
				}
			} else if ok || w.CloseApproved || w.confirmClose != (step.interrupt == "quit") {
				t.Fatal("stale Open or lost the question about unsaved changes")
			}
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			saved := disk.Tracks[0].Notation()
			live := s.Editor.Pattern().Tracks[0].Notation()
			if saved != step.saved || live != step.live || s.Dirty() != (live != saved) {
				t.Fatalf("saved %q, editing %q, dirty %t", saved, live, s.Dirty())
			}
		})
	}
}

func TestClickNotationThenOpen(t *testing.T) {
	for _, via := range []string{"step", "padding", "redraw", "native request"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1000, 736)
			dir := t.TempDir()
			w.session.Path = filepath.Join(dir, "Starter.json")
			w.NativePanels(via == "native request")
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			w.focusButton(t, "tempo")
			f := w.accessItem(t, "editor", "Track 1 notation")
			b := f.Bounds
			x := b.Min.X + f.Text.Positions[3].Caret.Min.X
			want := "X.xg.x.."
			if via == "padding" {
				x, want = b.Max.X-2, "X.x.x..g"
			}
			w.queueClick(x, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary, 0)
			w.router.Queue(key.EditEvent{Text: "g"}, key.SelectionEvent{Start: 1, End: 1})
			w.queueShortcut("O", key.ModShortcut)
			w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "k"},
				key.SelectionEvent{Start: 2, End: 2})
			at := key.Range{Start: 2, End: 2}
			if via == "redraw" {
				w.frame()
				at = w.router.EditorState().Selection.Range
			}
			w.router.Queue(key.EditEvent{Range: at, Text: "it4"},
				key.SelectionEvent{Start: at.Start + 3, End: at.Start + 3})
			if via == "native request" {
				w.queueShortcut(key.NameDeleteBackward, 0)
				w.queueShortcut(key.NameSpace, 0)
			}
			w.frame()
			if via == "native request" {
				p, ok := w.TakePanel()
				if !ok || !p.Open || p.Folder != dir {
					t.Fatal("missing Open sheet", p)
				}
				w.AnswerPanel(p.ID, "", nil)
				w.frame()
			} else {
				w.frame()
				path := w.accessItem(t, "editor", "File path")
				if !path.Focused || path.Value != filepath.Join(dir, "kit4") {
					t.Fatal("filename after the click", path.Value, path.Focused)
				}
				w.shortcut(key.NameEscape, 0)
			}
			f = w.accessItem(t, "editor", "Track 1 notation")
			if !f.Focused || f.Value != want || w.session.Editor.Pattern().Tracks[0].Notation() != want || w.session.WantPlay {
				t.Fatal("the filename reached the part or focus moved away", f.Value, f.Focused)
			}
		})
	}
}

// An existing file needs no sheet. Undo still belongs to the field, but
// it must leave the saved copy alone and trigger the closing question.
func TestSaveThenUndoAndQuit(t *testing.T) {
	for _, field := range []string{"notation", "tempo"} {
		t.Run(field, func(t *testing.T) {
			w := window(t, 1000, 736)
			s := w.session
			s.Path = filepath.Join(t.TempDir(), "Groove.json")
			before := s.Editor.Pattern()
			if _, err := app.WriteFile(s.Path, before, s.Kit); err != nil {
				t.Fatal(err)
			}
			want := before.Clone()
			switch field {
			case "notation":
				w.EnableAccess(true)
				w.activate(t, "1/sound")
				b := w.accessItem(t, "editor", "Track 1 notation").Bounds
				w.queueClick(b.Max.X-3, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary, 0)
				w.router.Queue(key.EditEvent{Text: "g"}, key.SelectionEvent{Start: 1, End: 1})
				want.Tracks[0].Type("X.x.x..g")
			case "tempo":
				w.activate(t, "tempo")
				w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "97"}, key.SelectionEvent{Start: 2, End: 2})
				want.BPM = 97
			}
			w.queueShortcut("S", key.ModShortcut)
			w.queueShortcut("Z", key.ModShortcut)
			w.shortcut("Q", key.ModShortcut)
			w.finishFile(t)
			saved, err := storage.Load(s.Path, s.Kit)
			if err != nil || !saved.Equal(want) || !s.SavePoint().Equal(want) {
				t.Fatal("Undo changed what Save wrote", err)
			}
			if !s.Editor.Pattern().Equal(before) || !s.Dirty() || !w.confirmClose || w.CloseApproved {
				t.Fatal("Quit overlooked the change after Save")
			}
		})
	}
}

// Gio can deliver a complete tap and a Save shortcut in either order
// between two frames. Only a tap before Save belongs on disk.
func TestSaveAndTap(t *testing.T) {
	for _, control := range []string{"pad", "mute", "fader", "clear"} {
		for _, saveFirst := range []bool{false, true} {
			name := "after Save"
			if !saveFirst {
				name = "before Save"
			}
			t.Run(control+" "+name, func(t *testing.T) {
				w := window(t, 1200, 820)
				s := w.session
				s.Path = filepath.Join(t.TempDir(), "Ride.json")
				if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
					t.Fatal(err)
				}
				x, buttons := 279, pointer.ButtonPrimary
				switch control {
				case "pad":
					w.activate(t, "tempo")
					w.typeText(t, &w.number.field, "97")
				case "mute":
					w.activate(t, "1/sound")
					w.router.Source().Execute(key.FocusCmd{Tag: &w.rows[1].notation})
					w.frame()
					x = 914
				case "fader":
					w.focusButton(t, "1/solo")
					x = 1043
				case "clear":
					buttons = pointer.ButtonSecondary
				}
				before := s.Editor.Pattern()
				if saveFirst {
					w.queueShortcut("S", key.ModShortcut)
				}
				w.queueClick(x, 203, buttons, 0)
				if !saveFirst {
					w.queueShortcut("S", key.ModShortcut)
				}
				w.frame()
				w.frame()
				w.finishFile(t)
				after := s.Editor.Pattern()
				if before.Equal(after) {
					t.Fatal("tap missed the control")
				}
				want := after
				if saveFirst {
					want = before
				}
				p, err := storage.Load(s.Path, s.Kit)
				if err != nil || !p.Equal(want) || !s.SavePoint().Equal(want) || s.Dirty() != saveFirst {
					t.Fatal("Save took the wrong snapshot", s.Dirty(), err)
				}
			})
		}
	}
}

func TestSaveWhileHoldingPad(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	s.Path = filepath.Join(t.TempDir(), "Ride.json")
	before := s.Editor.Pattern()
	if _, err := app.WriteFile(s.Path, before, s.Kit); err != nil {
		t.Fatal(err)
	}
	pad := func() image.Rectangle {
		return w.findLabel(t, "Track 1 step 1:").Bounds
	}
	initial := pad()
	at := layout.FPt(initial.Min.Add(initial.Max).Div(2))
	w.queueShortcut("S", key.ModShortcut)
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: at, Buttons: pointer.ButtonPrimary})
	w.frame()
	w.finishFile(t)
	if pad() != initial {
		t.Error("Save moved the pressed pad", initial, pad())
	}
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: at})
	w.frame()
	w.frame()
	if s.Editor.Pattern().Tracks[0].Cell != "g.x.x.." || !s.Dirty() || !s.SavePoint().Equal(before) {
		t.Fatal("lost the press over Save")
	}
	w.findLabel(t, "Read Action information")
}

func TestSaveErrorWhileHoldingPad(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	s.Path = filepath.Join(t.TempDir(), "Ride.json")
	future := []byte(`{"version":99}`)
	if err := os.WriteFile(s.Path, future, 0600); err != nil {
		t.Fatal(err)
	}
	w.queueShortcut("S", key.ModShortcut)
	pos := layout.FPt(image.Pt(279, 203))
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary})
	w.frame()
	w.finishFile(t)
	if w.dialog == nil || !strings.Contains(w.dialog.message, "changed") {
		t.Fatal("pressed pad hid a Save error")
	}
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos})
	w.frame()
	w.shortcut(key.NameEscape, 0)
	if b, err := os.ReadFile(s.Path); err != nil || !bytes.Equal(b, future) || s.Dirty() {
		t.Fatal("late release changed the pattern or the newer file", err)
	}
}

// Both edits and Save can arrive before a redraw. Only the first
// field belongs on disk. Undo should still work in the second.
func TestSaveBetweenFieldClicks(t *testing.T) {
	const tempo, notes, volume = "Master tempo", "Track 1 notation", "Edit Track 1 volume"
	for _, pair := range [][2]string{
		{tempo, notes}, {notes, tempo}, {tempo, volume}, {volume, tempo}, {volume, notes}, {notes, volume},
	} {
		first, second := pair[0], pair[1]
		t.Run(first+" then "+second, func(t *testing.T) {
			w := window(t, 1000, 736)
			s := w.session
			s.Path = filepath.Join(t.TempDir(), "Ride.json")
			if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
				t.Fatal(err)
			}
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			w.focusButton(t, "1/mute")
			position := w.router.EditorState().Selection.Range
			change := func(name string, want *document.Pattern) {
				t.Helper()
				role, value := "slider", "97"
				switch name {
				case notes:
					role, value = "editor", "g"
					want.Tracks[0].Type("X.x.x..g")
				case volume:
					value = "65"
					want.Tracks[0].Volume = 65
				case tempo:
					want.BPM = 97
				}
				b := w.accessItem(t, role, name).Bounds
				// Include a click within a pixel of the bottom right corner.
				pos := layout.FPt(b.Max).Sub(f32.Pt(.25, .25))
				w.router.Queue(
					pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: pos},
					pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary},
					pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos})
				end := min(position.Start, position.End) + len(value)
				w.router.Queue(key.EditEvent{Range: position, Text: value}, key.SelectionEvent{Start: end, End: end})
				position = key.Range{Start: end, End: end}
			}
			want := s.Editor.Pattern().Clone()
			change(first, &want)
			w.queueShortcut("S", key.ModShortcut)
			current := want.Clone()
			change(second, &current)
			w.frame()
			w.frame()
			w.finishFile(t)
			saved, err := storage.Load(s.Path, s.Kit)
			if err != nil || !saved.Equal(want) || !s.SavePoint().Equal(want) {
				t.Error("lost the edit before Save", err)
			}
			if !s.Editor.Pattern().Equal(current) || !s.Dirty() || !w.accessItem(t, "editor", second).Focused {
				t.Fatal("lost the second field")
			}
			w.shortcut("Z", key.ModShortcut)
			if !s.Editor.Pattern().Equal(want) || s.Dirty() {
				t.Fatal("Undo changed the first field")
			}
		})
	}
}

func TestTypeAcrossSave(t *testing.T) {
	w := window(t, 1000, 736)
	s := w.session
	s.Path = filepath.Join(t.TempDir(), "Tempo.json")
	if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	w.focusButton(t, "tempo")
	w.queueShortcut(key.NameReturn, 0)
	w.router.Queue(key.EditEvent{Text: "30"}, key.SelectionEvent{Start: 2, End: 2})
	w.queueShortcut("S", key.ModShortcut)
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 2, End: 2}, Text: "1"}, key.SelectionEvent{Start: 3, End: 3})
	w.frame()
	w.finishFile(t)
	saved, err := storage.Load(s.Path, s.Kit)
	if err != nil || saved.BPM != 30 || s.Editor.Pattern().BPM != 301 || !s.Dirty() {
		t.Fatal("want 30 on disk and 301 in the editor", saved.BPM, s.Editor.Pattern().BPM, err)
	}
	w.shortcut("Z", key.ModShortcut)
	if s.Dirty() || s.Editor.Pattern().BPM != 30 {
		t.Fatal("Undo should return to the saved tempo")
	}
}

func TestFileShortcutOrder(t *testing.T) {
	w := window(t, 1200, 820)
	w.session.Path = filepath.Join(t.TempDir(), "Starter.json")
	if _, err := app.WriteFile(w.session.Path, w.session.Editor.Pattern(), w.session.Kit); err != nil {
		t.Fatal(err)
	}
	w.activate(t, "tempo")
	w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "127"})
	w.queueShortcut("S", key.ModShortcut)
	w.shortcut("O", key.ModShortcut)
	w.finishFile(t)
	p, err := storage.Load(w.session.Path, w.session.Kit)
	if err != nil || p.BPM != 127 || w.session.Dirty() || w.dialog == nil || w.dialog.action != openFile {
		t.Fatal("Open took precedence over Save", p.BPM, err)
	}
	w.shortcut(key.NameEscape, 0)
	w.queueShortcut("S", key.ModShortcut|key.ModShift)
	w.router.Queue(key.EditEvent{Text: "Drum"})
	w.shortcut(key.NameEscape, 0)
	if w.dialog != nil || w.busy || w.session.Dirty() {
		t.Fatal("Escape did not reach Save As")
	}
}

// A button can still be waiting for Gio to read the press when
// the drummer saves, undoes the last change and opens another file.
func TestSaveAndUndoBeforeOpen(t *testing.T) {
	for _, trial := range []string{"button focused", "reader press", "after focus"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.saveStarter(t)
			w.NativePanels(true)
			w.EnableAccess(true)
			w.activate(t, "1/solo")
			if trial == "button focused" {
				w.activate(t, "1/mute")
				w.focusButton(t, "1/mute")
			} else {
				w.activate(t, "1/sound")
				w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
				mute := w.accessItem(t, "checkbox", "Track 1 mute")
				w.readerText(AccessAction{ID: mute.ID, Action: "press"})
				if trial == "after focus" {
					w.frame()
				}
			}
			w.queueShortcut("S", key.ModShortcut)
			w.queueShortcut("Z", key.ModShortcut)
			w.queueShortcut("O", key.ModShortcut)
			// The sheet owns the next keys.
			w.typeBeforeRedraw()("x")
			w.queueShortcut("Z", key.ModShortcut)
			for range 8 {
				w.frame()
			}
			w.finishFile(t)
			for range 3 {
				w.frame()
			}
			panel, ok := w.TakePanel()
			if !ok || !panel.Open {
				t.Fatal("lost Open")
			}
			w.AnswerPanel(panel.ID, "", nil)
			w.frame()
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			saved := disk.Tracks[0]
			live := s.Editor.Pattern().Tracks[0]
			if !saved.Solo || !saved.Muted || live.Muted || !live.Solo || !s.Dirty() ||
				saved.Notation() != "X.x.x.." || live.Notation() != saved.Notation() {
				t.Fatal("want Mute on disk only", saved.Notation(), saved.Muted, live.Notation(), live.Muted)
			}
		})
	}
}

func TestFileShortcutWhileSaveStarts(t *testing.T) {
	for _, trial := range []string{"path", "native", "escape", "quit", "changed on disk"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.saveStarter(t)
			w.EnableAccess(true)
			native := trial == "native" || trial == "changed on disk"
			w.NativePanels(native)
			s := w.session
			if trial == "changed on disk" {
				if err := os.WriteFile(s.Path, []byte("outside change"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			w.assisted(field().ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			typeText := w.typeBeforeRedraw()
			typeText("g")
			w.queueShortcut("S", key.ModShortcut)
			w.queueShortcut("O", key.ModShortcut)
			typeText("Kit")
			w.frame()
			result := w.holdSave(t)
			w.frame()
			if _, ok := w.TakePanel(); ok || w.dialog == nil || w.dialog.action != openFile {
				t.Fatal("expected Open to wait for Save")
			}
			if !native {
				if got := w.accessItem(t, "editor", "File path"); !got.Focused || got.Value != filepath.Join(filepath.Dir(s.Path), "Kit") {
					t.Fatal("filename whilst saving", got)
				}
				w.typeBeforeRedraw()("2")
				w.frame()
				if got := w.dialog.path.Text(); got != filepath.Join(filepath.Dir(s.Path), "Kit2") {
					t.Fatal("lost typing whilst waiting for Save", got)
				}
				for _, item := range w.AccessItems() {
					if item.CanPress && (item.Label == "Discard and open" || item.Label == "Save before opening" || item.Label == "Open") {
						t.Fatal("offered a second operation whilst saving", item.Label)
					}
				}
			}
			switch trial {
			case "escape":
				w.shortcut(key.NameEscape, 0)
			case "quit":
				w.WindowClose()
				w.frame()
			}
			w.jobs <- result
			w.frame()
			panel, ok := w.TakePanel()
			switch trial {
			case "native":
				if !ok || !panel.Open || panel.Folder != filepath.Dir(s.Path) {
					t.Fatal("missing Open after Save", panel)
				}
				w.AnswerPanel(panel.ID, "", nil)
				w.frame()
			case "path":
				w.shortcut(key.NameEscape, 0)
			case "changed on disk":
				if ok || w.dialog == nil || w.dialog.action != saveFile || !strings.Contains(w.dialog.message, "changed") {
					t.Fatal("Open hid the Save failure")
				}
				if b, err := os.ReadFile(s.Path); err != nil || string(b) != "outside change" || !s.Dirty() {
					t.Fatal("lost the outside change or the unsaved edit", err)
				}
				return
			}
			if w.CloseApproved != (trial == "quit") || w.dialog != nil || w.busy || s.Dirty() || s.SavePoint().Tracks[0].Notation() != "g" {
				t.Fatal("Save and Open lost the ghost or left the dialog open")
			}
			if trial != "quit" {
				if got := field(); !got.Focused || got.Value != "g" || got.Selection != (TextRange{1, 1}) {
					t.Fatal("lost the caret after Cancel", got)
				}
			}
		})
	}
}

func TestFileShortcutAfterSaveStarted(t *testing.T) {
	w := window(t, 1000, 736)
	w.saveStarter(t)
	w.queueShortcut("S", key.ModShortcut)
	w.frame()
	result := w.holdSave(t)
	// This shortcut arrived in a later frame, with Open disabled.
	w.shortcut("O", key.ModShortcut)
	w.jobs <- result
	for range 3 {
		w.frame()
	}
	if w.busy || w.dialog != nil || !w.Menu().Files {
		t.Fatal("replayed a shortcut from a disabled menu")
	}
}
