package ui

import (
	"errors"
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

func TestInstrumentWhileExporting(t *testing.T) {
	for _, finish := range []string{"apply", "cancel", "quit", "failure"} {
		t.Run(finish, func(t *testing.T) {
			w := savedRide(t)
			s := w.session
			p := s.Editor.Pattern()
			w.busy, w.working = true, wavFile
			w.frame()
			w.activate(t, "1/make/name")
			w.typeText(t, &w.chooser.field, "Small ride")
			switch finish {
			case "apply":
				w.activate(t, "choice/accept")
			case "cancel":
				w.shortcut(key.NameEscape, 0)
			case "quit":
				w.WindowClose()
				w.frame()
			}
			if !w.busy || w.CloseApproved || w.confirmClose || w.closePending != (finish == "quit") {
				t.Fatal("lost the export or the request to close")
			}
			if finish != "failure" && (w.chooser != nil || s.Dirty() != (finish != "cancel")) {
				t.Fatal("could not finish the edit whilst exporting")
			}
			result := fileResult{action: wavFile, p: p, path: filepath.Join(t.TempDir(), "Take.wav")}
			if finish == "failure" {
				result.err = errors.New("output failed")
				w.WindowClose()
			}
			w.jobs <- result
			w.frame()
			if finish == "failure" {
				if w.chooser == nil || w.chooser.field.Text() != "Small ride" || w.CloseApproved || w.confirmClose || w.closePending {
					t.Fatal("an export failure should keep the unfinished name and cancel Quit")
				}
				w.activate(t, "choice/accept")
				if w.dialog == nil || w.dialog.message != "output failed" || w.dialog.path.Text() != result.path {
					t.Fatal("lost the export retry")
				}
			}
			if finish != "cancel" && s.Editor.Pattern().Tracks[0].Name() != "Small ride" || w.confirmClose != (finish == "quit") || w.CloseApproved {
				t.Fatal("the completed job changed the edit or missed the save question")
			}
		})
	}
}

func TestWriteFailureWithQuit(t *testing.T) {
	for _, via := range []string{"key", "window", "waiting"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.busy, w.working = true, midiFile
			w.frame()
			switch via {
			case "key":
				w.queueShortcut("Q", key.ModShortcut)
			case "window":
				w.WindowClose()
			case "waiting":
				w.RequestClose()
			}
			w.jobs <- fileResult{action: midiFile, path: filepath.Join(t.TempDir(), "Take.mid"), err: errors.New("output failed")}
			w.frame()
			w.frame()
			if w.CloseApproved || w.confirmClose || w.closePending || w.dialog == nil || w.dialog.message != "output failed" {
				t.Fatal("Quit hid the failure")
			}
			w.shortcut(key.NameEscape, 0)
			w.shortcut("Q", key.ModShortcut)
			if !w.CloseApproved {
				t.Fatal("missed a fresh Quit")
			}
		})
	}
}

func TestInstrumentChoicesDuringSave(t *testing.T) {
	w := savedRide(t)
	w.activate(t, "2/sound")
	ride := w.session.Editor.Pattern().Tracks[0].Made
	w.shelf = storage.Shelf{ride}
	w.busy, w.working = true, saveFile
	w.frame()
	w.activate(t, "2/library")
	choice := fmt.Sprintf("choice/instrument/%d", ride.ID)
	check := func() {
		t.Helper()
		if !w.controls[choice].enabled || w.controls[choice+"/delete"].enabled || w.controls["choice/reload"].enabled {
			t.Fatal("only local choices should be available")
		}
	}
	check()
	w.jobs <- fileResult{action: saveFile, path: w.session.Path, err: errors.New("write failed")}
	w.frame()
	check()
	w.queueShortcut(key.NameEscape, 0)
	w.frame()
	if w.chooser != nil || w.dialog == nil || w.dialog.message != "write failed" || w.controls["play"].enabled {
		t.Fatal("Cancel exposed the pattern instead of the failed Save")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "2/library")
	if !w.controls[choice+"/delete"].enabled || !w.controls["choice/reload"].enabled {
		t.Fatal("the library stayed disabled after dismissing the failure")
	}
}
