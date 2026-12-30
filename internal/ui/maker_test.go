package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) inputChoice(t *testing.T, raw string) {
	t.Helper()
	if w.chooser == nil {
		t.Fatal("missing input dialog")
	}
	w.typeText(t, &w.chooser.field, raw)
	w.activate(t, "choice/accept")
}

func TestFirstInstrumentEdit(t *testing.T) {
	for _, control := range []string{"length", "instrument", "sound", "copy", "reader"} {
		t.Run(control, func(t *testing.T) {
			w := window(t, 1200, 1180)
			w.EnableAccess(true)
			if control == "copy" {
				w.StartHome(t.TempDir(), nil)
				defer w.Close()
			}
			w.activate(t, "1/sound")
			w.activate(t, "1/ownSound")
			e := w.session.Editor
			before := e.Pattern()
			var b AccessItem
			original, value := "My Ride", "Crash"
			switch control {
			case "length":
				// The digits must not turn a selected tempo into 125 BPM.
				w.activate(t, "tempo")
				b = w.accessItem(t, "button", "Track 1 Bright Length ")
				original, value = "3.31", "1.25"
			case "instrument":
				w.focusButton(t, "1/make/name")
				w.queueShortcut(key.NameReturn, 0)
			case "sound":
				w.focusButton(t, "1/make/rename")
				w.queueShortcut(key.NameSpace, 0)
				original = "Bright"
			case "copy":
				b = w.accessItem(t, "button", "Track 1 save to my instruments")
			case "reader":
				w.focusButton(t, "play")
				length := w.accessItem(t, "button", "Track 1 Bright Length ")
				w.QueueAccess(AccessAction{ID: length.ID, Action: "press"})
				original, value = "3.31", "1.25"
			}
			if b.ID != 0 {
				mid := b.Bounds.Min.Add(b.Bounds.Max).Div(2)
				w.queueClick(mid.X, mid.Y, pointer.ButtonPrimary, 0)
			}
			span := w.router.EditorState().Selection.Range
			at := min(span.Start, span.End) + len(value)
			w.router.Queue(key.EditEvent{Range: span, Text: value}, key.SelectionEvent{Start: at, End: at})
			w.frame()
			w.frame()
			check := func(text string, sel TextRange) {
				t.Helper()
				if w.chooser == nil || !e.Pattern().Equal(before) || w.session.WantPlay {
					t.Fatal("dialog or pattern changed", e.Pattern().BPM, w.session.WantPlay)
				}
				f := &w.chooser.field
				if !w.router.Source().Focused(f) || f.Text() != text || selection(f) != sel {
					t.Fatal("expected", text, sel, "got", f.Text(), selection(f))
				}
			}
			check(value, TextRange{len(value), len(value)})
			w.shortcut("Z", key.ModShortcut)
			check(original, TextRange{0, len(original)})
			w.shortcut(key.NameEscape, 0)
			if w.chooser != nil || !e.Pattern().Equal(before) {
				t.Fatal("Cancel changed the instrument")
			}
		})
	}
}

func TestKeepFirstInstrumentDialog(t *testing.T) {
	w := window(t, 1200, 1180)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	// Requests can arrive together before the first dialog hides
	// the other controls. Only that dialog may initialise its text.
	w.controls["1/make/name"].Click()
	w.controls["1/make/rename"].Click()
	id := w.session.Editor.Pattern().Tracks[0].Sound.ID
	w.controls[fmt.Sprintf("1/make/%d/seconds/value", id)].Click()
	w.frame()
	w.frame()
	d := w.chooser
	if d == nil || d.mode != renameInstrument || d.field.Text() != "My Ride" || d.knob.ID != "" {
		t.Fatal("a later request changed the instrument name dialog")
	}
}

