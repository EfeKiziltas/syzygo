package ui

import (
	"fmt"
	"path/filepath"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// As in the original editor's Stick test, start with a clean file.
// Save must take 40%, even if both digits have yet to be drawn.
func TestSaveInstrumentEdit(t *testing.T) {
	for _, via := range []string{"shortcut", "menu", "Return", "reader press", "reader value", "reader Apply", "Quit"} {
		t.Run(via, func(t *testing.T) {
			w := savedRide(t)
			s := w.session
			row := s.Editor.Pattern().Tracks[0]
			if via == "reader press" {
				b := w.accessItem(t, "button", "Track 1 Bright Stick ")
				w.readerText(AccessAction{ID: b.ID, Action: "press"})
			} else {
				w.activate(t, fmt.Sprintf("1/make/%d/stick/value", row.Sound.ID))
				m := w.Menu()
				if !m.Locked || !m.Save || m.Files || m.New || m.Playback {
					t.Fatal("only Save and text editing should be available", m)
				}
			}
			if via == "reader value" {
				f := w.accessItem(t, "editor", "")
				w.readerText(AccessAction{ID: f.ID, Action: "set", Value: "40"})
			} else {
				typeNow := w.typeBeforeRedraw()
				typeNow("4")
				typeNow("0")
			}
			switch via {
			case "Return":
				w.queueShortcut(key.NameReturn, 0)
			case "reader Apply":
				b := w.accessItem(t, "button", "Apply")
				w.readerText(AccessAction{ID: b.ID, Action: "press"})
			}
			switch via {
			case "menu", "reader press", "reader Apply":
				w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "save"})
			default:
				w.queueShortcut("S", key.ModShortcut)
			}
			if via == "Quit" {
				w.WindowClose()
			}
			for range 4 {
				w.frame()
			}
			w.finishFile(t)
			p, err := storage.Load(s.Path, s.Kit)
			if err != nil || p.Tracks[0].Sound.Knobs.Stick != 0.4 || !p.Equal(s.Editor.Pattern()) {
				t.Fatal("last digit missing on disk", err)
			}
			if s.Dirty() || w.modalOpen() || w.CloseApproved != (via == "Quit") {
				t.Fatal("unexpected state after Save")
			}
		})
	}
}

func TestSaveBetweenInstrumentEdits(t *testing.T) {
	w := savedRide(t)
	s := w.session
	w.activate(t, "1/make/name")
	typeNow := w.typeBeforeRedraw()
	typeNow("Big")
	w.queueShortcut("S", key.ModShortcut)
	typeNow(" bell")
	w.WindowClose()
	w.frame()
	w.finishFile(t)
	p, err := storage.Load(s.Path, s.Kit)
	if err != nil || p.Tracks[0].Name() != "Big" {
		t.Fatal("Save included a later edit", err)
	}
	if !w.confirmClose || w.CloseApproved || !s.Dirty() || s.Editor.Pattern().Tracks[0].Name() != "Big bell" {
		t.Fatal("Quit overlooked the typing after Save")
	}
	w.shortcut(key.NameEscape, 0)
	w.menu("undo")
	if s.Dirty() {
		t.Fatal("Undo should return to the saved name")
	}
}

func TestSaveUntitledInstrument(t *testing.T) {
	for _, via := range []string{"type now", "next frame", "Escape", "sheet"} {
		t.Run(via, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			w := savedRide(t)
			s := w.session
			s.Saved(s.Editor.Pattern(), "")
			w.NativePanels(via == "sheet")
			w.EnableAccess(false)
			w.activate(t, "1/make/rename")
			typeNow := w.typeBeforeRedraw()
			typeNow("Dark")
			w.queueShortcut("S", key.ModShortcut)
			path := filepath.Join(dir, "Çin ride.json")
			if via == "next frame" {
				w.frame()
				typeNow = w.typeBeforeRedraw()
			}
			if via == "Escape" {
				w.queueShortcut(key.NameEscape, 0)
			} else {
				w.queueShortcut("A", key.ModShortcut)
				typeNow(path)
			}
			w.frame()
			w.frame()
			if !s.Dirty() || s.Editor.Pattern().Tracks[0].Sound.Name != "Dark" {
				t.Fatal("Save missed the sound name or took part of the filename")
			}
			switch via {
			case "sheet":
				panel, ok := w.TakePanel()
				if !ok || panel.Open || panel.Filename != "pattern.json" {
					t.Fatal("expected system Save sheet", panel)
				}
				w.AnswerPanel(panel.ID, "", nil)
			case "Escape":
				if w.modalOpen() {
					t.Fatal("Cancel should close the filename prompt")
				}
			default:
				if w.dialog == nil || w.dialog.path.Text() != path {
					t.Fatal("missed the filename")
				}
				w.shortcut(key.NameReturn, 0)
				w.finishFile(t)
				p, err := storage.Load(path, s.Kit)
				if err != nil || p.Tracks[0].Sound.Name != "Dark" || s.Dirty() {
					t.Fatal("could not reopen the renamed sound", err)
				}
			}
		})
	}
}

func TestInstrumentSaveBlocked(t *testing.T) {
	for _, via := range []string{"invalid", "Escape", "Cancel", "shelf", "Save As"} {
		t.Run(via, func(t *testing.T) {
			w := savedRide(t)
			s := w.session
			w.activate(t, "2/mute")
			if via == "shelf" {
				w.shelfPath = filepath.Join(t.TempDir(), "instruments.json")
				w.activate(t, "1/make/save")
				if w.chooser == nil || w.chooser.mode != saveToShelf || w.Menu().Save {
					t.Fatal("a shelf copy must not enable Save on the pattern")
				}
			} else {
				w.activate(t, fmt.Sprintf("1/make/%d/stick/value", s.Editor.Pattern().Tracks[0].Sound.ID))
			}
			w.typeBeforeRedraw()("120")
			switch via {
			case "Escape":
				w.queueShortcut(key.NameEscape, 0)
			case "Cancel":
				b := w.accessItem(t, "button", "Cancel").Bounds
				p := b.Min.Add(b.Max).Div(2)
				w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
			}
			if via == "Cancel" || via == "shelf" {
				w.menu("save")
			} else {
				mods := key.ModShortcut
				if via == "Save As" {
					mods |= key.ModShift
				}
				w.shortcut("S", mods)
			}
			if w.busy || w.dialog != nil || !s.Dirty() || s.Editor.Pattern().Tracks[0].Sound.Knobs.Stick != 0.96 {
				t.Fatal("Save reached the covered pattern")
			}
			if via == "invalid" && (w.chooser == nil || w.chooser.message == "" || w.chooser.field.Text() != "120") {
				t.Fatal("keep the invalid number available for correction")
			}
			if (via == "Save As" || via == "shelf") && (w.chooser == nil || w.chooser.message != "") {
				t.Fatal("an unavailable command attempted to submit the field")
			}
		})
	}
}
