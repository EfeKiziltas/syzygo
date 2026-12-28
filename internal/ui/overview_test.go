package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

func TestExportOverview(t *testing.T) {
	w := window(t, 820, 480)
	w.folded = true
	w.shortcut("E", key.ModShortcut|key.ModAlt)
	if w.dialog == nil || w.dialog.action != svgFile || filepath.Base(w.dialog.path.Text()) != "overview.svg" {
		t.Fatal("overview shortcut")
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut("E", key.ModShortcut)
	if filepath.Base(w.dialog.path.Text()) != "pattern.mid" {
		t.Fatal("expected pattern.mid")
	}
	w.activate(t, "file.WAV")
	if filepath.Base(w.dialog.path.Text()) != "pattern.wav" {
		t.Fatal("expected pattern.wav")
	}
	w.activate(t, "file.SVG")
	if filepath.Base(w.dialog.path.Text()) != "overview.svg" {
		t.Fatal("expected overview.svg")
	}
	w.shortcut(key.NameEscape, 0)
	dir := t.TempDir()
	w.session.Path = filepath.Join(dir, "Çift & 7.v2.json")
	w.ask(svgFile)
	if w.dialog.path.Text() != filepath.Join(dir, "Çift & 7.v2.svg") {
		t.Fatal(w.dialog.path.Text())
	}
	file := filepath.Join(dir, "different.svg")
	w.dialog.path.SetText(file)
	w.submit()
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.OwnBPM = 100 })
	w.session.Flush()
	w.finishFile(t)
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "Çift &amp; 7.v2") || !w.folded {
		t.Fatal("lost original title or score", err)
	}
	w.ask(svgFile)
	w.dialog.path.SetText(file)
	w.submit()
	if w.busy || w.dialog.message == "" {
		t.Fatal("unavailable export started")
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(data) {
		t.Fatal("existing score was damaged")
	}
	w.shortcut(key.NameEscape, 0)
	w.ask(midiFile)
	if w.dialog.action != midiFile {
		t.Fatal("lost the requested action")
	}
}
