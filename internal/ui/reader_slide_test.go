package ui

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Start at 80%. The reader decreases volume one point. A mouse
// click sets it to the middle. Save must record exactly one edit.
func TestReaderAndFader(t *testing.T) {
	for _, trial := range []struct {
		name                string
		clickFirst, toolbar bool
		saved, live         int
	}{
		{"reader then Save", false, false, 79, 50},
		{"reader then toolbar", false, true, 79, 50},
		{"click then Save", true, false, 50, 49},
		{"click then toolbar", true, true, 50, 49},
	} {
		t.Run(trial.name, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.frame()
			fader := w.accessItem(t, "slider", "Track 1 volume")
			edit := func(click bool) {
				if click {
					w.tapLabel(t, fader.Label)
				} else {
					w.readerText(AccessAction{ID: fader.ID, Action: "decrement"})
				}
			}
			edit(trial.clickFirst)
			if trial.toolbar {
				w.tapLabel(t, "Save pattern")
			} else {
				w.queueShortcut("S", key.ModShortcut)
			}
			edit(!trial.clickFirst)
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			if file, live := disk.Tracks[0].Volume, s.Editor.Pattern().Tracks[0].Volume; file != trial.saved || live != trial.live || !s.Dirty() {
				t.Fatalf("file %d%%, editor %d%%, want %d%% and %d%%", file, live, trial.saved, trial.live)
			}
			w.shortcut("Z", key.ModShortcut)
			if s.Dirty() || !disk.Equal(s.Editor.Pattern()) {
				t.Fatal("Undo missed the saved volume")
			}
			w.shortcut("Z", key.ModShortcut)
			if s.Editor.Pattern().Tracks[0].Volume != 80 || s.Editor.CanUndo() {
				t.Fatal("expected two volume edits")
			}
		})
	}
}

// Save falls inside the gesture. A reader action can already be
// waiting or can follow release before the next layout.
func TestReaderAndDrag(t *testing.T) {
	for _, trial := range []struct {
		name        string
		later, held bool
		live, undo  int
	}{
		{"same redraw", false, false, 100, 79},
		{"held for a frame", false, true, 100, 79},
		{"reader after release", true, true, 99, 100},
	} {
		t.Run(trial.name, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.saveStarter(t)
			w.EnableAccess(true)
			w.frame()
			fader := w.accessItem(t, "slider", "Track 1 volume")
			lower := func() { w.readerText(AccessAction{ID: fader.ID, Action: "decrement"}) }
			if !trial.later {
				lower()
			}
			w.rideVolume(pointer.Press, 1030)
			if trial.held {
				w.frame()
			}
			w.rideVolume(pointer.Move, 1016)
			w.rideVolume(pointer.Move, 1090)
			w.queueShortcut("S", key.ModShortcut)
			w.rideVolume(pointer.Release, 1120)
			if trial.later {
				lower()
			}
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			s := w.session
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil {
				t.Fatal(err)
			}
			if file, live := disk.Tracks[0].Volume, s.Editor.Pattern().Tracks[0].Volume; file != 90 || live != trial.live || w.drag != nil {
				t.Fatalf("file %d%%, editor %d%%, want 90%% and %d%% after release", file, live, trial.live)
			}
			w.shortcut("Z", key.ModShortcut)
			if got := s.Editor.Pattern().Tracks[0].Volume; got != trial.undo {
				t.Fatalf("Undo gave %d%%, want %d%%", got, trial.undo)
			}
		})
	}
}

func TestReaderAndRetiredFader(t *testing.T) {
	w := window(t, 1200, 820)
	w.EnableAccess(true)
	w.frame()
	w.readerText(AccessAction{ID: w.accessItem(t, "slider", "Track 1 volume").ID, Action: "decrement"})
	w.tapLabel(t, "Track 2 volume")
	w.queueShortcut("Z", key.ModShortcut)
	w.frame()
	e := w.session.Editor
	e.Remove(2)
	want := e.Pattern().Clone()
	if want.Tracks[0].Volume != 79 || want.Index(2) >= 0 {
		t.Fatal("missing initial adjustment or removal")
	}
	for range 6 {
		w.frame()
	}
	if !e.Pattern().Equal(want) || e.CanRedo() || w.drag != nil {
		t.Fatal("the retired fader or its Undo reached another track")
	}
}