func TestMaker(t *testing.T) {
	w := window(t, 1200, 1020)
	e := w.session.Editor
	first := func() document.Track { return e.Pattern().Tracks[0] }
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	if first().Name() != "My Ride" || !w.rows[1].making || first().Sound.Name != "Bright" {
		t.Fatal("wrong starting sound")
	}
	w.activate(t, "1/make/name")
	w.inputChoice(t, "   ")
	if w.chooser == nil || w.chooser.message == "" || first().Name() != "My Ride" {
		t.Fatal("bad name committed")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "1/make/name")
	w.inputChoice(t, "  Çin  ")
	w.activate(t, "1/make/forest")
	if first().Name() != "Çin" || first().Made.Tint != "forest" || !strings.Contains(w.session.Score.Labels[0], "Çin") || first().LightRGB() != 0x106038 {
		t.Fatal("rename or colour", first(), w.session.Score.Labels)
	}
	w.activate(t, "1/make/duplicate")
	w.activate(t, "1/make/preset")
	if w.chooser.family != instrument.Ride {
		t.Fatal("wrong family")
	}
	w.activate(t, "choice/ride/3")
	if first().Sound.Name != "Clear" || first().Sound.Note != 53 || first().Sound.Slot != 1 {
		t.Fatal("incorrect loaded preset")
	}
	w.activate(t, "1/make/rename")
	w.inputChoice(t, "Bright")
	if w.chooser == nil || first().Sound.Name != "Clear" {
		t.Fatal("duplicate name allowed")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "1/make/rename")
	w.inputChoice(t, "Sharp")
	w.activate(t, "1/make/preset")
	w.activate(t, "choice/cowbell")
	w.activate(t, "choice/cowbell/1")
	if first().Sound.Name != "Sharp" || first().Sound.Follow || first().Sound.Note != 56 {
		t.Fatal("personal name lost")
	}
	knob := fmt.Sprintf("1/make/%d/pitch_hz/value", first().Sound.ID)
	w.activate(t, knob)
	w.inputChoice(t, "0")
	if w.chooser == nil || w.chooser.message == "" {
		t.Fatal("accepted out of range pitch")
	}
	w.inputChoice(t, "600.5 Hz")
	if first().Sound.Knobs.Pitch != 600.5 || first().Sound.Matches(w.session.Kit[instrument.Cowbell][1]) {
		t.Fatal("typed pitch", first().Sound)
	}
	old := first().Sound.Design
	w.activate(t, "1/make/note")
	for n := 35; n <= 81; n++ {
		if w.controls[fmt.Sprintf("choice/note/%d", n)] == nil {
			t.Fatal(n)
		}
	}
	w.activate(t, "choice/note/63")
	if first().Sound.Note != 63 || first().Sound.Design != old {
		t.Fatal("note changed sound")
	}
	w.activate(t, "1/make/stroke")
	w.activate(t, "choice/other")
	if first().Sound.Note != 63 || first().Sound.Stroke != "" || first().Sound.Design != old {
		t.Fatal("Other changed sound")
	}
	w.activate(t, "1/sound")
	w.activate(t, "1/limbLeft foot")
	if first().Pin != instrument.LeftFoot {
		t.Fatal("Other could not use foot")
	}
	w.activate(t, "1/sound")
	w.activate(t, "1/make/stroke")
	w.activate(t, "choice/hi_hat")
	w.activate(t, "choice/hi_hat/2")
	if first().Sound.Hat != instrument.Open || first().Sound.Note != 46 || first().Pin != 0 || first().Sound.Design != old {
		t.Fatal("technique failed", first())
	}
	w.activate(t, "1/make/remove")
	if first().Sound.Name != "Bright" || len(first().Made.Sounds) != 1 {
		t.Fatal("remove selection")
	}
	w.activate(t, "1/make/close")
	if w.rows[1].making {
		t.Fatal("editor did not close")
	}
}

func TestLinkedInspectors(t *testing.T) {
	w := window(t, 1280, 1680)
	e := w.session.Editor
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "2/sound")
	w.activate(t, "2/link")
	m := e.Pattern().Tracks[0].Made
	w.activate(t, fmt.Sprintf("choice/instrument/%d", m.ID))
	w.activate(t, "2/ownSound")
	if e.Pattern().FirstUse(1) != 0 || !w.rows[1].making || !w.rows[2].making {
		t.Fatal("failed to link or show two inspectors")
	}
	w.activate(t, "1/make/crimson")
	if e.Pattern().Tracks[1].Made.Tint != "crimson" {
		t.Fatal("link did not propagate")
	}
	w.activate(t, "2/make/copy")
	if e.Pattern().FirstUse(1) != 1 {
		t.Fatal("copy still linked")
	}
	w.shortcut("Z", key.ModShortcut)
	if e.Pattern().FirstUse(1) != 0 {
		t.Fatal("undo copy")
	}
	w.activate(t, "2/make/add")
	w.activate(t, "choice/ride/5")
	if e.Pattern().Tracks[0].Sound.Slot != 0 || e.Pattern().Tracks[1].Sound.Slot != 1 {
		t.Fatal("linked selection moved")
	}
	w.activate(t, "2/make/close")
	if !w.rows[1].making || w.rows[2].making {
		t.Fatal("closed wrong inspector")
	}
}

