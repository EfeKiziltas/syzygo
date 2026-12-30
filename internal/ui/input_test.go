package ui

import (
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) numberText(t *testing.T, id, text string) {
	t.Helper()
	w.activate(t, id)
	if w.number == nil || w.number.id != id {
		t.Fatal("numeric field did not open", id)
	}
	w.typeText(t, &w.number.field, text)
	w.shortcut(key.NameReturn, 0)
	if w.number != nil {
		t.Fatal("numeric field still open", id)
	}
}

func TestFocusedQuantityOpensForTyping(t *testing.T) {
	w := window(t, 820, 480)
	w.router.Source().Execute(key.FocusCmd{Tag: &w.controls["tempo"].Clickable})
	w.frame()
	w.shortcut(key.NameReturn, 0)
	if w.number == nil || !w.router.Source().Focused(&w.number.field) {
		t.Fatal("Return failed to move focus from the number to its text field")
	}
	w.typeText(t, &w.number.field, "121")
	w.shortcut(key.NameReturn, 0)
	if w.number != nil || w.session.Editor.Pattern().BPM != 121 {
		t.Fatal("lost typed tempo")
	}
}

// A digit can arrive before the first redraw of the new field. Its
// replacement range still describes whatever had focus before the click.
func TestOpenNumberAndType(t *testing.T) {
	for _, start := range []string{"idle", "notation", "last note", "volume", "nudge", "play", "Return", "Space", "reader", "immediate reader"} {
		t.Run(start, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			notes, volume := "X.x.x..", 80
			switch start {
			case "notation", "last note":
				w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
				w.shortcut("A", key.ModShortcut)
			case "volume":
				w.activate(t, "1/volume/value")
			case "nudge":
				w.focusButton(t, "1/volume/value")
				w.queueShortcut(key.NameDownArrow, 0)
				volume--
			case "play":
				w.focusButton(t, "play")
			case "Return", "Space", "reader", "immediate reader":
				w.focusButton(t, "tempo")
			}
			previous := w.router.EditorState().Selection.Range
			typeText := func(text string) {
				at := min(previous.Start, previous.End) + len(text)
				w.router.Queue(key.EditEvent{Range: previous, Text: text},
					key.SelectionEvent{Start: at, End: at})
				previous = key.Range{Start: at, End: at}
			}
			if start == "last note" {
				w.shortcut(key.NameEnd, 0)
				previous = w.router.EditorState().Selection.Range
				typeText("g")
				notes += "g"
			}
			tempo := w.accessItem(t, "slider", "Master tempo")
			switch start {
			case "Return":
				w.queueShortcut(key.NameReturn, 0)
			case "Space":
				w.queueShortcut(key.NameSpace, 0)
			case "reader", "immediate reader":
				w.QueueAccess(AccessAction{ID: tempo.ID, Action: "press"})
				if start == "reader" {
					w.frame() // Deliver the reader's press to the number.
				}
			default:
				mid := tempo.Bounds.Min.Add(tempo.Bounds.Max).Div(2)
				w.queueClick(mid.X, mid.Y, pointer.ButtonPrimary, 0)
			}
			typeText("127")
			w.frame()
			w.frame()
			check := func(bpm int, value string, selection TextRange) {
				t.Helper()
				p := w.session.Editor.Pattern()
				f := w.accessItem(t, "editor", "Master tempo")
				if !f.Focused || f.Value != value || f.Selection != selection || p.BPM != bpm {
					t.Fatal("tempo", f.Focused, f.Value, f.Selection, p.BPM)
				}
				row := p.Tracks[0]
				if row.Notation() != notes || row.Volume != volume || w.session.WantPlay {
					t.Fatal("previous control", row.Notation(), row.Volume, w.session.WantPlay)
				}
			}
			check(127, "127", TextRange{3, 3})
			w.shortcut("Z", key.ModShortcut)
			check(100, "100", TextRange{0, 3})
		})
	}
}

