package ui

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) accessItem(t *testing.T, role, prefix string) AccessItem {
	t.Helper()
	var match AccessItem
	for _, item := range w.access.items {
		if item.Role == role && strings.HasPrefix(item.Label, prefix) {
			if match.ID != 0 {
				t.Fatal("more than one occurrence", match, item)
			}
			match = item
		}
	}
	if match.ID == 0 {
		t.Fatal("missing", role, prefix)
	}
	return match
}

func (w *testWindow) assisted(id uint64, action, value string) {
	w.QueueAccess(AccessAction{ID: id, Action: action, Value: value})
	for range 3 {
		w.frame()
	}
}

// A reader can choose another control as soon as the focused Close
// button disappears. Inspect the first update, before the next redraw.
func TestReaderFocusOnClosingSettings(t *testing.T) {
	for _, size := range []image.Point{image.Pt(820, 480), image.Pt(1000, 736)} {
		for _, draft := range []string{"x?x", "X.g.x.."} {
			t.Run(size.String()+"/"+draft, func(t *testing.T) {
				w := window(t, size.X, size.Y)
				w.EnableAccess(true)
				w.frame()
				settings := w.accessItem(t, "button", "Track 1 settings")
				w.assisted(settings.ID, "focus", "")
				w.shortcut(key.NameReturn, 0)
				w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "set", draft)
				closeID := w.accessItem(t, "button", "Close track settings").ID
				w.assisted(closeID, "focus", "")
				w.TakeAccess()
				w.queueShortcut(key.NameReturn, 0)
				w.frame()
				update, ok := w.TakeAccess()
				if !ok || update.Partial || w.inspector != 0 {
					t.Fatal("expected a new accessibility layer without the inspector")
				}
				var focused uint64
				for _, item := range update.Items {
					if item.ID == closeID {
						t.Fatal("Close survived its inspector")
					}
					if item.Focused {
						focused = item.ID
					}
				}
				if focused != settings.ID {
					t.Fatalf("first update focused %d, want settings %d", focused, settings.ID)
				}
				w.wantFocus(t, "1/edit")
				if got := w.session.Editor.Pattern().Tracks[0].Notation(); got != draft {
					t.Fatal("lost the last edit", got)
				}
			})
		}
	}
}

func TestAccessibleControls(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	if update, ok := w.TakeAccess(); !ok || update.Partial || len(update.Items) == 0 {
		t.Fatal("empty tree")
	}
	w.frame()
	if _, changed := w.TakeAccess(); changed {
		t.Fatal("republished unchanged controls")
	}
	step := w.accessItem(t, "button", "Track 1 step 1:")
	if !step.Selected || !strings.Contains(step.Label, "accent") {
		t.Fatal("step state", step)
	}
	w.assisted(step.ID, "press", "")
	if got := w.session.Editor.Pattern().Tracks[0].Cell; got != "g.x.x.." {
		t.Fatal("step command", got)
	}
	mute := w.accessItem(t, "checkbox", "Track 1 mute")
	w.assisted(mute.ID, "press", "")
	if !w.accessItem(t, "checkbox", "Track 1 mute").Selected {
		t.Fatal("mute state")
	}
	tempo := w.accessItem(t, "slider", "Master tempo")
	if tempo.Value != "100 BPM" || tempo.Min >= 100 || tempo.Max <= 100 {
		t.Fatal(tempo)
	}
	w.assisted(tempo.ID, "increment", "")
	if w.session.Editor.Pattern().BPM != 101 {
		t.Fatal("increment")
	}
	w.assisted(tempo.ID, "set", "145")
	w.assisted(tempo.ID, "decrement", "")
	for _, s := range []string{"-10", "0", "NaN", "Inf", "99999", "x"} {
		w.assisted(tempo.ID, "set", s)
	}
	if w.session.Editor.Pattern().BPM != 144 {
		t.Fatal("incorrect value")
	}
	w.activate(t, "1/sound")
	field := w.accessItem(t, "editor", "Track 1 notation")
	w.assisted(field.ID, "set", "x?x")
	if row := w.session.Editor.Pattern().Tracks[0]; row.Error == "" || row.Cell != "g.x.x.." || row.Notation() != "x?x" {
		t.Fatal("lost draft", row)
	}
}

func TestReaderCanAdjustAfterUndo(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	tempo := w.accessItem(t, "slider", "Master tempo")
	check := func(want string) {
		t.Helper()
		got := w.accessItem(t, "slider", "Master tempo")
		if got.ID != tempo.ID || got.Value != want || !got.Focused {
			t.Fatalf("want the focused slider at %s, got %+v", want, got)
		}
	}
	w.assisted(tempo.ID, "increment", "")
	check("101 BPM")
	w.shortcut("Z", key.ModShortcut)
	check("100 BPM")
	w.assisted(tempo.ID, "increment", "")
	check("101 BPM")
	w.assisted(w.accessItem(t, "button", "Undo").ID, "press", "")
	if w.session.Dirty() || w.accessItem(t, "slider", "Master tempo").Value != "100 BPM" {
		t.Fatal("reader could not reverse the second adjustment")
	}
}

func TestReaderNotationHelpAndDraft(t *testing.T) {
	for _, size := range []image.Point{image.Pt(1000, 736), image.Pt(820, 480)} {
		t.Run(size.String(), func(t *testing.T) {
			w := window(t, size.X, size.Y)
			w.EnableAccess(true)
			w.frame()
			w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
			field := w.accessItem(t, "editor", "Track 1 notation")
			for _, symbol := range []string{"capital X", "lower-case x", "full stop"} {
				if !strings.Contains(field.Hint, symbol) {
					t.Errorf("missing %s from %q", symbol, field.Hint)
				}
			}
			w.assisted(field.ID, "set", "x?x")
			row := w.session.Editor.Pattern().Tracks[0]
			edited := w.accessItem(t, "editor", "Track 1 notation")
			if row.Error == "" || row.Cell != "X.x.x.." || edited.Value != "x?x" || !edited.Focused || !strings.Contains(edited.Hint, row.Error) {
				t.Fatal("lost draft or diagnostic", edited, row.Error)
			}
			warning := w.accessItem(t, "text", "Track 1 notation")
			if !strings.Contains(warning.Label, row.Error) || warning.CanPress || warning.Bounds.Min.Y < edited.Bounds.Max.Y {
				t.Fatal(warning)
			}
			w.assisted(w.accessItem(t, "button", "Close track settings").ID, "press", "")
			w.accessItem(t, "text", "Track 1 notation")
			if !w.accessItem(t, "button", "Track 1 settings").Focused {
				t.Fatal("lost the settings button on closing notation")
			}
			w.assisted(field.ID, "set", "xxx")
			if w.session.Editor.Pattern().Tracks[0].Notation() != "x?x" {
				t.Fatal("old field changed the draft")
			}
			w.assisted(w.accessItem(t, "button", "Undo").ID, "press", "")
			for _, item := range w.access.items {
				if strings.Contains(item.Label, row.Error) || strings.Contains(item.Hint, row.Error) {
					t.Fatal("obsolete warning after Undo", item)
				}
			}
			settings := w.accessItem(t, "button", "Track 1 settings")
			w.assisted(settings.ID, "press", "")
			reopened := w.accessItem(t, "editor", "Track 1 notation")
			if reopened.ID == field.ID || !w.accessItem(t, "button", "Track 1 settings").Focused {
				t.Fatal("expected keyboard focus on settings and a fresh field")
			}
			w.assisted(reopened.ID, "focus", "")
			active := w.accessItem(t, "editor", "Track 1 notation")
			if !active.Focused || !w.Menu().Text || active.Value != "X.x.x.." || active.Hint != field.Hint || w.session.Dirty() {
				t.Fatal("focus must leave the field ready to type without changing it", active)
			}
		})
	}
}

