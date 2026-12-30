package ui

import (
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

// Mute, Open and another click on the same Mute button can all
// arrive before the first redraw. Only the first click may edit.
func TestClicksAroundOpen(t *testing.T) {
	for _, via := range []string{"mouse", "shortcut", "reader", "selection"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1200, 1020)
			w.EnableAccess(via == "reader" || via == "selection")
			w.NativePanels(true)
			w.frame()
			want := w.session.Editor.Pattern().Clone()
			if via == "selection" {
				w.activate(t, "1/sound")
				w.replaceRide(t)
				want.Tracks[0].Type("g")
			}
			w.tapLabel(t, "Track 1 mute")
			want.Tracks[0].Muted = true
			if via == "selection" {
				w.frame()
			}
			switch via {
			case "shortcut", "selection":
				w.queueShortcut("O", key.ModShortcut)
			case "reader":
				w.readerText(AccessAction{ID: w.accessItem(t, "button", "Open pattern").ID, Action: "press"})
			default:
				w.tapLabel(t, "Open pattern")
			}
			w.tapLabel(t, "Track 1 mute")
			w.tapLabel(t, "Faster")
			for range 8 {
				w.frame()
			}
			panel, ok := w.TakePanel()
			if !ok || !panel.Open {
				t.Fatal("missing Open sheet")
			}
			w.AnswerPanel(panel.ID, "", nil)
			w.frame()
			if !w.session.Editor.Pattern().Equal(want) {
				t.Fatal("Open lost the first click or accepted a later one")
			}
			w.shortcut("Z", key.ModShortcut)
			want.Tracks[0].Muted = false
			if !w.session.Editor.Pattern().Equal(want) {
				t.Fatal("Undo should restore just Mute")
			}
		})
	}
}

func TestClicksDuringFileRequest(t *testing.T) {
	for _, via := range []string{"button", "key", "reader", "waiting for reader"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.EnableAccess(true)
			w.NativePanels(true)
			w.frame()
			want := w.session.Editor.Pattern().Clone()
			w.readerText(AccessAction{ID: w.accessItem(t, "slider", "Track 1 volume").ID, Action: "decrement"})
			want.Tracks[0].Volume--
			switch via {
			case "key":
				w.queueShortcut("O", key.ModShortcut)
			case "reader":
				w.readerText(AccessAction{ID: w.accessItem(t, "button", "Open pattern").ID, Action: "press"})
			default:
				w.tapLabel(t, "Open pattern")
			}
			if via == "waiting for reader" {
				w.frame()
			}
			w.tapLabel(t, "Track 1 volume")
			w.tapLabel(t, "Play")
			w.tapLabel(t, "Track 1 step 1:")
			for range 8 {
				w.frame()
			}
			panel, ok := w.TakePanel()
			if !ok || !panel.Open || w.session.WantPlay || !w.session.Editor.Pattern().Equal(want) {
				t.Fatal("a covered control took a click")
			}
		})
	}
}

// In the toolbar, Open comes first. The drummer clicks Export first.
func TestFirstFileClick(t *testing.T) {
	w := window(t, 1200, 820)
	w.NativePanels(true)
	w.frame()
	w.tapLabel(t, "Export WAV, MIDI or SVG overview")
	w.tapLabel(t, "Open pattern")
	w.frame()
	if w.dialog == nil || !w.dialog.formats {
		t.Fatal("expected a choice of formats")
	}
	if _, ok := w.TakePanel(); ok {
		t.Fatal("a second click opened a sheet")
	}
}

func TestClickAfterEarlyFilename(t *testing.T) {
	for _, via := range []string{"click tempo", "click tempo then key", "typing", "shortcut"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 1200, 1020)
			want := w.session.Editor.Pattern().Clone()
			typeText := w.typeBeforeRedraw()
			if strings.HasPrefix(via, "click tempo") {
				w.tapLabel(t, "Master tempo")
				typeText("97")
				want.BPM = 97
			} else if via == "typing" {
				w.activate(t, "1/sound")
				w.tapLabel(t, "Track 1 notation")
				w.frame()
				w.frame()
				w.shortcut("A", key.ModShortcut)
				typeText = w.typeBeforeRedraw()
				typeText("g")
				want.Tracks[0].Type("g")
			}
			if via == "click tempo" {
				w.tapLabel(t, "Save pattern")
			} else {
				w.queueShortcut("S", key.ModShortcut)
			}
			typeText("kit4")
			w.tapLabel(t, "Track 1 mute")
			for range 4 {
				w.frame()
			}
			if !w.session.Editor.Pattern().Equal(want) || w.dialog == nil || !strings.HasSuffix(w.dialog.path.Text(), "kit4") {
				t.Fatal("filename and pattern edits crossed")
			}
		})
	}
}

