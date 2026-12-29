package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func TestNoticeLifetimes(t *testing.T) {
	w := window(t, 1000, 736)
	m := w.alerts
	m.post("Action", information, "Saved")
	m.follow("Samples", caution, "Missing a WAV")
	m.follow("Copy", failure, "Storage full")
	w.frame()
	for _, name := range []string{"Action information", "Samples warning", "Copy error"} {
		w.findLabel(t, "Dismiss "+name)
	}
	first := w.now
	for i := 1; i < 30; i++ {
		w.now = first.Add(time.Duration(i) * time.Second)
		m.follow("Samples", caution, "Missing a WAV")
		w.frame()
		if m.text("Samples") == "" || m.text("Action") == "" {
			t.Fatal("expired early")
		}
	}
	w.now = first.Add(30 * time.Second)
	w.frame()
	if m.text("Samples") != "" || m.text("Action") != "" || m.text("Copy") != "Storage full" {
		t.Fatal("incorrect expiry", m)
	}
	w.activate(t, "dismiss.Copy")
	m.follow("Samples", caution, "Missing a WAV")
	m.follow("Copy", failure, "Storage full")
	w.frame()
	if m.text("Copy") != "" || m.text("Samples") != "" {
		t.Fatal("unchanged conditions came back")
	}
	m.follow("Copy", failure, "Storage missing")
	m.post("Samples", caution, "Missing a WAV")
	w.frame()
	if m.text("Copy") == "" || m.text("Samples") == "" {
		t.Fatal("ignored new condition or explicit action")
	}
	w.activate(t, "dismiss.Samples")
	m.follow("Samples", caution, "")
	m.follow("Samples", caution, "Missing a WAV")
	if m.text("Samples") == "" {
		t.Fatal("new failure after recovery was hidden")
	}
}

func TestIndependentNotices(t *testing.T) {
	w := window(t, 820, 480)
	w.Output(errors.New("output disconnected"))
	w.alerts.post("Samples", caution, "Could not reload a WAV")
	w.alerts.post("Action", information, "Saved")
	w.runJob(fileResult{action: wavFile, path: filepath.Join(t.TempDir(), "song.wav")}, func(r *fileResult) { r.err = errors.New("output folder unavailable") })
	w.finishFile(t)
	w.shortcut(key.NameEscape, 0)
	w.alerts.post("Samples", caution, "")
	w.frame()
	if w.alerts.text("Export") != "output folder unavailable" || w.alerts.text("Action") != "Saved" || w.alerts.text("Audio") == "" {
		t.Fatal("unrelated result lost", w.alerts)
	}
	w.activate(t, "dismiss.Audio")
	w.Output(errors.New("output disconnected"))
	w.frame()
	if w.alerts.text("Audio") != "" {
		t.Fatal("automatic retry repeated dismissed error")
	}
	w.shortcut(key.NameSpace, 0)
	if w.alerts.text("Audio") == "" || !w.Retry || w.session.WantPlay {
		t.Fatal("explicit Play did not explain output problem")
	}
	w.Output(nil)
	w.frame()
	if w.alerts.text("Audio") != "" || w.alerts.text("Export") == "" {
		t.Fatal("reconnection hid the failed export")
	}
}

func (w *testWindow) manyNotices() {
	w.session.Practice.Enabled = true
	w.masterEQ = true
	w.Output(errors.New("plug in a sound device or choose another output"))
	w.alerts.post("Samples", caution, "The recording for track 2 moved. Playing the kit sound.")
	w.alerts.post("Copy", failure, "The folder for recovery copies is full.")
	w.alerts.post("Settings", failure, "The original settings file was kept.")
	w.alerts.post("Session", caution, "The saved pattern moved. Opened its snapshot as Untitled.")
	w.alerts.post("Recovery", caution, "An earlier recovery file was kept.")
	w.alerts.post("Instruments", failure, "Cannot open the instrument list.")
	w.alerts.post("Action", information, "Saved pattern")
	w.alerts.post("Export", failure, "Writing failed in "+strings.Repeat("a long folder name/", 25)+"groove.wav")
	w.frame()
	w.frame()
}

func TestNoticeKeepsFocus(t *testing.T) {
	for _, tc := range []struct{ role, label string }{
		{"button", "Add track"},
		{"slider", "Sound Lab Bright Stick"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			var w *testWindow
			if tc.role == "slider" {
				w = labWindow(t)
				w.size = image.Pt(820, 480)
			} else {
				w = window(t, 820, 480)
			}
			w.EnableAccess(true)
			w.frame()
			w.frame()
			item := func() AccessItem { return w.accessItem(t, tc.role, tc.label) }
			id := item().ID
			w.assisted(id, "focus", "")
			before := item()
			w.alerts.post("Action", information, "Saved")
			for i := range 4 {
				if i == 1 {
					w.alerts.post("Recovery", caution, "Recovery unavailable")
					w.alerts.post("Samples", caution, "Using the kit")
				}
				if i == 2 {
					w.now = w.now.Add(31 * time.Second)
				}
				w.frame()
				f := item()
				if !f.Focused || f.ID != id || !f.Bounds.In(image.Rectangle{Max: w.size}) {
					t.Fatal("focused control lost during notice", i, before, f)
				}
				if i < 2 && f.Bounds.Min.Y < before.Bounds.Min.Y-4 {
					t.Fatal("scrolled past the focused control", before.Bounds, f.Bounds)
				}
			}
		})
	}
}

func TestCrowdedNotices(t *testing.T) {
	w := window(t, 820, 480)
	w.manyNotices()
	for _, topic := range topics {
		if w.controls["dismiss."+topic] == nil {
			w.activate(t, "alerts.next")
		}
		if w.controls["dismiss."+topic] == nil {
			t.Fatal("missing", topic)
		}
		w.findLabel(t, "Track 1 step 1:")
	}
	w.activate(t, "details.Export")
	if w.details == nil || !strings.HasSuffix(w.details.text, "groove.wav") {
		t.Fatal("lost cause")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "dismiss.Export")
	w.activate(t, "1/mute")
	if !w.session.Editor.Pattern().Tracks[0].Muted || w.alerts.text("Export") != "" || w.alerts.text("Settings") == "" {
		t.Fatal("unusable editor")
	}
}

func TestUnsafeFilenameDisplay(t *testing.T) {
	w := window(t, 1000, 736)
	s := w.session
	file := filepath.Join(t.TempDir(), "beat\n\u202E\u2028\u2069\tkit.json")
	if _, err := app.WriteFile(file, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	w.dialog = newDialog(openFile, file)
	w.frame()
	if got := w.dialog.path.Text(); got != storage.Display(file) || strings.ContainsAny(got, "\n\u202e\u2028\u2069\t") {
		t.Fatal("displayed unsafe path")
	}
	w.activate(t, "file.submit")
	w.finishFile(t)
	if s.Path != file || strings.ContainsAny(s.WindowTitle()+s.Title(), "\n\u202e\u2028\u2069\t") {
		t.Fatal("altered filename or unsafe title", s.WindowTitle())
	}
	w.activate(t, "1/mute")
	w.activate(t, "save")
	w.finishFile(t)
	p, err := storage.Load(file, s.Kit)
	if err != nil || !p.Tracks[0].Muted || strings.ContainsAny(w.alerts.text("Action"), "\n\u202e\u2028\u2069\t") {
		t.Fatal("saved wrong path", err)
	}
	if _, err := os.Stat(storage.Display(file)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created a sanitised duplicate", err)
	}
}