func TestReaderLongConflict(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	s := w.session
	// With the practice and EQ panels expanded only the first few
	// lines of a sixteen-track explanation fit under the heading.
	w.masterEQ = true
	s.Practice.Enabled = true
	for _, topic := range []string{"Session", "Recovery", "Settings", "Export"} {
		w.alerts.post(topic, failure, topic+" message")
	}
	for len(s.Editor.Pattern().Tracks) < document.MaxTracks {
		if !s.Editor.Add(s.Kit) {
			t.Fatal("cannot add track")
		}
	}
	s.Editor.Change(func(p *document.Pattern) {
		for i := range p.Tracks {
			p.Tracks[i].Switch(s.Kit[instrument.HiHat][2])
			p.Tracks[i].SetCell("XX")
		}
	})
	w.frame()
	w.frame()
	w.assisted(w.accessItem(t, "link", "Show the overview").ID, "press", "")
	if !strings.Contains(s.Advice.Steps, "Track 16 step 1") || s.Advice.Suggestion == "" {
		t.Fatal("expected a full explanation", s.Advice)
	}
	first := w.accessItem(t, "text", s.Advice.Reason)
	if !strings.Contains(first.Label, s.Advice.Steps+" "+s.Advice.Suggestion) ||
		first.Bounds.Max.Y != w.size.Y || first.CanPress {
		t.Fatal("missing or out-of-bounds description", first)
	}
	w.assisted(first.ID, "press", "")
	if s.Conflict != 0 || !w.accessItem(t, "button", "Cycle overview").Focused {
		t.Fatal("a paragraph took input")
	}
	w.assisted(w.accessItem(t, "button", "Next conflict").ID, "press", "")
	next := w.accessItem(t, "text", s.Advice.Reason)
	if next.ID != first.ID || !strings.Contains(next.Label, "Track 16 step 2") {
		t.Fatal("old conflict", next)
	}
	w.list.ScrollTo(0)
	w.frame()
	for _, item := range w.access.items {
		if item.ID == first.ID || strings.Contains(item.Label, s.Advice.Steps) {
			t.Fatal("explanation exposed outside the viewport")
		}
	}
}

func TestReaderTransportFocus(t *testing.T) {
	for _, name := range []string{"editor", "Sound Lab"} {
		t.Run(name, func(t *testing.T) {
			var w *testWindow
			if name == "editor" {
				w = window(t, 1000, 736)
				w.session.Attach(new(app.Library))
				w.focusButton(t, "metro")
			} else {
				w = labWindow(t)
			}
			w.EnableAccess(true)
			w.frame()
			button := func(name string) AccessItem { return w.accessItem(t, "button", name) }
			for _, name := range []string{"Play", "Stop"} {
				id := button(name).ID
				w.assisted(id, "press", "")
				want := "Play"
				if name == "Play" {
					want = "Stop"
				}
				if next := button(want); !next.Focused || next.ID == id {
					t.Fatal("expected a fresh focused button", next)
				}
				w.wantFocus(t, "play")
			}
		})
	}
}

func TestTransportFocusByInput(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	w.click(60, 82, pointer.ButtonPrimary)
	w.frame()
	if !w.Menu().Playing || w.focused {
		t.Fatal("pointer Play took keyboard focus")
	}
	w.shortcut(key.NameSpace, 0)
	if w.Menu().Playing || w.focused {
		t.Fatal("free Space did not stop")
	}
	w.focusButton(t, "metro")
	w.menu("play")
	w.wantFocus(t, "metro")
	w.focusButton(t, "play")
	w.shortcut(key.NameReturn, 0)
	w.wantFocus(t, "play")
	if w.Menu().Playing {
		t.Fatal("Enter did not stop")
	}
}

func TestReaderCountInAndBeat(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	s.Practice.Enabled = true
	s.Practice.BeatsPerBar = 4
	s.Practice.CountBars = 1
	w.activate(t, "play")
	w.accessItem(t, "text", "Waiting for playback")
	s.Player.Render(make([]float32, 256))
	w.frame()
	w.accessItem(t, "text", "Count-in 1")
	s.Player.ReportOutput(256, 512)
	s.Player.Render(make([]float32, 4*28800))
	w.frame()
	w.accessItem(t, "text", "Count-in 4")
	s.Player.Render(make([]float32, 256))
	w.frame()
	w.accessItem(t, "text", "Beat 1")
	w.activate(t, "play")
	for _, item := range w.access.items {
		if item.Role == "text" && (strings.HasPrefix(item.Label, "Count-in") || strings.HasPrefix(item.Label, "Beat ")) {
			t.Fatal("position stayed visible after Stop", item)
		}
	}
}

func TestTwoBarCount(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	s.Practice.Enabled = true
	s.Practice.BeatsPerBar, s.Practice.CountBars = 3, 2
	w.activate(t, "play")
	p := s.Player
	beat := make([]float32, 28800)
	p.Render(beat[:256])
	for _, want := range []string{
		"Count-in 1", "Count-in 2", "Count-in 3",
		"Count-in 1", "Count-in 2", "Count-in 3",
		"Beat 1", "Beat 2", "Beat 3", "Beat 4",
	} {
		p.ReportOutput(256, 256)
		w.frame()
		if got := w.accessItem(t, "text", want); got.Label != want || w.findLabel(t, want).Label != want {
			t.Fatal("the reader and clock must agree", want, got)
		}
		p.Render(beat)
	}
}

func TestReaderNumberLimits(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "slider", "Master tempo").ID, "press", "")
	field := w.accessItem(t, "editor", "Master tempo")
	if !strings.Contains(field.Hint, "20 to 400") {
		t.Fatal("missing range", field)
	}
	w.assisted(field.ID, "set", "401")
	if w.session.Editor.Pattern().BPM != 100 || !strings.Contains(w.accessItem(t, "editor", "Master tempo").Hint, "Outside") {
		t.Fatal("invalid tempo")
	}
	w.assisted(field.ID, "set", "101")
	if w.session.Editor.Pattern().BPM != 101 || w.accessItem(t, "editor", "Master tempo").Hint != field.Hint {
		t.Fatal("tempo correction")
	}
}

