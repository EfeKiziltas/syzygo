package ui

import (
	"fmt"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Save can fall between two key presses or in the middle of a repeat.
// Only releasing the key should separate the two Undo steps.
func TestSaveBetweenNudges(t *testing.T) {
	for _, via := range []string{"slider", "number", "held", "reader", "reader then redraw"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1200, 820)
			s := w.session
			w.saveStarter(t)
			w.EnableAccess(true)
			w.frame()
			if via == "number" {
				w.focusButton(t, "1/volume/value")
			} else {
				w.router.Source().Execute(key.FocusCmd{Tag: &w.sliders["1/volume"].tag})
				w.frame()
			}
			switch via {
			case "held":
				w.router.Queue(key.Event{State: key.Press, Name: key.NameDownArrow})
			case "reader", "reader then redraw":
				item := w.accessItem(t, "slider", "Track 1 volume")
				w.readerText(AccessAction{ID: item.ID, Action: "decrement"})
				if via == "reader then redraw" {
					w.frame()
				}
			default:
				w.queueShortcut(key.NameDownArrow, 0)
			}
			w.queueShortcut("S", key.ModShortcut)
			w.queueShortcut(key.NameDownArrow, 0)
			for range 4 {
				w.frame()
			}
			w.finishFile(t)
			p, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			live := s.Editor.Pattern().Tracks[0].Volume
			if saved := p.Tracks[0].Volume; saved != 79 || live != 78 || !s.Dirty() {
				t.Fatal("wanted 79% on disk and 78% in the editor", saved, live, s.Dirty())
			}
			w.shortcut("Z", key.ModShortcut)
			if via == "held" {
				if s.Editor.Pattern().Tracks[0].Volume != 80 || !s.Dirty() {
					t.Fatal("Save split the held key")
				}
			} else if s.Dirty() || !s.Editor.Pattern().Equal(p) {
				t.Fatal("Undo did not return to the saved level")
			}
		})
	}
}

func TestKnobAfterUndoAndSave(t *testing.T) {
	w := savedRide(t)
	s := w.session
	id := fmt.Sprintf("1/make/%d/stick", s.Editor.Pattern().Tracks[0].Sound.ID)
	w.router.Source().Execute(key.FocusCmd{Tag: &w.sliders[id].tag})
	w.frame()
	w.queueShortcut(key.NameDownArrow, 0)
	w.queueShortcut("Z", key.ModShortcut)
	w.queueShortcut("S", key.ModShortcut)
	w.queueShortcut(key.NameUpArrow, 0)
	w.frame()
	w.finishFile(t)
	p, err := storage.Load(s.Path, s.Kit)
	if err != nil {
		t.Fatal(err)
	}
	saved := p.Tracks[0].Sound.Knobs.Stick
	live := s.Editor.Pattern().Tracks[0].Sound.Knobs.Stick
	if saved != .96 || live != .97 || !s.Dirty() {
		t.Fatal("expected the last arrow to start at the restored value", saved, live)
	}
}

func TestReaderMuteSaveThenClick(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	original := w.saveStarter(t)
	w.EnableAccess(true)
	w.frame()
	mute := w.accessItem(t, "checkbox", "Track 1 mute")
	w.readerText(AccessAction{ID: mute.ID, Action: "press"})
	w.queueShortcut("S", key.ModShortcut)
	pt := mute.Bounds.Min.Add(mute.Bounds.Max).Div(2)
	w.queueClick(pt.X, pt.Y, pointer.ButtonPrimary, 0)
	for range 5 {
		w.frame()
	}
	w.finishFile(t)
	p, err := storage.Load(s.Path, s.Kit)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Tracks[0].Muted || !s.Editor.Pattern().Equal(original) || !s.Dirty() {
		t.Fatal("the reader muted the saved track and the click should have unmuted it")
	}
	w.shortcut("Z", key.ModShortcut)
	if s.Dirty() {
		t.Fatal("Undo did not reverse just the click")
	}
}