func TestReaderTempoBeforeDigits(t *testing.T) {
	for _, action := range []string{"Undo", "Tab", "Escape", "correct"} {
		t.Run(action, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.frame()
			tempo := w.accessItem(t, "slider", "Master tempo")
			w.QueueAccess(AccessAction{ID: tempo.ID, Action: "press"})
			// A redraw between digits must not split one Undo step.
			if action == "Undo" {
				w.insertRune('1')
				w.frame()
				r := w.router.EditorState().Selection.Range
				at := min(r.Start, r.End) + 2
				w.router.Queue(key.EditEvent{Range: r, Text: "27"}, key.SelectionEvent{Start: at, End: at})
			} else {
				w.router.Queue(key.EditEvent{Text: "127"}, key.SelectionEvent{Start: 3, End: 3})
			}
			want := 127
			switch action {
			case "Undo":
				w.queueShortcut("Z", key.ModShortcut)
				want = 100
			case "Tab":
				w.queueShortcut(key.NameTab, 0)
			case "Escape":
				w.queueShortcut(key.NameEscape, 0)
			case "correct":
				w.queueShortcut(key.NameLeftArrow, 0)
				w.queueShortcut(key.NameDeleteBackward, 0)
				w.router.Queue(key.EditEvent{Range: key.Range{Start: 3, End: 3}, Text: "3"},
					key.SelectionEvent{Start: 4, End: 4})
				w.queueShortcut(key.NameReturn, 0)
				want = 137
			}
			for range 4 {
				w.frame()
			}
			if got := w.session.Editor.Pattern().BPM; got != want || w.session.WantPlay {
				t.Fatal("tempo or playback", got, w.session.WantPlay)
			}
			if action == "Undo" {
				f := w.accessItem(t, "editor", "Master tempo")
				if !f.Focused || f.Value != "100" || f.Selection != (TextRange{0, 3}) {
					t.Fatal("Undo did not select 100", f)
				}
			} else if w.number != nil {
				t.Fatal("tempo still open")
			} else if action == "Tab" {
				w.wantFocus(t, "Slower")
			} else if !w.router.Source().Focused(idleInput{}) {
				t.Fatal("window shortcuts still unavailable")
			}
		})
	}
}

func TestCommandsOnOpeningNumber(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	w.focusButton(t, "tempo")
	// The first arrow changes tempo. The second moves the caret.
	w.queueShortcut(key.NameDownArrow, 0)
	w.queueShortcut(key.NameReturn, 0)
	w.router.Queue(key.EditEvent{Text: "127"}, key.SelectionEvent{Start: 3, End: 3})
	w.queueShortcut(key.NameLeftArrow, 0)
	w.queueShortcut(key.NameDeleteBackward, 0)
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 3, End: 3}, Text: "3"},
		key.SelectionEvent{Start: 4, End: 4})
	w.queueShortcut(key.NameReturn, 0)
	w.frame()
	w.frame()
	if bpm := w.session.Editor.Pattern().BPM; bpm != 137 || w.number != nil || w.session.WantPlay {
		t.Fatal("expected 137 BPM and a closed field", bpm, w.number != nil, w.session.WantPlay)
	}
	w.shortcut("Z", key.ModShortcut)
	if bpm := w.session.Editor.Pattern().BPM; bpm != 99 {
		t.Fatal("the earlier arrow belongs to its own edit", bpm)
	}
}

func TestNumberFields(t *testing.T) {
	w := window(t, 820, 1120)
	s := w.session
	w.activate(t, "1/sound")
	w.activate(t, "1/own")
	w.activate(t, "1/Tuplet")
	w.activate(t, "master.eq")
	for _, test := range []struct{ id, value string }{
		{"1/bpm/value", "207"}, {"1/tsteps/value", "11"}, {"1/tbeats/value", "7"},
		{"1/length/value", "15"}, {"1/volume/value", "64"}, {"master.gain/value", "81"},
		{"1.eq0/value", "-12"}, {"1.eq1/value", "5"}, {"1.eq2/value", "12"},
		{"0.eq0/value", "-8"}, {"0.eq2/value", "3"},
		{"1/tsteps/value", "33"}, {"1.eq2/value", "-13"}, {"1/length/value", "0"}, {"1/volume/value", "101"},
	} {
		w.numberText(t, test.id, test.value)
	}
	p := s.Editor.Pattern()
	row := p.Tracks[0]
	if row.OwnBPM != 207 || row.Grid.Steps != 11 || row.Grid.Beats != 7 || len(row.Cell) != 15 || row.Volume != 64 || p.Master.Volume != 81 || row.EQ != [3]int{-12, 5, 12} || p.Master.EQ != [3]int{-8, 0, 3} {
		t.Fatal("numeric edit", row, p.Master)
	}
	w.activate(t, "1/close")
	w.activate(t, "master.eq")
	w.activate(t, "metro")
	w.numberText(t, "click.bar/value", "11")
	w.numberText(t, "click.vol/value", "26")
	w.shortcut("Z", key.ModShortcut)
	if s.Practice.BeatsPerBar != 11 || s.Practice.Volume != 26 || s.Editor.Pattern().Master.EQ != [3]int{-8, 0, 0} {
		t.Fatal("practice changed pattern history")
	}
	w.activate(t, "1/sound")
	w.activate(t, "flat1")
	w.activate(t, "master.eq")
	w.activate(t, "flat0")
	p = s.Editor.Pattern()
	if p.Tracks[0].EQ != [3]int{} || p.Master.EQ != [3]int{} {
		t.Fatal("EQ reset")
	}
}