func TestReaderSelection(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
	field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
	id := field().ID
	w.assisted(id, "set", "x🥁X")
	draft := w.session.Editor.Pattern().Tracks[0]
	if draft.Error == "" || draft.Cell != "X.x.x.." {
		t.Fatal("invalid draft reached the player", draft)
	}
	selectDrum := AccessAction{ID: id, Action: "select", Before: "x🥁X", Selection: TextRange{1, 2}}
	replace := AccessAction{ID: id, Action: "replace", Before: "x🥁X", Selection: TextRange{1, 2}, Value: "."}
	w.TakeAccess()
	w.QueueAccess(selectDrum)
	w.frame()
	w.frame()
	if _, changed := w.TakeAccess(); !changed || field().Selection != selectDrum.Selection || !field().Focused {
		t.Fatal("selection not published", field())
	}
	for _, invalid := range []TextRange{{-1, 0}, {2, 1}, {0, 4}} {
		w.QueueAccess(AccessAction{ID: id, Action: "select", Before: "x🥁X", Selection: invalid})
	}
	w.frame()
	w.frame()
	if field().Selection != selectDrum.Selection {
		t.Fatal("invalid selection", field())
	}
	// Keyboard movement invalidates a delayed replacement.
	w.shortcut(key.NameLeftArrow, 0)
	w.QueueAccess(replace)
	w.frame()
	w.frame()
	if field().Value != "x🥁X" || field().Selection.Start != field().Selection.End {
		t.Fatal("changed the wrong selection", field())
	}
	// All three commands arrive between frames. The press must wait
	// for the repaired notation to reach the document.
	w.QueueAccess(selectDrum)
	w.QueueAccess(replace)
	w.assisted(w.accessItem(t, "button", "Close track settings").ID, "press", "")
	if row := w.session.Editor.Pattern().Tracks[0]; row.Cell != "x.X" || row.Error != "" {
		t.Fatal("lost the selection edit", row)
	}
	w.QueueAccess(replace)
	w.assisted(w.accessItem(t, "button", "Undo").ID, "press", "")
	if w.session.Dirty() {
		t.Fatal("undo did not restore the starter")
	}
}