func TestFilePressAndCancel(t *testing.T) {
	for _, press := range []string{"held", "cancelled", "Stop"} {
		t.Run(press, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.NativePanels(true)
			w.frame()
			if press == "Stop" {
				w.shortcut(key.NameSpace, 0)
				if !w.session.WantPlay {
					t.Fatal("expected playback")
				}
			}
			b := w.findLabel(t, "Open pattern").Bounds
			pt := b.Min.Add(b.Max).Div(2)
			pos := f32.Pt(float32(pt.X), float32(pt.Y))
			w.router.Queue(
				pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: pos},
				pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary})
			w.frame()
			if w.dialog != nil {
				t.Fatal("sheet opened on press")
			}
			if press == "cancelled" {
				pos = f32.Pt(10, 10)
				w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: pos, Buttons: pointer.ButtonPrimary})
			}
			w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos})
			if press == "Stop" {
				w.tapLabel(t, "Stop")
			} else {
				w.tapLabel(t, "Track 1 mute")
			}
			w.frame()
			panel, opened := w.TakePanel()
			cancelled := press == "cancelled"
			if opened == cancelled {
				t.Fatal("wrong response to release")
			}
			if opened {
				w.AnswerPanel(panel.ID, "", nil)
			}
			w.frame()
			if w.session.WantPlay || w.session.Editor.Pattern().Tracks[0].Muted != cancelled {
				t.Fatal("unexpected Mute or lost Stop")
			}
		})
	}
}

func TestActivateFileButton(t *testing.T) {
	for _, name := range []key.Name{key.NameReturn, key.NameSpace} {
		t.Run(string(name), func(t *testing.T) {
			w := window(t, 1200, 820)
			w.focusButton(t, "open")
			w.queueShortcut(name, 0)
			w.typeBeforeRedraw()("kit4")
			w.tapLabel(t, "Track 1 mute")
			for range 4 {
				w.frame()
			}
			if w.dialog == nil || !strings.HasSuffix(w.dialog.path.Text(), "kit4") || w.session.Dirty() {
				t.Fatal("Open lost the filename or accepted Mute")
			}
			w.shortcut(key.NameEscape, 0)
			w.wantFocus(t, "open")
		})
	}
}

func TestClickNotationBeforeFileShortcut(t *testing.T) {
	for _, mode := range []string{"portable", "native", "already editing"} {
		t.Run(mode, func(t *testing.T) {
			w := window(t, 1200, 1020)
			w.NativePanels(mode == "native")
			w.activate(t, "1/sound")
			b := w.findLabel(t, "Track 1 notation").Bounds
			if mode == "already editing" {
				w.click(b.Min.X+4, b.Min.Y+4, pointer.ButtonPrimary)
			}
			w.queueClick(b.Max.X-2, (b.Min.Y+b.Max.Y)/2, pointer.ButtonPrimary, 0)
			typeText := w.typeBeforeRedraw()
			typeText("g")
			w.queueShortcut("O", key.ModShortcut)
			typeText("kit4")
			w.tapLabel(t, "Track 1 step 1:")
			for range 5 {
				w.frame()
			}
			if w.dialog == nil || w.dialog.action != openFile || (!w.dialog.native && !strings.HasSuffix(w.dialog.path.Text(), "kit4")) {
				t.Fatal("missing Open or wrong filename")
			}
			if got := w.session.Editor.Pattern().Tracks[0].Notation(); got != "X.x.x..g" {
				t.Fatal("wrong ride after Open", got)
			}
			if mode == "native" {
				panel, ok := w.TakePanel()
				if !ok || !panel.Open {
					t.Fatal("missing sheet")
				}
				w.AnswerPanel(panel.ID, "", nil)
				w.frame()
			} else {
				w.shortcut(key.NameEscape, 0)
			}
			w.shortcut("Z", key.ModShortcut)
			if w.session.Dirty() {
				t.Fatal("Undo should restore the original ride")
			}
		})
	}
}
