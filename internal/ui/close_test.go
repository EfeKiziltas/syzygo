package ui

import (
	"fmt"
	"path/filepath"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Start with an editable instrument saved on disk. A missed final edit
// would let Quit close the window without offering to save it.
func savedRide(t *testing.T) *testWindow {
	t.Helper()
	w := window(t, 1200, 1180)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	saved := w.saveStarter(t)
	w.session.Saved(saved, w.session.Path)
	return w
}

func TestInstrumentBeforeQuit(t *testing.T) {
	for _, via := range []string{"Apply", "Return", "last digit", "reader", "invalid", "cancel"} {
		t.Run(via, func(t *testing.T) {
			w := savedRide(t)
			s := w.session
			row := s.Editor.Pattern().Tracks[0]
			switch via {
			case "Apply":
				w.activate(t, "1/make/name")
				w.typeBeforeRedraw()("High ride")
				b := w.accessItem(t, "button", "Apply").Bounds
				p := b.Min.Add(b.Max).Div(2)
				w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
				w.queueShortcut("Q", key.ModShortcut)
			case "Return":
				w.activate(t, "1/make/rename")
				w.typeBeforeRedraw()("Dark")
				w.queueShortcut(key.NameReturn, 0)
				w.WindowClose()
			default:
				w.activate(t, fmt.Sprintf("1/make/%d/seconds/value", row.Sound.ID))
				switch via {
				case "invalid":
					w.typeBeforeRedraw()("bad")
				case "reader":
					field := w.accessItem(t, "editor", "")
					w.readerText(AccessAction{ID: field.ID, Action: "set", Value: "1.738"})
				default:
					w.typeBeforeRedraw()("1.738")
					if via == "cancel" {
						w.queueShortcut(key.NameEscape, 0)
					}
				}
				w.WindowClose()
			}
			for range 4 {
				w.frame()
			}
			if via == "invalid" {
				if w.chooser == nil || w.chooser.message == "" || w.chooser.field.Text() != "bad" || w.CloseApproved || w.confirmClose || s.Dirty() {
					t.Fatal("invalid length must remain available for correction")
				}
				return
			}
			if via == "cancel" {
				if !w.CloseApproved || w.confirmClose || s.Dirty() {
					t.Fatal("Cancel should keep the saved length")
				}
				return
			}
			if !w.confirmClose || w.CloseApproved || !s.Dirty() || w.chooser != nil {
				t.Fatal("missed the final instrument edit")
			}
			w.activate(t, "quit.save")
			w.finishFile(t)
			disk, err := storage.Load(s.Path, s.Kit)
			if err != nil || !w.CloseApproved || s.Dirty() {
				t.Fatal("failed to save on quit", err)
			}
			got := disk.Tracks[0]
			switch via {
			case "Apply":
				if got.Name() != "High ride" {
					t.Fatal(got.Name())
				}
			case "Return":
				if got.Sound.Name != "Dark" {
					t.Fatal(got.Sound.Name)
				}
			default:
				if got.Sound.Knobs.Seconds != 1.738 {
					t.Fatal(got.Sound.Knobs.Seconds)
				}
			}
		})
	}
}

func TestRecordingBeforeQuit(t *testing.T) {
	w := window(t, 1200, 820)
	path := filepath.Join(t.TempDir(), "Ride.wav")
	writeRecording(t, path)
	w.activate(t, "1/sound")
	w.activate(t, "1/load")
	w.typeText(t, &w.dialog.path, path)
	w.controls["file.submit"].Click()
	w.WindowClose()
	w.frame()
	if !w.confirmClose || w.CloseApproved || w.session.Editor.Pattern().Tracks[0].File != path {
		t.Fatal("Quit overlooked the recording")
	}
}

func TestKnobPrecisionOnQuit(t *testing.T) {
	w := savedRide(t)
	s := w.session
	knob := fmt.Sprintf("1/make/%d/seconds/value", s.Editor.Pattern().Tracks[0].Sound.ID)
	w.activate(t, knob)
	w.inputChoice(t, "1.73867")
	w.shortcut("S", key.ModShortcut)
	w.finishFile(t)
	w.activate(t, knob)
	w.shortcut(key.NameReturn, 0)
	w.activate(t, knob)
	w.WindowClose()
	w.frame()
	disk, err := storage.Load(s.Path, s.Kit)
	if err != nil || disk.Tracks[0].Sound.Knobs.Seconds != 1.73867 {
		t.Fatal("expected the typed length on disk", err)
	}
	if !w.CloseApproved || s.Dirty() || s.Editor.Pattern().Tracks[0].Sound.Knobs.Seconds != disk.Tracks[0].Sound.Knobs.Seconds {
		t.Fatal("accepting the displayed value rounded the saved length")
	}
}