func TestReaderInsertAndDelete(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	w.assisted(w.accessItem(t, "slider", "Master tempo").ID, "press", "")
	tempo := func() AccessItem { return w.accessItem(t, "editor", "Master tempo") }
	f := tempo()
	if f.Selection != (TextRange{0, 3}) {
		t.Fatal("initial selection", f)
	}
	edit := func(before string, r TextRange, replacement string) {
		w.QueueAccess(AccessAction{ID: f.ID, Action: "select", Before: before, Selection: r})
		w.QueueAccess(AccessAction{ID: f.ID, Action: "replace", Before: before, Selection: r, Value: replacement})
		for range 3 {
			w.frame()
		}
	}
	edit("100", TextRange{0, 1}, "")
	if tempo().Value != "00" || w.session.Editor.Pattern().BPM != 100 {
		t.Fatal("invalid incomplete tempo", tempo())
	}
	edit("00", TextRange{0, 0}, "2")
	if tempo().Selection != (TextRange{1, 1}) || w.session.Editor.Pattern().BPM != 200 {
		t.Fatal("replacement caret", tempo())
	}
	edit("100", TextRange{1, 1}, "3")
	if tempo().Value != "200" || w.session.Editor.Pattern().BPM != 200 {
		t.Fatal("accepted a replacement based on old text", tempo())
	}
	w.shortcut("Z", key.ModShortcut)
	if f := tempo(); f.Value != "00" || f.Selection != (TextRange{0, 0}) {
		t.Fatal("Undo lost the insertion point before 2", f)
	}
	w.shortcut("Z", key.ModShortcut)
	if f := tempo(); f.Value != "100" || f.Selection != (TextRange{0, 1}) || !f.Focused {
		t.Fatal("Undo lost the removed digit", f)
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if f := tempo(); f.Value != "200" || f.Selection != (TextRange{1, 1}) {
		t.Fatal("Redo lost the caret", f)
	}
}

func TestReaderReturnsFromDialog(t *testing.T) {
	for _, control := range []string{"newInstrument", "1/make/name", "1/make/note", "lab/new", "lab/rename"} {
		t.Run(control, func(t *testing.T) {
			var w *testWindow
			if strings.HasPrefix(control, "lab/") {
				w = labWindow(t)
			} else {
				w = window(t, 1200, 1180)
				w.activate(t, "1/sound")
				w.activate(t, "1/ownSound")
			}
			w.EnableAccess(true)
			for _, escape := range []bool{false, true} {
				w.focusButton(t, "play")
				// The reader moves straight to the action, without a
				// separate request for keyboard focus before pressing.
				id := w.access.ids[&w.controls[control].Clickable]
				w.assisted(id, "press", "")
				cancel := w.accessItem(t, "button", "Cancel")
				if escape {
					w.shortcut(key.NameEscape, 0)
				} else {
					w.assisted(cancel.ID, "press", "")
				}
				w.frame()
				w.wantFocus(t, control)
				if w.chooser != nil || w.session.WantPlay {
					t.Fatal("dialog still open or playback started")
				}
			}
		})
	}
}

func TestReaderFileQuestionAndError(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.activate(t, "1/mute")
	w.ask(openFile)
	w.frame()
	w.accessItem(t, "text", "Opening a pattern discards")
	w.assisted(w.accessItem(t, "editor", "File path").ID, "set", filepath.Join(t.TempDir(), "song.wav"))
	w.assisted(w.accessItem(t, "button", "Discard and open").ID, "press", "")
	if w.dialog == nil || w.dialog.message == "" || w.busy || !w.session.Dirty() {
		t.Fatal("expected an extension error")
	}
	w.accessItem(t, "text", w.dialog.message)
	if path := w.accessItem(t, "editor", "File path"); path.Hint != w.dialog.message {
		t.Fatal("missing error", path)
	}
	w.assisted(w.accessItem(t, "button", "Cancel").ID, "press", "")
	if w.dialog != nil || !w.session.Dirty() {
		t.Fatal("lost unsaved changes")
	}
}

// Walk the same file and sequence as the Mac VoiceOver instructions.
// The router checks the commands and the text offered for speech.
func TestVoiceOverExample(t *testing.T) {
	path := filepath.Join("..", "..", "docs", "examples", "VoiceOver.json")
	for _, size := range []image.Point{image.Pt(1000, 736), image.Pt(820, 480)} {
		t.Run(size.String(), func(t *testing.T) {
			w := window(t, size.X, size.Y)
			p, err := storage.Load(path, w.session.Kit)
			if err != nil {
				t.Fatal(err)
			}
			w.EnableAccess(true)
			w.session.Open(p, path)
			w.frame()
			w.frame()
			if !w.accessItem(t, "button", "Track 1 step 1: accent").Selected {
				t.Fatal("first step not selected")
			}
			tempo := w.accessItem(t, "slider", "Master tempo")
			w.assisted(tempo.ID, "increment", "")
			if tempo.Value != "100 BPM" || w.accessItem(t, "slider", "Master tempo").Value != "101 BPM" {
				t.Fatal("tempo change")
			}
			w.assisted(w.accessItem(t, "button", "Undo").ID, "press", "")
			if w.session.Dirty() || w.accessItem(t, "slider", "Master tempo").Value != "100 BPM" {
				t.Fatal("Undo")
			}
			w.assisted(w.accessItem(t, "link", "Show the overview").ID, "press", "")
			if !w.accessItem(t, "button", "Cycle overview").Focused || len(w.session.Score.Conflicts) != 9 {
				t.Fatal("overview")
			}
			page := w.accessItem(t, "text", "Beats 1–14 of 42")
			index := w.accessItem(t, "text", "Conflict 1 of 9")
			if page.CanPress || index.CanPress {
				t.Fatal("position labels cannot take input")
			}
			note := w.accessItem(t, "text", "Beat 2 · Tracks 1, 2, 3 need more than two hands")
			for _, detail := range []string{"Track 1 step 5", "Track 2 step 1", "Track 3 step 5", "Choose the sound Pedal · Chick on track 2."} {
				if !strings.Contains(note.Label, detail) {
					t.Errorf("missing %q in %q", detail, note.Label)
				}
			}
			// Include a wrap in each direction. Check the first layout
			// that consumes the click, before a redraw can hide old text.
			for _, step := range []struct{ button, index, beats, beat string }{
				{"Previous conflict", "9", "29–42", "40"},
				{"Next conflict", "1", "1–14", "2"},
				{"Next conflict", "2", "1–14", "8"},
			} {
				id := w.accessItem(t, "button", step.button).ID
				w.QueueAccess(AccessAction{ID: id, Action: "press"})
				w.frame() // Deliver the reader action to Gio.
				w.frame() // Apply the click.
				w.accessItem(t, "text", "Beat "+step.beat+" · Tracks 1, 2, 3")
				if w.accessItem(t, "text", "Conflict "+step.index+" of 9").ID != index.ID ||
					w.accessItem(t, "text", "Beats "+step.beats+" of 42").ID != page.ID {
					t.Fatal("lost the position labels", step)
				}
			}
			old := w.accessItem(t, "button", "Next conflict")
			w.NativePanels(true)
			w.menu("open")
			panel, ok := w.TakePanel()
			if !ok || !panel.Open || len(w.access.items) != 0 {
				t.Fatal("expected only the Open sheet")
			}
			w.assisted(tempo.ID, "increment", "")
			w.AnswerPanel(panel.ID, "", nil)
			w.frame()
			if first := w.accessItem(t, "button", "Next conflict"); !first.Focused || first.ID == old.ID {
				t.Fatal("the first reader update after Cancel lost Next conflict")
			}
			w.assisted(old.ID, "press", "")
			next := w.accessItem(t, "button", "Next conflict")
			if !next.Focused || next.ID == old.ID || w.session.Conflict != 1 || w.session.Dirty() {
				t.Fatal("lost focus or accepted an old action after Cancel")
			}
			w.accessItem(t, "text", "Beat 8 · Tracks 1, 2, 3")
			bar := w.accessItem(t, "scrollbar", "Tracks and overview")
			if bar.Number <= 0 {
				t.Fatal("expected to have scrolled to the conflict", bar)
			}
			w.assisted(bar.ID, "set", "0")
			if bar = w.accessItem(t, "scrollbar", "Tracks and overview"); !bar.Focused || bar.Number != 0 {
				t.Fatal("did not return to top", bar)
			}
			position := w.accessItem(t, "slider", "Track 1 position")
			w.assisted(position.ID, "increment", "")
			moved := w.accessItem(t, "slider", "Track 2 position")
			if !moved.Focused || moved.ID != position.ID || moved.Value != "2 of 4" {
				t.Fatal("position", moved)
			}
			w.shortcut(key.NameUpArrow, 0)
			if w.session.Dirty() || !w.accessItem(t, "slider", "Track 1 position").Focused {
				t.Fatal("lost track or focus on keyboard move")
			}
		})
	}
}

func TestAssistedEditOrder(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	length := w.accessItem(t, "slider", "Track 1 length")
	tempo := w.accessItem(t, "slider", "Master tempo")
	// Deliver both changes in one frame in reverse layout order.
	w.QueueAccess(AccessAction{ID: length.ID, Action: "increment"})
	w.assisted(tempo.ID, "increment", "")
	e := w.session.Editor
	if p := e.Pattern(); p.BPM != 101 || len(p.Tracks[0].Cell) != 8 {
		t.Fatal("missed an action")
	}
	if !w.accessItem(t, "slider", "Master tempo").Focused {
		t.Error("focus did not follow the last action")
	}
	w.shortcut("Z", key.ModShortcut)
	if p := e.Pattern(); p.BPM != 100 || len(p.Tracks[0].Cell) != 8 {
		t.Error("Undo changed the wrong control")
	}
}

func TestAssistedVolumeOrder(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	fader := w.accessItem(t, "slider", "Track 1 volume")
	field := w.accessItem(t, "slider", "Edit Track 1 volume")
	if fader.CanPress || !field.CanPress || field.Value != fader.Value || field.ID == fader.ID {
		t.Fatal("expected a fader and its editable number")
	}
	slider, number := fader.ID, field.ID
	check := func(want int) {
		t.Helper()
		if got := w.session.Editor.Pattern().Tracks[0].Volume; got != want {
			t.Fatalf("volume is %d, want %d", got, want)
		}
	}
	check(80)
	w.QueueAccess(AccessAction{ID: slider, Action: "set", Value: "50"})
	w.assisted(number, "increment", "")
	check(51)
	w.shortcut("Z", key.ModShortcut)
	check(50)
	// A return to the original value is still an edit.
	w.QueueAccess(AccessAction{ID: number, Action: "set", Value: "30"})
	w.assisted(slider, "set", "50")
	check(50)
	w.shortcut("Z", key.ModShortcut)
	check(30)
}

func TestAssistedAdjustmentAfterLocalInput(t *testing.T) {
	w := window(t, 1200, 820)
	w.EnableAccess(true)
	w.frame()
	// Deliver both events between frames. The number and its fader must
	// already agree on the new level when the increment reaches either.
	adjust := func(label string, value int, pair ...string) {
		t.Helper()
		w.QueueAccess(AccessAction{ID: w.accessItem(t, "slider", label).ID, Action: "increment"})
		for _, want := range []int{value, value + 1} {
			w.frame()
			for _, name := range append(pair, label) {
				if got := w.accessItem(t, "slider", name).Number; got != float64(want) {
					t.Fatalf("%s reported %g, want %d", name, got, want)
				}
			}
		}
	}
	const fader, field = "Track 1 volume", "Edit Track 1 volume"
	pos := f32.Pt(1043, 203)
	w.router.Queue(
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary},
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos})
	adjust(field, 50, fader)
	w.shortcut("Z", key.ModShortcut)
	if got := w.session.Editor.Pattern().Tracks[0].Volume; got != 50 {
		t.Fatal("Undo also reversed the mouse click", got)
	}
	w.focusButton(t, "1/volume/value")
	w.router.Queue(key.Event{Name: key.NameUpArrow, State: key.Press}, key.Event{Name: key.NameUpArrow, State: key.Release})
	adjust(fader, 51, field)

	w.controls["Slower"].Click()
	adjust("Master tempo", 99)
	w.controls["1/length/plus"].Click()
	adjust("Track 1 length", 8)
	w.activate(t, "master.eq")
	w.assisted(w.accessItem(t, "slider", "Master Mid").ID, "set", "7")
	w.controls["flat0"].Click()
	adjust("Master Mid", 0, "Edit Master Mid")
	w.shortcut("Z", key.ModShortcut)
	if got := w.session.Editor.Pattern().Master.EQ[1]; got != 0 {
		t.Fatal("Undo also reversed Reset", got)
	}
}

