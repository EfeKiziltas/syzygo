package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func (w *testWindow) finishSamples(t *testing.T) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for w.session.Loading() {
		// A worker can wake the window before a pending Play retry is
		// due. Only advance to a scheduled frame for that retry. Tests
		// drive the edit and audition timers independently.
		var timer <-chan time.Time
		var at time.Time
		if w.session.WantPlay && !w.session.Player.Requested() {
			if next, scheduled := w.router.WakeupTime(); scheduled {
				at = next
				timer = time.After(at.Sub(w.now))
			}
		}
		select {
		case <-w.wake:
		case <-timer:
			if at.After(w.now) {
				w.now = at
			}
		case <-timeout:
			t.Fatal("sample preparation did not finish")
		}
		w.frame()
	}
	w.frame()
}

func TestRecordingDialog(t *testing.T) {
	w := window(t, 1200, 820)
	w.session.Attach(new(app.Library))
	w.activate(t, "2/sound")
	w.activate(t, "2/load")
	if w.dialog == nil || w.dialog.action != loadSample {
		t.Fatal("load dialog")
	}
	w.shortcut(key.NameEscape, 0)
	if w.session.Dirty() {
		t.Fatal("cancelling changed recording")
	}
	w.activate(t, "2/load")
	path := filepath.Join(t.TempDir(), "Özel.wav")
	w.dialog.path.SetText(path)
	w.activate(t, "file.submit")
	w.finishSamples(t)
	p := w.session.Editor.Pattern()
	if w.dialog != nil || p.Tracks[1].Sound != w.session.Kit[instrument.HiHat][9] || p.Tracks[1].File != path || soundLabel(p.Tracks[1]) != "Özel.wav" || !strings.Contains(w.alerts.text("Samples"), "Özel.wav") {
		t.Fatal("recording selection", w.alerts, p.Tracks[1])
	}
	for i, row := range p.Tracks {
		if i != 1 && row.Recording() != "" {
			t.Fatal("other track changed")
		}
	}
	writeRecording(t, path)
	w.alerts.post("Recovery", failure, "Keep this notice")
	w.activate(t, "2/reload")
	w.finishSamples(t)
	if w.alerts.text("Samples") != "" || w.alerts.text("Recovery") == "" {
		t.Fatal("resolved file notice affected unrelated topic", w.alerts)
	}
	w.activate(t, "2/restore")
	w.finishSamples(t)
	if w.session.Dirty() {
		t.Fatal("did not return to saved sound")
	}
	w.shortcut("Z", key.ModShortcut)
	w.finishSamples(t)
	if w.session.Editor.Pattern().Tracks[1].File != path {
		t.Fatal("undo lost file")
	}
	w.activate(t, "2/preset9")
	w.finishSamples(t)
	if w.session.Dirty() {
		t.Fatal("reselecting kit did not restore it")
	}
}

func writeRecording(t *testing.T, path string) {
	t.Helper()
	src := []byte("RIFF\x28\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x80\xbb\x00\x00\x01\x00\x08\x00data\x04\x00\x00\x00\xC0\x80\x80\x80")
	if err := os.WriteFile(path, src, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestLateRecordingChoice(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	kit := w.session.Kit
	target := func() document.SoundTarget { return e.Target(e.Pattern().Tracks[e.Pattern().Index(1)]) }
	change := func() { e.EditTrack(1, func(t *document.Track) { t.Select(kit[instrument.Ride][2]) }) }
	name := filepath.Join(t.TempDir(), "sample.wav")
	first := target()
	change()
	if e.LoadSample(first, name) == nil {
		t.Fatal("overrode a changed slot")
	}
	e.Undo()
	if e.LoadSample(first, name) == nil {
		t.Fatal("overrode an undone selection")
	}
	second := target()
	e.Move(1, 2)
	if err := e.LoadSample(second, name); err != nil || e.Pattern().Tracks[2].File != name || e.Pattern().Tracks[0].File != "" {
		t.Fatal("did not follow move", err)
	}
	third := target()
	e.Remove(1)
	if e.LoadSample(third, name) == nil {
		t.Fatal("replaced a neighbouring track")
	}
	w.session.Open(document.Starter(kit), "")
	if w.session.Editor.LoadSample(first, name) == nil {
		t.Fatal("reused target in a different document")
	}
}