func TestNewInstrumentButton(t *testing.T) {
	w := window(t, 820, 830)
	w.activate(t, "newInstrument")
	w.activate(t, "choice/hi_hat")
	w.activate(t, "choice/hi_hat/9")
	p := w.session.Editor.Pattern()
	if len(p.Tracks) != 5 || !w.rows[5].making || p.Tracks[4].Limb() != instrument.LeftFoot || w.list.Position.First == 0 {
		t.Fatal("new track not revealed", w.list.Position)
	}
}

func TestShelfWindow(t *testing.T) {
	w := window(t, 1200, 1350)
	dir := t.TempDir()
	w.StartHome(dir, nil)
	defer w.Close()
	e := w.session.Editor
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/save")
	w.inputChoice(t, "Rider")
	w.finishFile(t)
	m := w.shelf.Named("Rider")
	first := func() document.Track { return e.Pattern().Tracks[0] }
	if m == nil || first().Name() != "Rider" || first().Made == m || first().Sound.ID == m.Sounds[0].ID {
		t.Fatal("saved list not independent", w.alerts, w.alerts.text("Action"))
	}
	w.activate(t, "1/make/forest")
	w.activate(t, "1/make/save")
	w.shortcut(key.NameReturn, 0)
	if w.busy || w.chooser == nil || w.shelf[0].Tint == "forest" {
		t.Fatal("name collision replaced without asking")
	}
	w.activate(t, "choice/cancel")
	if first().Name() != "Rider" || w.shelf[0].Tint == "forest" {
		t.Fatal("cancel lost work")
	}
	w.activate(t, "2/sound")
	w.activate(t, "2/library")
	w.activate(t, fmt.Sprintf("choice/instrument/%d", m.ID))
	loaded := e.Pattern().Tracks[1].Made
	if loaded == m || loaded == first().Made || !loaded.Equal(m) {
		t.Fatal("shelf silently linked")
	}
	w.activate(t, "2/sound")
	w.activate(t, "1/make/save")
	w.activate(t, "choice/accept")
	w.finishFile(t)
	if w.shelf[0].Tint != "forest" || loaded.Tint == "forest" {
		t.Fatal("shelf overwrite reached prior copy")
	}
	w.activate(t, "2/sound")
	w.activate(t, "2/library")
	w.activate(t, fmt.Sprintf("choice/instrument/%d/delete", w.shelf[0].ID))
	w.activate(t, "choice/accept")
	w.finishFile(t)
	if shelf, err := storage.ReadShelf(filepath.Join(dir, "instruments.json")); err != nil || len(shelf) != 0 || e.Pattern().Tracks[1].Made != loaded {
		t.Fatal("remove damaged draft", err)
	}
	w.activate(t, "2/sound")
	w.activate(t, "1/make/save")
	if err := os.WriteFile(w.shelfPath, []byte(`{"version":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	w.inputChoice(t, "Renamed")
	w.finishFile(t)
	if w.chooser == nil || w.chooser.message == "" || first().Name() != "Rider" || len(w.shelf) != 0 {
		t.Fatal("failed save changed draft")
	}
}

func TestMakerRestoreKnobs(t *testing.T) {
	w := window(t, 1200, 1190)
	e := w.session.Editor
	before := e.Pattern().Tracks[0].Sound.Design
	file := filepath.Join(t.TempDir(), "Brush.wav")
	e.EditTrack(1, func(t *document.Track) { t.File = file })
	w.frame()
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.finishSamples(t)
	if r := e.Pattern().Tracks[0]; r.File != "" || r.Sound.File != file || r.Sound.Design != before {
		t.Fatal("did not preserve recording")
	}
	w.activate(t, "1/make/knobs")
	w.finishSamples(t)
	if r := e.Pattern().Tracks[0]; r.Recording() != "" || r.Sound.Design != before || w.sliders[fmt.Sprintf("1/make/%d/seconds", r.Sound.ID)] == nil {
		t.Fatal("did not restore original knobs")
	}
	e.EditTrack(1, func(t *document.Track) { t.File = file })
	w.frame()
	w.activate(t, "1/make/knobs")
	w.finishSamples(t)
	if e.Pattern().Tracks[0].Recording() != "" {
		t.Fatal("override still present")
	}
}

func TestShelfFreshChoice(t *testing.T) {
	w := window(t, 1200, 1350)
	w.StartHome(t.TempDir(), nil)
	defer w.Close()
	e := w.session.Editor
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	first := e.Pattern().Tracks[0].Made
	e.EditTrack(2, func(t *document.Track) { t.Use(first, 0) })
	w.activate(t, "1/make/save")
	// Complete the other linked inspector's gesture after opening Save As.
	if err := e.EditInstrument(e.Target(e.Pattern().Tracks[1]), func(_ *instrument.Made, s *instrument.Preset) error { return s.Set("brightness", .48) }); err != nil {
		t.Fatal(err)
	}
	w.inputChoice(t, "Rider")
	w.finishFile(t)
	if len(w.shelf) != 1 || w.shelf[0].Sounds[0].Knobs.Brightness != .48 || e.Pattern().Tracks[1].Name() != "Rider" {
		t.Fatal("save missed the linked value or did not update its name")
	}
	w.activate(t, "1/make/save")
	w.typeText(t, &w.chooser.field, "Brand new")
	w.router.Queue(key.EditEvent{Range: key.Range{End: w.chooser.field.Len()}, Text: "Rider"})
	w.activate(t, "choice/accept")
	if w.busy || w.chooser == nil || w.chooser.offered == nil {
		t.Fatal("accepted a replacement before displaying it")
	}
	e.Undo()
	w.activate(t, "choice/accept")
	if w.busy || w.chooser == nil || w.chooser.message == "" {
		t.Fatal("stale click after undo")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "1/make/save")
	w.typeText(t, &w.chooser.field, "Another")
	e.Remove(1)
	w.activate(t, "choice/accept")
	if w.busy || w.chooser == nil || w.chooser.message == "" || len(w.shelf) != 1 {
		t.Fatal("stale save after removal")
	}
}

func TestDelayedSaveCannotReplaceInstrument(t *testing.T) {
	w := window(t, 1200, 1350)
	w.StartHome(t.TempDir(), nil)
	defer w.Close()
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/save")
	w.inputChoice(t, "Rider")
	w.finishFile(t)
	w.activate(t, "1/make/save")
	w.inputChoice(t, "Other")
	w.finishFile(t)
	w.activate(t, "1/make/forest")
	w.activate(t, "1/make/save")
	w.typeText(t, &w.chooser.field, "Second")
	save := w.accessItem(t, "button", "Save")
	field := w.accessItem(t, "editor", "Choose a name")
	// The reader queued Save while the name still described a new copy.
	// Let the earlier text edit finish before that press reaches Gio.
	w.QueueAccess(AccessAction{ID: field.ID, Action: "set", Value: "Rider"})
	w.assisted(save.ID, "press", "")
	if w.busy || w.chooser == nil || w.shelf.Named("Rider").Tint == "forest" {
		t.Fatal("late Save accepted Replace")
	}
	replace := w.accessItem(t, "button", "Replace “Rider”")
	if replace.ID == save.ID {
		t.Fatal("Save and Replace share a target")
	}
	w.QueueAccess(AccessAction{ID: field.ID, Action: "set", Value: "Other"})
	w.assisted(replace.ID, "press", "")
	if w.busy || w.chooser == nil || w.shelf.Named("Other").Tint == "forest" {
		t.Fatal("replaced a different instrument")
	}
	w.assisted(w.accessItem(t, "button", "Replace “Other”").ID, "press", "")
	w.finishFile(t)
	if len(w.shelf) != 2 || w.shelf.Named("Other").Tint != "forest" || w.shelf.Named("Rider").Tint == "forest" {
		t.Fatal("deliberate replacement failed")
	}
}

func TestShelfRetry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "instruments.json")
	if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	w := window(t, 1200, 1200)
	w.StartHome(dir, nil)
	defer w.Close()
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/save")
	if w.chooser == nil || w.chooser.mode != useSaved || w.chooser.message == "" {
		t.Fatal("no explanation of unavailable list")
	}
	if err := os.WriteFile(path, []byte(`{"version":1,"instruments":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	w.activate(t, "choice/reload")
	w.finishFile(t)
	if w.shelfIssue != "" || w.chooser.message != "" {
		t.Fatal("stuck after reload")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "1/make/save")
	w.inputChoice(t, "Repaired")
	w.finishFile(t)
	if w.shelf.Named("Repaired") == nil {
		t.Fatal("retry failed")
	}
}