func TestAssistedTextThenPress(t *testing.T) {
	w := window(t, 1200, 880)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	field := w.accessItem(t, "editor", "Track 1 notation")
	mute := w.accessItem(t, "checkbox", "Track 2 mute")
	w.QueueAccess(AccessAction{ID: field.ID, Action: "set", Value: "xx.g"})
	w.assisted(mute.ID, "press", "")
	if rows := w.session.Editor.Pattern().Tracks; rows[0].Cell != "xx.g" || !rows[1].Muted {
		t.Fatal("lost input", rows[0].Cell, rows[1].Muted)
	}
}

func TestAssistedEditBeforeMenu(t *testing.T) {
	for _, action := range []string{"save", "quit", "close window"} {
		t.Run(action, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.session.Path = filepath.Join(t.TempDir(), "groove.json")
			if _, err := app.WriteFile(w.session.Path, w.session.Editor.Pattern(), w.session.Kit); err != nil {
				t.Fatal(err)
			}
			w.EnableAccess(true)
			w.frame()
			w.QueueAccess(AccessAction{ID: w.accessItem(t, "slider", "Master tempo").ID, Action: "increment"})
			w.QueueAccess(AccessAction{ID: w.accessItem(t, "checkbox", "Track 1 mute").ID, Action: "press"})
			if action == "close window" {
				w.frame() // Apply the tempo change.
				w.frame() // Gio now owns the press.
				w.WindowClose()
			} else {
				w.menu(action)
			}
			for range 3 {
				w.frame()
			}
			p := w.session.Editor.Pattern()
			if p.BPM != 101 || !p.Tracks[0].Muted {
				t.Fatal("lost edit", p.BPM, p.Tracks[0].Muted)
			}
			if action != "save" {
				if w.CloseApproved || !w.confirmClose {
					t.Fatal("quit did not ask about changes")
				}
				return
			}
			w.finishFile(t)
			saved, err := storage.Load(w.session.Path, w.session.Kit)
			if err != nil || !saved.Equal(p) || w.session.Dirty() {
				t.Fatal("Save missed final edit", saved.BPM, err)
			}
		})
	}
}

func TestAssistedCommandsAcrossPlayback(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	press := func(role, label string) {
		t.Helper()
		w.QueueAccess(AccessAction{ID: w.accessItem(t, role, label).ID, Action: "press"})
	}
	press("button", "Play")
	press("checkbox", "Track 1 mute")
	w.menu("undo")
	for range 3 {
		w.frame()
	}
	s := w.session
	if !s.WantPlay || s.Dirty() || !s.Editor.CanRedo() {
		t.Fatal("starting playback lost Mute or Undo")
	}
	press("checkbox", "Track 1 mute")
	press("button", "Stop")
	w.menu("save")
	w.frame()
	if s.WantPlay || !s.Editor.Pattern().Tracks[0].Muted || w.dialog == nil || w.dialog.action != saveFile {
		t.Fatal("stopping playback lost Mute or Save")
	}
}

func TestAssistedIncrementAfterUndo(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.activate(t, "Faster")
	s := w.session
	s.Path = filepath.Join(t.TempDir(), "groove.json")
	tempo := w.accessItem(t, "slider", "Master tempo")
	w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "undo"})
	w.QueueAccess(AccessAction{ID: tempo.ID, Action: "increment"})
	w.menu("save")
	for range 4 {
		w.frame()
	}
	w.finishFile(t)
	saved, err := storage.Load(s.Path, s.Kit)
	if err != nil || saved.BPM != 101 || s.Editor.Pattern().BPM != 101 || s.Dirty() {
		t.Fatal("increment must start at the restored 100 BPM", saved.BPM, s.Editor.Pattern().BPM, err)
	}
}

func TestAssistedActionsAcrossMenu(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.session.Attach(new(app.Library))
	w.menu("play")
	w.session.Player.Render(make([]float32, 256))
	tempo := w.accessItem(t, "slider", "Master tempo")
	mute := w.accessItem(t, "checkbox", "Track 1 mute")
	w.QueueAccess(AccessAction{ID: tempo.ID, Action: "increment"})
	w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "play"})
	w.frame()
	if w.session.Player.Requested() || w.session.WantPlay {
		t.Fatal("Stop waited for another frame")
	}
	w.QueueAccess(AccessAction{ID: tempo.ID, Action: "increment"})
	w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "open"})
	w.assisted(mute.ID, "press", "")
	if w.dialog == nil || w.dialog.action != openFile {
		t.Fatal("Open did not run")
	}
	w.shortcut(key.NameEscape, 0)
	if p := w.session.Editor.Pattern(); p.BPM != 102 || p.Tracks[0].Muted {
		t.Fatal("edit missed before Open, or action escaped the dialog")
	}
}

func TestStopBeforeReaderEdit(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.session.Attach(new(app.Library))
	w.menu("play")
	w.session.Player.Render(make([]float32, 256))
	if !w.session.Player.Requested() {
		t.Fatal("Play did not start")
	}
	mute := w.accessItem(t, "checkbox", "Track 1 mute")
	w.QueueAccess(AccessAction{ID: mute.ID, Action: "press"})
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	w.frame()
	if w.session.Player.Requested() || w.session.WantPlay {
		t.Fatal("Space waited for the reader edit before stopping")
	}
	w.frame()
	if !w.session.Editor.Pattern().Tracks[0].Muted || w.session.WantPlay {
		t.Fatal("Stop lost the pending edit or restarted")
	}
}