func TestGroupedTyping(t *testing.T) {
	for _, id := range []string{"tempo", "notation"} {
		t.Run(id, func(t *testing.T) {
			w := window(t, 1200, 820)
			e := w.session.Editor
			var field *widget.Editor
			var first, second, third string
			if id == "tempo" {
				w.activate(t, "tempo")
				field = &w.number.field
				first, second, third = "82", "83", "92"
			} else {
				w.activate(t, "1/sound")
				field = &w.rows[1].notation
				w.router.Source().Execute(key.FocusCmd{Tag: field})
				w.frame()
				first, second, third = "x", "xX", "xxg"
			}
			w.typeText(t, field, first)
			w.now = w.now.Add(800 * time.Millisecond)
			w.typeText(t, field, second)
			p := e.Pattern()
			w.now = w.now.Add(time.Second)
			w.typeText(t, field, third)
			w.shortcut(key.NameEscape, 0)
			w.activate(t, "1/mute")
			w.shortcut("Z", key.ModShortcut)
			if e.Pattern().Tracks[0].Muted || e.Pattern().Equal(p) {
				t.Fatal("click was grouped with typing")
			}
			w.shortcut("Z", key.ModShortcut)
			if !e.Pattern().Equal(p) {
				t.Fatal("pause did not split typing", e.Pattern())
			}
			w.shortcut("Z", key.ModShortcut)
			if w.session.Dirty() || e.CanUndo() {
				t.Fatal("continuous typing split")
			}
		})
	}
}

func TestHeldNudge(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	for _, tag := range []any{&w.sliders["1/volume"].tag, &w.controls["1/volume/value"].Clickable} {
		w.router.Source().Execute(key.FocusCmd{Tag: tag})
		w.frame()
		for range 4 {
			w.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
			w.frame()
		}
		w.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Release})
		w.frame()
		if e.Pattern().Tracks[0].Volume != 76 {
			t.Fatal("held nudge", e.Pattern().Tracks[0].Volume)
		}
		w.shortcut(key.NameUpArrow, 0)
		w.shortcut("Z", key.ModShortcut)
		if e.Pattern().Tracks[0].Volume != 76 {
			t.Fatal("separate key merged")
		}
		w.shortcut("Z", key.ModShortcut)
		if w.session.Dirty() || e.CanUndo() {
			t.Fatal("held nudge split")
		}
	}
}

