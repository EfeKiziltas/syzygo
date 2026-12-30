package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
)

func TestFilenameAtSubmit(t *testing.T) {
	for _, via := range []string{"mouse", "Return", "keypad Enter", "reader", "paste then reader"} {
		t.Run(via, func(t *testing.T) {
			w := window(t, 820, 480)
			w.EnableAccess(true)
			w.saveStarter(t)
			dir := filepath.Dir(w.session.Path)
			first, later := filepath.Join(dir, "First.mid"), filepath.Join(dir, "Later.mid")
			w.ask(midiFile)
			w.frame()
			w.frame()
			w.shortcut("A", key.ModShortcut)
			if via == "paste then reader" {
				w.shortcut("V", key.ModShortcut)
				if !w.router.ClipboardRequested() {
					t.Fatal("missing paste request")
				}
				w.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
					return io.NopCloser(strings.NewReader(first))
				}})
			} else {
				w.typeBeforeRedraw()(first)
			}
			button := w.accessItem(t, "button", "Export")
			switch via {
			case "Return":
				w.queueShortcut(key.NameReturn, 0)
			case "keypad Enter":
				w.queueShortcut(key.NameEnter, 0)
			case "mouse":
				pt := button.Bounds.Min.Add(button.Bounds.Max).Div(2)
				w.queueClick(pt.X, pt.Y, pointer.ButtonPrimary, 0)
			default:
				w.readerText(AccessAction{ID: button.ID, Action: "press"})
			}
			// More text can reach the same field before the next layout.
			w.queueShortcut("A", key.ModShortcut)
			w.typeBeforeRedraw()(later)
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			if b, err := os.ReadFile(first); err != nil || !bytes.HasPrefix(b, []byte("MThd")) {
				t.Fatal("missing MIDI at the submitted path", err)
			}
			if _, err := os.Lstat(later); !os.IsNotExist(err) {
				t.Fatal("export followed later typing", err)
			}
		})
	}
}

func TestRejectedFilenameKeepsUndo(t *testing.T) {
	w := window(t, 820, 480)
	w.saveStarter(t)
	w.ask(midiFile)
	w.frame()
	w.frame()
	original := w.dialog.path.Text()
	w.shortcut("A", key.ModShortcut)
	name := filepath.Join(filepath.Dir(w.session.Path), "Wrong.wav")
	enter := w.typeBeforeRedraw()
	enter(name)
	w.queueShortcut(key.NameReturn, 0)
	enter(".mid")
	w.frame()
	w.frame()
	if w.dialog == nil || w.dialog.message == "" || w.dialog.path.Text() != name {
		t.Fatal("expected to correct the submitted name")
	}
	w.shortcut("Z", key.ModShortcut)
	if w.dialog == nil || w.dialog.path.Text() != original {
		t.Fatal("Undo did not restore the proposed filename")
	}
}

func TestPathBeforeFormat(t *testing.T) {
	w := window(t, 820, 480)
	w.saveStarter(t)
	w.ask(wavFile)
	w.frame()
	w.frame()
	w.shortcut("A", key.ModShortcut)
	dir := filepath.Dir(w.session.Path)
	w.typeBeforeRedraw()(filepath.Join(dir, "New name.wav"))
	w.tapLabel(t, "MIDI")
	w.frame()
	w.frame()
	if w.dialog == nil {
		t.Fatal("closed after changing format")
	}
	if w.dialog.action != midiFile || w.dialog.path.Text() != filepath.Join(dir, "New name.mid") {
		t.Fatal("format changed before the final filename", w.dialog.path.Text())
	}
}

func TestClickBetweenPathEdits(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.saveStarter(t)
	w.ask(midiFile)
	w.frame()
	w.frame()
	field := w.accessItem(t, "editor", "File path")
	dir := filepath.Dir(w.session.Path)
	set := func(name string) {
		w.readerText(AccessAction{ID: field.ID, Action: "set", Value: filepath.Join(dir, name)})
	}
	set("First.mid")
	b := w.accessItem(t, "button", "Export").Bounds
	pos := b.Min.Add(b.Max).Div(2)
	w.queueClick(pos.X, pos.Y, pointer.ButtonPrimary, 0)
	set("Later.mid")
	for range 8 {
		w.frame()
	}
	w.finishFile(t)
	files, err := filepath.Glob(filepath.Join(dir, "*.mid"))
	if err != nil || len(files) != 1 || filepath.Base(files[0]) != "First.mid" {
		t.Fatal("export used the wrong name", files, err)
	}
}

func TestEscapeAfterReaderPath(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.saveStarter(t)
	w.ask(midiFile)
	w.frame()
	w.frame()
	path := filepath.Join(filepath.Dir(w.session.Path), "Cancel.mid")
	field := w.accessItem(t, "editor", "File path")
	w.readerText(AccessAction{ID: field.ID, Action: "set", Value: path})
	w.queueShortcut(key.NameEscape, 0)
	for range 6 {
		w.frame()
	}
	w.finishFile(t)
	if _, err := os.Stat(path); !os.IsNotExist(err) || w.dialog != nil {
		t.Fatal("Escape should cancel the export", err)
	}
}

func TestClickReplaceAfterReaderRename(t *testing.T) {
	for _, focus := range []bool{false, true} {
		w := window(t, 820, 480)
		w.EnableAccess(true)
		w.NativePanels(true)
		dir := t.TempDir()
		path := filepath.Join(dir, "Original.json")
		copyPath := filepath.Join(dir, "Copy.json")
		if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		w.ask(saveFile)
		panel, ok := w.TakePanel()
		if !ok {
			t.Fatal("missing Save sheet")
		}
		// A file has appeared without an OS replacement decision.
		w.AnswerPanel(panel.ID, path, nil)
		w.finishFile(t)
		if !focus {
			w.router.Source().Execute(key.FocusCmd{})
			w.frame()
		}
		field := w.accessItem(t, "editor", "File path")
		w.readerText(AccessAction{ID: field.ID, Action: "set", Value: copyPath})
		w.tapLabel(t, "Replace")
		for range 6 {
			w.frame()
		}
		w.finishFile(t)
		if old, err := os.ReadFile(path); err != nil || string(old) != "original" {
			t.Fatal("replaced the old name", focus, err)
		}
		if _, err := os.Stat(copyPath); !os.IsNotExist(err) || w.dialog == nil || w.dialog.replace != nil || w.dialog.path.Text() != copyPath {
			t.Fatal("old Replace authorised the new name", focus, err)
		}
		save := w.accessItem(t, "button", "Save").Bounds
		pt := save.Min.Add(save.Max).Div(2)
		w.click(pt.X, pt.Y, pointer.ButtonPrimary)
		w.finishFile(t)
		if w.session.Path != copyPath {
			t.Fatal("fresh Save did not reach the copy", w.session.Path)
		}
	}
}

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