func TestReaderStopThenSave(t *testing.T) {
	w := window(t, 1200, 820)
	w.saveStarter(t)
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	w.menu("play")
	s.Player.Render(make([]float32, 256))
	w.activate(t, "1/sound")
	w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
	w.queueShortcut("A", key.ModShortcut)
	w.typeBeforeRedraw()("g")
	w.readerText(AccessAction{ID: w.accessItem(t, "button", "Stop").ID, Action: "press"})
	w.queueShortcut("S", key.ModShortcut)
	w.readerText(AccessAction{ID: w.accessItem(t, "checkbox", "Track 1 mute").ID, Action: "press"})
	w.frame()
	if s.Player.Requested() || s.WantPlay {
		t.Fatal("Stop waited for Save or Mute")
	}
	for range 5 {
		w.frame()
	}
	w.finishFile(t)
	disk, err := storage.Load(s.Path, s.Kit)
	if err != nil {
		t.Fatal(err)
	}
	saved, live := disk.Tracks[0], s.Editor.Pattern().Tracks[0]
	if saved.Muted || !live.Muted || saved.Notation() != "g" || live.Notation() != "g" || !s.Dirty() {
		t.Fatal("Stop moved Save past the mute", saved.Notation(), saved.Muted, live.Notation(), live.Muted)
	}
}

func TestReaderEditThenShortcut(t *testing.T) {
	for _, action := range []struct {
		name             string
		save, undo, redo bool
	}{
		{name: "save", save: true},
		{name: "undo", undo: true},
		{name: "undo and redo", undo: true, redo: true},
		{name: "save then undo", save: true, undo: true},
	} {
		t.Run(action.name, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.session.Path = filepath.Join(t.TempDir(), "groove.json")
			if _, err := app.WriteFile(w.session.Path, w.session.Editor.Pattern(), w.session.Kit); err != nil {
				t.Fatal(err)
			}
			w.EnableAccess(true)
			w.frame()
			w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			w.assisted(field().ID, "focus", "")
			original := field()
			note := TextRange{2, 3}
			for _, op := range []string{"select", "replace"} {
				w.QueueAccess(AccessAction{ID: original.ID, Action: op, Before: original.Value, Selection: note, Value: "g"})
			}
			// A menu command and the keyboard can both arrive before
			// Gio has consumed the replacement.
			if action.save && action.undo {
				w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "save"})
			}
			if !action.undo {
				w.frame() // selection applied, replacement still pending
				w.shortcut("S", key.ModShortcut)
			} else {
				w.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut, State: key.Press})
				if action.redo {
					w.router.Queue(key.Event{Name: "Z", Modifiers: key.ModShortcut | key.ModShift, State: key.Press})
				}
			}
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			const edited = "X.g.x.."
			if action.save {
				saved, err := storage.Load(w.session.Path, w.session.Kit)
				if err != nil || saved.Tracks[0].Cell != edited {
					t.Fatal("Save missed the replacement", err)
				}
			}
			if action.undo && !action.redo {
				if f := field(); !f.Focused || f.Value != original.Value || f.Selection != note {
					t.Fatal("Undo missed the replacement", f)
				}
				if w.session.Dirty() != action.save {
					t.Fatal("wrong saved position")
				}
				w.shortcut("Z", key.ModShortcut|key.ModShift)
			}
			if f := field(); !f.Focused || f.Value != edited || w.session.Editor.Pattern().Tracks[0].Cell != edited {
				t.Fatal("lost the edited steps", f)
			}
			if action.redo {
				w.shortcut("Z", key.ModShortcut)
				if f := field(); f.Value != original.Value || f.Selection != note {
					t.Fatal("Redo lost the replacement history", f)
				}
			}
		})
	}
}

func TestDeferredTextUndoLosesFocus(t *testing.T) {
	for _, source := range []string{"AppKit", "direct"} {
		t.Run(source, func(t *testing.T) {
			w := window(t, 1000, 736)
			w.EnableAccess(true)
			w.frame()
			w.assisted(w.accessItem(t, "button", "Track 1 settings").ID, "press", "")
			field := w.accessItem(t, "editor", "Track 1 notation")
			w.assisted(field.ID, "set", "g.x.x..")
			closePanel := AccessAction{ID: w.accessItem(t, "button", "Close track settings").ID, Action: "press"}
			if source == "AppKit" {
				w.readerText(closePanel)
			} else {
				w.QueueAccess(closePanel)
			}
			w.shortcut("Z", key.ModShortcut)
			w.frame()
			if w.inspector != 0 || w.session.Editor.Pattern().Tracks[0].Cell != "g.x.x.." {
				t.Fatal("a delayed Undo escaped the closing editor")
			}
		})
	}
}

func TestClosedSettingsRejectLateText(t *testing.T) {
	for _, closeBy := range []string{"reader", "switch track", "escape", "escape before replacement", "make instrument"} {
		t.Run(closeBy, func(t *testing.T) {
			w := window(t, 1200, 1020)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			field := func() AccessItem { return w.accessItem(t, "editor", "Track 1 notation") }
			old := field()
			switch closeBy {
			case "reader":
				id := w.accessItem(t, "button", "Close track settings").ID
				w.QueueAccess(AccessAction{ID: id, Action: "press"})
			case "switch track":
				w.controls["2/sound"].Click()
			case "escape":
				w.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
			case "escape before replacement":
				w.queueShortcut(key.NameEscape, 0)
			case "make instrument":
				w.controls["1/ownSound"].Click()
			}
			replace := AccessAction{ID: old.ID, Action: "set", Value: "g"}
			if closeBy == "escape before replacement" {
				w.readerText(replace)
			} else {
				w.QueueAccess(replace)
			}
			w.frame()
			if closeBy == "reader" {
				w.frame() // Deliver the reader's press.
			}
			if w.inspector == 1 {
				t.Fatal("settings did not close")
			}
			// Reopen on the very next frame, without an idle layout.
			w.activate(t, "1/sound")
			if fresh := field(); fresh.ID == old.ID || fresh.Value != old.Value {
				t.Fatal("an edit survived closing the field", fresh)
			}
			w.assisted(old.ID, "set", "x")
			w.assisted(field().ID, "focus", "")
			if w.session.Editor.Pattern().Tracks[0].Notation() != old.Value {
				t.Fatal("focusing the field committed a hidden edit")
			}
			w.assisted(field().ID, "set", "x")
			if w.session.Editor.Pattern().Tracks[0].Cell != "x" {
				t.Fatal("new field refused a fresh edit")
			}
		})
	}
}

func TestClosedPanelsRejectLateAdjustments(t *testing.T) {
	w := window(t, 1200, 1020)
	w.EnableAccess(true)
	w.activate(t, "master.eq")
	low := w.access.ids[&w.sliders["0.eq0"].tag]
	if low == 0 {
		t.Fatal("missing master low band")
	}
	w.router.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	w.assisted(low, "increment", "")
	if w.masterEQ || w.session.Editor.Pattern().Master.EQ[0] != 0 {
		t.Fatal("adjusted a hidden master band")
	}

	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	length := w.accessItem(t, "slider", "Track 1 Bright Length")
	before := w.session.Editor.Pattern().Tracks[0].Sound.Design
	w.controls["1/make/close"].Click()
	w.assisted(length.ID, "decrement", "")
	if w.rows[1].making || before != w.session.Editor.Pattern().Tracks[0].Sound.Design {
		t.Fatal("adjusted a hidden knob")
	}
}