func TestLastEditBeforeCommand(t *testing.T) {
	for _, action := range []string{"save", "save then quit", "undo", "toolbar undo", "quit", "shortcut quit", "close"} {
		t.Run(action, func(t *testing.T) {
			w := window(t, 1200, 820)
			s := w.session
			s.Path = filepath.Join(t.TempDir(), "groove.json")
			if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
				t.Fatal(err)
			}
			if action == "undo" || action == "toolbar undo" {
				w.activate(t, "2/solo") // The displayed Undo already has a target.
			}
			// A quick tap can arrive entirely between two frames.
			pos := f32.Pt(279, 203)
			w.router.Queue(
				pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary},
				pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos})
			switch action {
			case "save then quit":
				w.controls["save"].Click()
				w.menu("quit")
			case "shortcut quit":
				w.shortcut("Q", key.ModShortcut)
			case "close":
				w.WindowClose()
				w.frame()
			case "toolbar undo":
				w.activate(t, "undo")
			default:
				w.menu(action)
			}
			w.finishFile(t)
			p := s.Editor.Pattern()
			switch action {
			case "undo", "toolbar undo":
				if p.Tracks[0].Cell != "X.x.x.." || !p.Tracks[1].Solo || !s.Editor.CanRedo() {
					t.Fatal("Undo missed the pad or reverted Solo", p.Tracks[0].Cell, p.Tracks[1].Solo)
				}
			case "save", "save then quit":
				saved, err := storage.Load(s.Path, s.Kit)
				if err != nil || !saved.Equal(p) || p.Tracks[0].Cell != "g.x.x.." || s.Dirty() || w.CloseApproved != (action == "save then quit") {
					t.Fatal("did not save the changed pad", err, p.Tracks[0].Cell, s.Dirty(), w.CloseApproved)
				}
			default:
				if w.CloseApproved || !w.confirmClose || p.Tracks[0].Cell != "g.x.x.." {
					t.Fatal("did not ask about the changed pad")
				}
			}
		})
	}
}

func TestLastEditBeforeAction(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	s.Attach(new(app.Library))
	s.Path = filepath.Join(t.TempDir(), "groove.json")
	if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	w.activate(t, "tempo")
	w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "137"})
	w.click(990, 24, pointer.ButtonPrimary)
	w.finishFile(t)
	checkFile := func(gain int) {
		p, err := storage.Load(s.Path, s.Kit)
		if err != nil || p.BPM != 137 || p.Tracks[0].Volume != gain || s.Dirty() {
			t.Fatal("saved the wrong snapshot", p.BPM, p.Tracks[0].Volume, "want", gain, "dirty", s.Dirty(), err)
		}
	}
	checkFile(80)
	w.activate(t, "dismiss.Action")
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: f32.Pt(1060, 203)})
	w.frame()
	if !w.sliders["1/volume"].Dragging() {
		t.Fatal("missed slider")
	}
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: f32.Pt(1043, 203)})
	w.activate(t, "save")
	w.finishFile(t)
	checkFile(50)
	if !s.Editor.Undo() || s.Editor.Pattern().Tracks[0].Volume != 80 {
		t.Fatal("slider gesture split")
	}
	w.activate(t, "1/sound")
	field := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: field})
	w.frame()
	w.router.Queue(key.EditEvent{Range: key.Range{End: field.Len()}, Text: "xx.gg"})
	w.activate(t, "play")
	s.Player.Render(make([]float32, 256))
	if s.Player.State().Plan.Parts[0].Cell != "xx.gg" {
		t.Fatal("lost the final stroke")
	}
	w.router.Queue(key.EditEvent{Range: key.Range{End: field.Len()}, Text: "x.g"})
	w.shortcut("Q", key.ModShortcut)
	if !w.confirmClose || s.Editor.Pattern().Tracks[0].Cell != "x.g" {
		t.Fatal("lost edit before Quit")
	}
}

func TestAdjustAfterIncompleteNumber(t *testing.T) {
	w := window(t, 1200, 820)
	w.activate(t, "tempo")
	w.typeText(t, &w.number.field, "9")
	w.click(346, 84, pointer.ButtonPrimary)
	if got := w.session.Editor.Pattern().BPM; got != 101 || w.number != nil {
		t.Fatal("closing the incomplete field reversed the increase", got)
	}
	w.activate(t, "1/volume/value")
	w.typeText(t, &w.number.field, "999")
	w.click(1043, 203, pointer.ButtonPrimary)
	if got := w.session.Editor.Pattern().Tracks[0].Volume; got != 50 || w.number != nil {
		t.Fatal("closing the incomplete field reversed the fader", got)
	}
}

