package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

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
	if w.dialog == nil || w.busy || w.dialog.replacePath != dest {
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
	if w.session.Path != first || !w.session.Dirty() || !strings.Contains(w.notice, "track 2") || w.session.Editor.Pattern().Tracks[1].Draft != "gX?" {
		t.Fatal("opened over draft", w.notice)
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