func TestRetireRateFields(t *testing.T) {
	for _, field := range []string{"bpm", "tsteps", "tbeats"} {
		t.Run(field, func(t *testing.T) {
			w := window(t, 1200, 1000)
			e := w.session.Editor
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			w.activate(t, "1/own")
			w.activate(t, "1/Tuplet")
			original := e.Pattern()
			want := original.Tracks[0]
			button := "1/" + music.Eighth.String()
			if field == "bpm" {
				button = "1/own"
				want.OwnBPM = 0
			} else {
				want.Grid = music.Eighth
			}
			amount := "1/" + field + "/value"
			w.focusButton(t, amount)
			old := w.access.ids[&w.controls[amount].Clickable]
			if old == 0 {
				t.Fatal("missing number")
			}
			// A pending increment must not turn Own tempo back on or
			// change the spacing of an ordinary eighth note.
			w.controls[button].Click()
			w.QueueAccess(AccessAction{ID: old, Action: "increment"})
			w.frame()
			if e.Pattern().Tracks[0] != want || w.controls[amount] != nil {
				t.Fatal("adjustment reached the previous rhythm")
			}
			w.frame()
			w.shortcut("Z", key.ModShortcut)
			if !e.Pattern().Equal(original) {
				t.Fatal("Undo did not restore the rhythm")
			}
		})
	}
}

func TestAccessRecheck(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	visible := w.accessItem(t, "button", "Track 1 step 1:")
	play := w.accessItem(t, "button", "Play")
	w.list.ScrollTo(1)
	w.list.Position.Offset = 35
	w.assisted(visible.ID, "press", "")
	if w.session.Dirty() {
		t.Fatal("activated clipped step")
	}
	w.list.ScrollTo(0)
	w.frame()
	if w.accessItem(t, "button", "Track 1 step 1:").ID == visible.ID {
		t.Fatal("reused expired ID")
	}
	w.ask(openFile)
	w.assisted(play.ID, "press", "")
	if w.session.WantPlay {
		t.Fatal("pressed through modal")
	}
	for _, item := range w.access.items {
		if item.Label == "Play" || strings.HasPrefix(item.Label, "Track ") {
			t.Fatal("background target", item)
		}
	}
	w.shortcut(key.NameEscape, 0)
	w.assisted(play.ID, "press", "")
	if w.session.WantPlay {
		t.Fatal("replayed blocked command")
	}
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.size = image.Pt(1000, 900)
	w.frame()
	w.activate(t, "1/make/duplicate")
	remove := w.accessItem(t, "button", "Track 1 remove ")
	editor := w.session.Editor
	row := editor.Pattern().Tracks[0]
	if err := editor.AddSound(editor.Target(row), nil); err != nil {
		t.Fatal(err)
	}
	w.assisted(remove.ID, "press", "")
	if len(editor.Pattern().Tracks[0].Made.Sounds) != 3 {
		t.Fatal("removed replacement")
	}
	w.activate(t, "1/mute")
	for _, item := range w.access.items {
		if strings.Contains(item.Label, "Listen") {
			t.Fatal("muted listen exposed", item)
		}
	}
}

func TestAccessibleKnobs(t *testing.T) {
	w := window(t, 1200, 1020)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	s := w.session
	item := w.accessItem(t, "slider", "Track 1 Bright Length")
	if item.Min != .05 || item.Max < 1 || item.Hint == "" || !strings.HasSuffix(item.Value, " s") {
		t.Fatal(item)
	}
	w.assisted(item.ID, "set", "1.25")
	w.assisted(item.ID, "increment", "")
	level := w.accessItem(t, "slider", "Track 1 Bright Level")
	if level.Max != 100 || !strings.HasSuffix(level.Value, " %") {
		t.Fatal(level)
	}
	w.assisted(level.ID, "set", "42")
	knobs := s.Editor.Pattern().Tracks[0].Sound.Knobs
	if knobs.Seconds != 1.26 || knobs.Level != .42 {
		t.Fatal(knobs)
	}
	w.shortcut("Z", key.ModShortcut)
	if s.Editor.Pattern().Tracks[0].Sound.Knobs.Level == .42 {
		t.Fatal("Undo")
	}
}

func TestAccessToOverview(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	s.Attach(new(app.Library))
	w.EnableAccess(true)
	w.folded = true
	w.frame()
	link := w.accessItem(t, "link", "Show the overview")
	if link.Hint != "Show the overview" {
		t.Fatal(link)
	}
	w.assisted(link.ID, "focus", "")
	w.wantFocus(t, "cycle")
	s.WantPlay = true
	s.Flush()
	w.QueueAccess(AccessAction{ID: link.ID, Action: "press"})
	s.Player.Render(make([]float32, 256))
	for range 4 {
		w.frame()
	}
	if w.folded || !s.WantPlay || !s.Player.State().Playing {
		t.Fatal("activation during playback")
	}
	w.wantFocus(t, "overview")
	if !w.accessItem(t, "button", "Cycle overview").Focused {
		t.Fatal("did not expose focus")
	}
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	w.frame()
	w.frame()
	note := w.accessItem(t, "text", s.Advice.Reason)
	if s.Advice.Steps == "" || !strings.Contains(note.Label, s.Advice.Steps) || !strings.Contains(note.Label, s.Advice.Suggestion) {
		t.Fatal(note)
	}
	for _, light := range []bool{false, true} {
		w.SetLight(light)
		s.Editor.EditTrack(1, func(t *document.Track) { t.OwnBPM = 103 })
		w.frame()
		w.frame()
		link = w.accessItem(t, "link", "Show the overview")
		w.assisted(link.ID, "press", "")
		item := w.accessItem(t, "button", "Cycle overview")
		if !item.Focused || s.Score.Hidden == "" || !strings.Contains(item.Label, s.Score.Hidden) {
			t.Fatal(item)
		}
	}
}