// A window can draw between the 1 and the 2. Keep the notes that
// temporarily fall outside the shortened part until the edit ends.
func TestTypingLength(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	original := e.Pattern()
	w.activate(t, "1/length/value")
	check := func(want music.Cell) {
		t.Helper()
		if got := e.Pattern().Tracks[0].Cell; got != want {
			t.Fatalf("part %q, want %q", got, want)
		}
	}
	for i, digit := range []string{"1", "2"} {
		r := w.router.EditorState().Selection.Range
		w.router.Queue(key.EditEvent{Range: r, Text: digit}, key.SelectionEvent{Start: i + 1, End: i + 1})
		w.frame()
		if i == 0 {
			check("X")
		}
	}
	check("X.x.x.......")
	w.shortcut("Z", key.ModShortcut)
	if !e.Pattern().Equal(original) {
		t.Fatal("Undo restored the step count but lost the original notes", e.Pattern().Tracks[0].Cell)
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	check("X.x.x.......")
	w.typeText(t, &w.number.field, "2")
	check("X.")
	w.shortcut(key.NameReturn, 0)
	w.numberText(t, "1/length/value", "7")
	check("X......")
}

func TestDragLengthBack(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	original := e.Pattern()
	move := func(kind pointer.Kind, x float32, buttons pointer.Buttons) {
		w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: kind, Position: f32.Pt(x, 203), Buttons: buttons})
		w.frame()
	}
	move(pointer.Press, 733, pointer.ButtonPrimary)
	move(pointer.Move, 703, pointer.ButtonPrimary)
	if got := e.Pattern().Tracks[0].Cell; got != "X" {
		t.Fatal("expected a single accent halfway through the drag", got)
	}
	move(pointer.Release, 733, 0)
	w.frame()
	if !e.Pattern().Equal(original) || e.CanUndo() || w.session.Dirty() {
		t.Fatal("returning to seven should restore the part without a history entry", e.Pattern().Tracks[0].Cell)
	}
}

func TestNumericDragAndUndo(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	drag := func(start, end float32) {
		t.Helper()
		w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: f32.Pt(start, 85), Buttons: pointer.ButtonPrimary})
		w.frame()
		w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: f32.Pt((start+end)/2, 85), Buttons: pointer.ButtonPrimary})
		w.frame()
		w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: f32.Pt(end, 85)})
		w.frame()
		w.frame()
	}
	drag(225, 300)
	if e.Pattern().BPM != 115 || w.number != nil || w.edit.owner != nil {
		t.Fatal("drag opened field or lost release", e.Pattern().BPM, w.number)
	}
	drag(225, 195)
	if e.Pattern().BPM != 109 || w.number != nil {
		t.Fatal("second drag", e.Pattern().BPM)
	}
	w.shortcut("Z", key.ModShortcut)
	if e.Pattern().BPM != 115 {
		t.Fatal("merged drags")
	}
	w.shortcut("Z", key.ModShortcut)
	if e.CanUndo() || w.session.Dirty() {
		t.Fatal("drag split")
	}
	// A release can finish a drag instead of opening a text field.
	// Undo in the same frame still belongs to the pattern.
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: f32.Pt(225, 85), Buttons: pointer.ButtonPrimary})
	w.frame()
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: f32.Pt(300, 85)})
	w.shortcut("Z", key.ModShortcut)
	if e.Pattern().BPM != 100 || !e.CanRedo() || e.CanUndo() {
		t.Fatal("lost Undo on release", e.Pattern().BPM)
	}
	w.click(225, 85, pointer.ButtonPrimary)
	if w.number == nil {
		t.Fatal("fresh click did not select tempo")
	}
}

func TestTextUndoTakesPriority(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	w.activate(t, "2/mute")
	w.activate(t, "1/sound")
	field := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: field})
	w.frame()
	w.typeText(t, field, ".x")
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 2, End: 2}, Text: "g"})
	w.shortcut("Z", key.ModShortcut)
	if field.Text() != ".x" || e.Pattern().Tracks[0].Cell != ".x" || !e.Pattern().Tracks[1].Muted {
		t.Fatal("local undo", field.Text())
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if field.Text() != ".xg" || e.Pattern().Tracks[0].Cell != ".xg" {
		t.Fatal("local redo", field.Text())
	}
	w.shortcut(key.NameEscape, 0)
	w.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press}, key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Release}, key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press}, key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Release})
	w.frame()
	w.frame()
	if w.session.Dirty() || e.CanUndo() {
		t.Fatal("missed rapid undo", e.Pattern())
	}
}
