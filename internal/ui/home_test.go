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