func TestReaderPagesDuringPlayback(t *testing.T) {
	for _, size := range []image.Point{{820, 480}, {1000, 736}} {
		t.Run(size.String(), func(t *testing.T) {
			w := window(t, size.X, size.Y)
			w.EnableAccess(true)
			w.session.Attach(new(app.Library))
			w.frame()
			w.assisted(w.accessItem(t, "link", "Show the overview").ID, "press", "")
			w.activate(t, "play")
			w.session.Player.Render(make([]float32, 256))
			w.frame()
			for _, turn := range []struct {
				button, beats, focus string
				page                 int
			}{
				{"Next beats", "Beats 15–28 of 42", "Next beats", 1},
				{"Next beats", "Beats 29–42 of 42", "Previous beats", 2},
				{"Previous beats", "Beats 15–28 of 42", "Previous beats", 1},
				{"Follow playhead", "Beats 1–14 of 42", "Next beats", 0},
			} {
				item := w.accessItem(t, "button", turn.button)
				w.QueueAccess(AccessAction{ID: item.ID, Action: "press"})
				w.frame() // deliver the action
				w.frame() // first layout that consumes the click
				label := w.accessItem(t, "text", turn.beats)
				if w.page != turn.page || w.controls["prevPage"].enabled != (w.page > 0) ||
					w.controls["nextPage"].enabled != (w.page < 2) {
					t.Fatal("arrows and range must match the new page", turn)
				}
				if turn.button != "Follow playhead" {
					follow := w.accessItem(t, "button", "Follow playhead")
					if w.follow || label.Bounds.Overlaps(follow.Bounds) {
						t.Fatal("lost the beat range while browsing", label, follow)
					}
				} else if !w.follow || w.controls["follow"] != nil {
					t.Fatal("expected to follow the audible beat again")
				}
				w.frame()
				if !w.accessItem(t, "button", turn.focus).Focused {
					t.Fatal("expected focus on", turn.focus, "after", turn.button, "got", w.nav.last.id)
				}
			}
			// A reader can press Follow directly, without tabbing to it
			// first. Space must not stop playback or change the conflict.
			s := w.session
			s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
			w.frame()
			w.frame()
			w.assisted(w.accessItem(t, "button", "Next beats").ID, "press", "")
			w.assisted(w.accessItem(t, "button", "Follow playhead").ID, "press", "")
			w.wantFocus(t, "nextPage")
			w.shortcut(key.NameSpace, 0)
			if !s.WantPlay || s.Conflict != 0 || w.page != 1 {
				t.Fatal("Space should only advance the page")
			}
		})
	}
}

func TestAccessibleTrackPosition(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	for s.Editor.Add(s.Kit) {
	}
	w.EnableAccess(true)
	w.frame()
	w.activate(t, "1/sound")
	original := s.Editor.Pattern()
	first := w.accessItem(t, "slider", "Track 1 position")
	if first.CanPress || first.Value != "1 of 16" || first.Min != 1 || first.Max != 16 || first.Hint == "" {
		t.Fatal("track position", first)
	}
	for _, cmd := range []struct {
		action, value, label string
		position             int
	}{
		{"decrement", "", "Track 1 position", 1},
		{"increment", "", "Track 2 position", 2},
		{"set", "16", "Track 16 position", 16},
		{"increment", "", "Track 16 position", 16},
		{"decrement", "", "Track 15 position", 15},
		{"set", "1", "Track 1 position", 1},
	} {
		w.assisted(first.ID, cmd.action, cmd.value)
		row := w.accessItem(t, "slider", cmd.label)
		if row.ID != first.ID || !row.Focused || row.Number != float64(cmd.position) ||
			s.Editor.Pattern().Index(1) != cmd.position-1 || w.inspector != 1 {
			t.Fatalf("lost target after %s %s: %+v", cmd.action, cmd.value, row)
		}
	}
	if !original.Equal(s.Editor.Pattern()) {
		t.Fatal("changed the pattern during a round trip")
	}
	w.shortcut("Z", key.ModShortcut)
	if s.Editor.Pattern().Index(1) != 14 {
		t.Fatal("Undo did not reverse the last move")
	}
	w.wantFocus(t, "1/grip")
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	w.wantFocus(t, "1/grip")
	if s.Editor.Pattern().Index(1) != 0 {
		t.Fatal("Redo did not bring the track back to the top")
	}
	w.assisted(first.ID, "set", "16")
	w.assisted(w.accessItem(t, "button", "Close track settings").ID, "press", "")
	w.wantFocus(t, "1/sound")
	if !w.accessItem(t, "button", "Track 16 Ride").Focused {
		t.Fatal("expected focus to follow the track to the last row")
	}
}

func TestAccessibleSingleTrack(t *testing.T) {
	w := window(t, 1000, 736)
	e := w.session.Editor
	w.EnableAccess(true)
	w.frame()
	old := w.accessItem(t, "slider", "Track 1 position")
	for _, id := range []document.ID{2, 3, 4} {
		e.Remove(id)
	}
	w.assisted(old.ID, "increment", "")
	for _, item := range w.access.items {
		if item.ID == old.ID || strings.HasPrefix(item.Label, "Track 1 position") {
			t.Fatal("position still available for an only track", item)
		}
	}
	if len(e.Pattern().Tracks) != 1 || e.Pattern().Index(1) != 0 {
		t.Fatal("unexpected move")
	}
}

func TestReaderAdjustsMovedTrack(t *testing.T) {
	w := window(t, 1200, 1000)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.activate(t, "1/own")
	e := w.session.Editor
	start := e.Pattern()
	for _, field := range []string{"length", "tempo"} {
		move := w.accessItem(t, "slider", "Track 1 position")
		control := w.accessItem(t, "slider", "Track 1 "+field)
		w.QueueAccess(AccessAction{ID: move.ID, Action: "increment"})
		w.assisted(control.ID, "increment", "")
		after := w.accessItem(t, "slider", "Track 2 "+field)
		if after.ID != control.ID || after.Number != control.Number+1 || e.Pattern().Tracks[0] != start.Tracks[1] {
			t.Fatal("lost the original track", control, after)
		}
		if field == "tempo" {
			rate := w.accessItem(t, "button", "Track 2 step duration")
			if !strings.HasSuffix(rate.Label, "Own tempo 101 BPM") {
				t.Fatal("missing tempo on the moved track", rate)
			}
		}
		w.shortcut("Z", key.ModShortcut)
		if p := e.Pattern(); p.Tracks[1] != start.Tracks[0] {
			t.Fatal("Undo did not restore the value on the moved track", field)
		}
		w.shortcut("Z", key.ModShortcut)
		if !e.Pattern().Equal(start) {
			t.Fatal("Undo did not restore the order", field)
		}
	}
}

func TestAccessibleEQIndicator(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.activate(t, "1/edit")
	w.assisted(w.accessItem(t, "slider", "Track 1 High").ID, "increment", "")
	w.activate(t, "1/close")
	if got := w.accessItem(t, "button", "Track 1 settings").Label; !strings.HasSuffix(got, "EQ active") {
		t.Fatal("missing EQ indicator", got)
	}
	w.shortcut("Z", key.ModShortcut)
	if got := w.accessItem(t, "button", "Track 1 settings").Label; got != "Track 1 settings" {
		t.Fatal("stale EQ indicator", got)
	}
}

func TestOrderedAccessibleMoves(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	one := w.accessItem(t, "slider", "Track 1 position")
	two := w.accessItem(t, "slider", "Track 2 position")
	w.QueueAccess(AccessAction{ID: one.ID, Action: "increment"})
	w.assisted(two.ID, "set", "4")
	e := w.session.Editor
	if e.Pattern().Index(1) != 0 || e.Pattern().Index(2) != 3 {
		t.Fatal("moves did not follow their original targets")
	}
	w.shortcut("Z", key.ModShortcut)
	if e.Pattern().Index(1) != 1 || e.Pattern().Index(2) != 0 {
		t.Fatal("first move missing after Undo")
	}
	w.shortcut("Z", key.ModShortcut)
	if w.session.Dirty() {
		t.Fatal("second Undo did not restore the starter")
	}
}
