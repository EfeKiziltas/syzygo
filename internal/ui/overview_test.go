package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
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

func TestConflictDetailsAndKeys(t *testing.T) {
	w := window(t, 1440, 900)
	s := w.session
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	w.frame()
	w.frame()
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: f32.Pt(274, 773)})
	w.frame()
	w.frame()
	if !strings.Contains(w.markText, "Track 1 step 5 (Ride · Bow)") || !strings.Contains(s.Advice.Steps, "Track 1 step 5 (Ride · Bow)") {
		t.Fatal("mismatched hover", w.markText, s.Advice.Steps)
	}
	w.activate(t, "overview")
	if !w.folded {
		t.Fatal("did not fold")
	}
	w.activate(t, "conflicts")
	if w.folded || s.Conflict != 0 || w.page != 0 {
		t.Fatal("did not reveal issue")
	}
	w.router.Source().Execute(key.FocusCmd{Tag: &w.controls["conflicts"].Clickable})
	w.frame()
	w.shortcut(key.NameLeftArrow, 0)
	if s.Conflict != 8 || w.page != 2 || !strings.Contains(s.Advice.Reason, "Beat 40") {
		t.Fatal("previous conflict key", s.Conflict, w.page, s.Advice)
	}
	w.shortcut(key.NameRightArrow, 0)
	if s.Conflict != 0 || w.page != 0 {
		t.Fatal("next conflict key", s.Conflict, w.page)
	}
	w.activate(t, "prevConflict")
	if s.Conflict != 8 || w.page != 2 {
		t.Fatal("previous did not show the page")
	}
	w.activate(t, "nextConflict")
	w.activate(t, "overview")
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][9]) })
	w.frame()
	if !w.folded || len(s.Score.Conflicts) != 0 || s.Advice.Reason != "" {
		t.Fatal("stale folded report")
	}
	s.Editor.Undo()
	w.frame()
	if !w.folded || s.Score.ConflictLabel != "9 conflicts" || s.Advice.Steps == "" {
		t.Fatal("undo behind folded overview")
	}
	w.activate(t, "cycle")
	if w.folded {
		t.Fatal("cycle link did not open overview")
	}
}

func TestLimbControls(t *testing.T) {
	w := window(t, 1200, 1100)
	s := w.session
	s.Attach(new(app.Library))
	w.frame()
	if p := s.Editor.Pattern(); p.Tracks[3].Limb() != instrument.RightFoot || p.Tracks[1].Limb() != instrument.LeftFoot {
		t.Fatal("pedal defaults")
	}
	w.activate(t, "1/sound")
	w.activate(t, "1/limbRight hand")
	w.activate(t, "1/preset1")
	if s.Editor.Pattern().Tracks[0].Pin != instrument.RightHand {
		t.Fatal("compatible pin lost")
	}
	w.activate(t, "1/kick")
	if s.Editor.Pattern().Tracks[0].Pin != 0 {
		t.Fatal("incompatible hand pin")
	}
	w.activate(t, "undo")
	if s.Editor.Pattern().Tracks[0].Pin != instrument.RightHand {
		t.Fatal("undo lost hand pin")
	}
	w.activate(t, "play")
	var buf [64]float32
	s.Player.Render(buf[:])
	sound := s.Player.State().Plan.Parts[0].Sound
	w.activate(t, "1/limbLeft hand")
	s.Player.Render(buf[:])
	if !strings.Contains(s.Score.Labels[0], "LH") || s.Player.State().Plan.Parts[0].Sound != sound {
		t.Fatal("limb did not redraw or changed sound")
	}
	w.activate(t, "1/kick")
	w.activate(t, "1/limbLeft foot")
	if s.Editor.Pattern().Tracks[0].Limb() != instrument.LeftFoot {
		t.Fatal("manual foot")
	}
	w.activate(t, "1/limbAuto")
	if s.Editor.Pattern().Tracks[0].Limb() != instrument.RightFoot {
		t.Fatal("automatic foot")
	}
}
