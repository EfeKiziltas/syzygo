package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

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
		t.Fatal("saved list not independent", w.problems, w.notice)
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
