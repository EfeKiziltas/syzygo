package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func TestHomeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	start := func() *testWindow {
		w := window(t, 820, 480)
		w.StartHome(dir, nil)
		w.frame()
		w.frame()
		return w
	}
	w := start()
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.Type(".Xg"); t.Type("..:") })
	w.frame()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = start()
	if w.session.Offer == nil || w.session.Dirty() {
		t.Fatal("missing recovery offer")
	}
	w.shortcut(key.NameSpace, 0)
	if w.session.WantPlay {
		t.Fatal("transport was not blocked")
	}
	w.activate(t, "recovery.restore")
	if !w.session.Dirty() || w.session.Editor.Pattern().Tracks[0].Cell != ".Xg" || w.session.Path != "" || w.session.Editor.CanUndo() {
		t.Fatal("incorrect recovery state")
	}
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.Type("?") })
	if w.RequestClose() {
		t.Fatal("missing first prompt")
	}
	w.frame()
	w.activate(t, "quit.discard")
	if !w.CloseApproved {
		t.Fatal("could not discard into local session", w.discardRisk)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = start()
	if w.session.Editor.Pattern().Tracks[0].Draft != "?" || w.session.Path != "" || !w.session.Dirty() {
		t.Fatal("lost draft")
	}
	w.ask(openFile)
	w.frame()
	w.shortcut(key.NameReturn, 0)
	if w.dialog == nil || w.busy {
		t.Fatal("opened over draft")
	}
	w.shortcut(key.NameEscape, 0)
	if !w.RequestClose() {
		t.Fatal("unchanged draft prompted twice")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBlockedSessionOnQuit(t *testing.T) {
	dir := t.TempDir()
	w := window(t, 1000, 736)
	w.StartHome(dir, nil)
	defer w.Close()
	if err := os.WriteFile(filepath.Join(dir, "last-session.json"), []byte(`{"version":45}`), 0600); err != nil {
		t.Fatal(err)
	}
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.Type("X?") })
	w.frame()
	if w.RequestClose() {
		t.Fatal("missing quit prompt")
	}
	w.frame()
	w.activate(t, "quit.discard")
	if w.CloseApproved || !strings.Contains(w.discardRisk, "Unfinished text") {
		t.Fatal("missing draft warning", w.discardRisk)
	}
	if _, err := storage.Load(filepath.Join(dir, "recovery.json"), w.session.Kit); err != nil {
		t.Fatal(err)
	}
	w.shortcut(key.NameEscape, 0)
	if w.confirmClose || w.session.Editor.Pattern().Tracks[0].Draft != "X?" {
		t.Fatal("discard cancellation lost draft")
	}
	w.ask(saveFile)
	w.dialog.path.SetText(filepath.Join(dir, "ReCoVeRy.json"))
	w.submit()
	w.finishFile(t)
	if w.dialog == nil || !strings.Contains(w.dialog.message, "reserved") {
		t.Fatal("accepted protected name")
	}
}

func TestQuitGenerations(t *testing.T) {
	dir := t.TempDir()
	w := window(t, 820, 480)
	w.StartHome(dir, nil)
	defer w.Close()
	w.activate(t, "1/mute")
	file := filepath.Join(dir, "last-session.json")
	if err := os.Mkdir(file, 0700); err != nil {
		t.Fatal(err)
	}
	w.shortcut("Q", key.ModShortcut)
	old := w.controls["quit.discard"]
	if old == nil || w.discardHint == "" {
		t.Fatal("missing initial warning")
	}
	w.shortcut(key.NameEscape, 0)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	old.Click()
	w.shortcut("Q", key.ModShortcut)
	if w.CloseApproved || !w.confirmClose || w.discardHint != "" || !w.session.Dirty() {
		t.Fatal("stale answer or warning")
	}
	w.shortcut(key.NameEscape, 0)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("cancel wrote session", err)
	}
}

func TestWindowCloseInput(t *testing.T) {
	w := window(t, 1000, 736)
	w.activate(t, "tempo")
	w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "146"})
	if w.WindowClose() {
		t.Fatal("did not wait for final digit")
	}
	w.frame()
	if !w.confirmClose || w.session.Editor.Pattern().BPM != 146 || w.CloseApproved {
		t.Fatal("digit lost", w.session.Editor.Pattern().BPM)
	}
	w.shortcut(key.NameEscape, 0)
	w.ask(openFile)
	w.frame()
	w.WindowClose()
	w.frame()
	if !w.confirmClose || w.dialog != nil || w.CloseApproved {
		t.Fatal("quit did not take over Open")
	}
	w.activate(t, "quit.discard")
	w.controls["play"].Click()
	w.shortcut("O", key.ModShortcut)
	if !w.WindowClose() || w.session.WantPlay || w.busy || w.dialog != nil {
		t.Fatal("action after approval")
	}
}

func TestDialogForcesCopy(t *testing.T) {
	dir := t.TempDir()
	w := window(t, 820, 480)
	w.StartHome(dir, nil)
	defer w.Close()
	w.session.Editor.EditTrack(1, func(row *document.Track) { row.Type("?") })
	w.shortcut("O", key.ModShortcut)
	path := filepath.Join(dir, "recovery.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("invalid text alone triggered a copy")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "1/mute")
	w.shortcut("E", key.ModShortcut)
	p, err := storage.Load(path, w.session.Kit)
	if err != nil || !p.Tracks[0].Muted || p.Tracks[0].Draft != "" {
		t.Fatal("copy before chooser", err)
	}
}
