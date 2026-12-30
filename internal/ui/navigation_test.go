package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func (w *testWindow) focusButton(t *testing.T, id string) {
	t.Helper()
	c := w.controls[id]
	if c == nil {
		t.Fatal("missing", id)
	}
	w.router.Source().Execute(key.FocusCmd{Tag: &c.Clickable})
	w.frame()
	w.frame()
	w.wantFocus(t, id)
}

func (w *testWindow) wantFocus(t *testing.T, id string) {
	t.Helper()
	c := w.controls[id]
	if c == nil || !w.router.Source().Focused(&c.Clickable) {
		t.Fatalf("expected focus on %q, last was %q", id, w.nav.last.id)
	}
}

func TestActivationStaysWithButton(t *testing.T) {
	for _, name := range []key.Name{key.NameSpace, key.NameReturn} {
		t.Run(string(name), func(t *testing.T) {
			w := window(t, 1000, 736)
			w.focusButton(t, "1/mute")
			w.router.Queue(key.Event{Name: name, State: key.Press})
			w.frame()
			w.shortcut(key.NameTab, 0)
			w.wantFocus(t, "1/solo")
			w.shortcut(name, 0) // auto-repeat and release over Solo
			if w.session.Dirty() || w.session.WantPlay {
				t.Fatal("a held key followed focus")
			}
			w.shortcut(name, 0)
			row := w.session.Editor.Pattern().Tracks[0]
			if !row.Solo || row.Muted || w.session.WantPlay {
				t.Fatal("a fresh key must operate Solo once")
			}
		})
	}
}

func TestHatGrid(t *testing.T) {
	w := window(t, 820, 480)
	w.activate(t, "2/sound")
	for _, name := range []string{"Bow", "Edge", "Bell", "Pedal", "Closed", "Half-open", "Open", "Chick", "Splash"} {
		w.findLabel(t, name)
	}
	w.focusButton(t, "2/preset0")
	for _, action := range []struct {
		k key.Name
		i int
	}{
		{key.NameRightArrow, 1}, {key.NameRightArrow, 2}, {key.NameDownArrow, 5}, {key.NameLeftArrow, 4}, {key.NameLeftArrow, 3}, {key.NameDownArrow, 6}, {key.NameRightArrow, 7}, {key.NameRightArrow, 8}, {key.NameDownArrow, 10}, {key.NameLeftArrow, 9}, {key.NameUpArrow, 6}, {key.NameUpArrow, 3}, {key.NameUpArrow, 0},
	} {
		w.shortcut(action.k, 0)
		w.wantFocus(t, fmt.Sprintf("2/preset%d", action.i))
		w.shortcut(key.NameReturn, 0)
		if w.session.Editor.Pattern().Tracks[1].Sound != w.session.Kit[instrument.HiHat][action.i] {
			t.Fatal("hat", action.i)
		}
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut(key.NameSpace, 0)
	if !w.session.WantPlay {
		t.Fatal("Escape did not free Space")
	}
}

func TestKeyboardChooser(t *testing.T) {
	w := window(t, 1000, 736)
	w.focusButton(t, "newInstrument")
	w.shortcut(key.NameReturn, 0)
	w.wantFocus(t, "choice/kick")
	w.shortcut(key.NameRightArrow, 0)
	w.wantFocus(t, "choice/snare")
	w.shortcut(key.NameReturn, 0)
	w.shortcut(key.NameDownArrow, 0)
	w.wantFocus(t, "choice/snare/0")
	w.shortcut(key.NameEscape, 0)
	w.wantFocus(t, "newInstrument")
	if w.session.Dirty() {
		t.Fatal("cancel edited pattern")
	}
	w.shortcut(key.NameReturn, 0)
	w.shortcut(key.NameRightArrow, 0)
	w.shortcut(key.NameRightArrow, 0)
	w.shortcut(key.NameReturn, 0)
	w.shortcut(key.NameDownArrow, 0)
	w.shortcut(key.NameDownArrow, 0)
	w.wantFocus(t, "choice/hi_hat/4")
	w.shortcut(key.NameLeftArrow, 0)
	w.wantFocus(t, "choice/hi_hat/3")
	w.shortcut(key.NameReturn, 0)
	p := w.session.Editor.Pattern()
	if len(p.Tracks) != 5 || !p.Tracks[4].Sound.Matches(w.session.Kit[instrument.HiHat][3]) || !w.rows[5].making {
		t.Fatal("new instrument did not select the chosen sound")
	}
	w.focusButton(t, "5/make/note")
	w.shortcut(key.NameReturn, 0)
	w.wantFocus(t, "choice/note/42")
	w.shortcut(key.NameTab, 0)
	w.wantFocus(t, "choice/note/43")
	w.shortcut(key.NameTab, key.ModShift)
	w.wantFocus(t, "choice/note/42")
	w.shortcut(key.NameRightArrow, 0)
	w.wantFocus(t, "choice/note/54")
	w.shortcut(key.NameDownArrow, 0)
	w.wantFocus(t, "choice/note/55")
	w.shortcut(key.NameSpace, 0)
	if w.session.Editor.Pattern().Tracks[4].Sound.Note != 55 || w.session.WantPlay {
		t.Fatal("screen reader activation")
	}
	w.wantFocus(t, "5/make/note")
}

func TestTabThroughWrappedPads(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.session.Editor.EditTrack(1, func(row *document.Track) {
		row.SetCell(row.Cell.Resize(music.MaxSteps))
		row.Grid = music.Quarter
	})
	w.frame()
	w.focusButton(t, "1/step0")
	for i := 1; i < music.MaxSteps; i++ {
		w.shortcut(key.NameTab, 0)
		w.wantFocus(t, fmt.Sprintf("1/step%d", i))
	}
	// Increase is disabled at the maximum length.
	for _, id := range []string{"1/length/minus", "1/length/value", "1/rate", "1/mute", "1/solo", "1/volume", "1/volume/value", "1/edit"} {
		w.shortcut(key.NameTab, 0)
		if got := w.nav.last.id; got != id {
			t.Fatalf("Tab reached %s, want %s", got, id)
		}
	}
}

func TestTabBetweenNotationAndLimb(t *testing.T) {
	w := window(t, 1200, 820)
	w.activate(t, "1/edit")
	const first = "1/limbEither hand"
	w.focusButton(t, first)
	w.shortcut(key.NameTab, key.ModShift)
	if !w.router.Source().Focused(&w.rows[1].notation) {
		t.Fatal("Shift-Tab skipped notation", w.nav.last.id)
	}
	w.shortcut(key.NameTab, 0)
	w.wantFocus(t, first)
}

func TestTabAcrossHiddenRows(t *testing.T) {
	for _, size := range []image.Point{image.Pt(820, 480), image.Pt(1000, 736)} {
		w := window(t, size.X, size.Y)
		w.EnableAccess(true)
		e := w.session.Editor
		for len(e.Pattern().Tracks) < document.MaxTracks {
			if !e.Add(w.session.Kit) {
				t.Fatal("could not fill the pattern")
			}
		}
		w.frame()
		w.focusButton(t, "open")
		tab := func(count int, mods key.Modifiers, id string) {
			t.Helper()
			for range count {
				w.router.Queue(key.Event{Name: key.NameTab, State: key.Press, Modifiers: mods},
					key.Event{Name: key.NameTab, State: key.Release, Modifiers: mods})
			}
			for range 5 {
				w.frame()
			}
			w.wantFocus(t, id)
			if w.access.ids[w.nav.last.tag] == 0 {
				t.Fatal("focused control not visible to a reader", size, id)
			}
		}
		tab(2, key.ModShift, "prevConflict")
		tab(3, key.ModShift, "overview")
		tab(1, key.ModShift, "16/edit")
		tab(1, 0, "overview")
		w.router.Source().Execute(key.FocusCmd{Tag: w.scroll})
		w.frame()
		tab(1, 0, "1/grip")
	}
}

func TestTabTraversal(t *testing.T) {
	for _, size := range []image.Point{image.Pt(820, 480), image.Pt(1000, 736)} {
		w := window(t, size.X, size.Y)
		for range 4 {
			w.session.Editor.Add(w.session.Kit)
		}
		w.frame()
		seen := map[string]bool{}
		var order []string
		for range 260 {
			w.shortcut(key.NameTab, 0)
			item := w.nav.last
			if item.tag == nil || !w.router.Source().Focused(item.tag) {
				t.Fatal("missing Tab focus", size, item.id)
			}
			if item.id == "open" && seen["open"] {
				break
			}
			if item.id != "" && seen[item.id] {
				t.Fatal("repeated tab stop", item.id)
			}
			seen[item.id] = true
			order = append(order, item.id)
			if item.row > 0 {
				first := w.list.Position.First
				if item.row < first || item.row >= first+w.list.Position.Count {
					t.Fatal("focused control scrolled away", size, item.id, w.list.Position)
				}
			}
		}
		for _, id := range []string{"open", "save", "limbNotice", "cycle", "play", "metro", "master.gain", "scroll", "1/length/value", "1/step0", "6/grip", "8/step3", "8/solo", "add", "overview", "nextPage"} {
			if !seen[id] {
				t.Fatal("unreachable by Tab", size, id, w.nav.last.id, len(seen))
			}
		}
		for i := len(order) - 1; i >= 0; i-- {
			w.shortcut(key.NameTab, key.ModShift)
			if got := w.nav.last.id; got != order[i] {
				t.Fatal("reverse Tab", size, i, got, order[i])
			}
		}
	}
}

func TestQuestionFocus(t *testing.T) {
	w := window(t, 1000, 736)
	w.focusButton(t, "1/mute")
	w.shortcut(key.NameSpace, 0)
	w.shortcut("Q", key.ModShortcut)
	if !w.confirmClose {
		t.Fatal("missing question")
	}
	w.shortcut(key.NameTab, 0)
	if !strings.HasPrefix(w.nav.last.id, "quit.") {
		t.Fatal("focus escaped question", w.nav.last.id)
	}
	w.shortcut("Z", key.ModShortcut)
	w.shortcut("O", key.ModShortcut)
	w.click(205, 190, pointer.ButtonPrimary)
	w.shortcut(key.NameEscape, 0)
	w.wantFocus(t, "1/mute")
	if !w.session.Editor.Pattern().Tracks[0].Muted || w.dialog != nil || w.confirmClose {
		t.Fatal("queued action escaped modal")
	}
}

func TestStaleClick(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	pos := f32.Pt(279, 203)
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: pointer.ButtonPrimary})
	w.frame()
	old := w.controls["1/step0"]
	w.shortcut("O", key.ModShortcut)
	old.Click()
	w.shortcut(key.NameEscape, 0)
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos})
	w.frame()
	if w.session.Dirty() || w.controls["1/step0"] == old {
		t.Fatal("stale pad click")
	}
	w.click(279, 203, pointer.ButtonPrimary)
	if e.Pattern().Tracks[0].Cell != "g.x.x.." {
		t.Fatal("fresh click did not occur exactly once")
	}
	w.activate(t, "1/sound")
	old = w.controls["1/preset1"]
	old.Click()
	w.activate(t, "1/kick")
	if e.Pattern().Tracks[0].Sound != w.session.Kit[instrument.Kick][0] {
		t.Fatal("old kit selection reached replacement")
	}
	w.activate(t, "1/preset1")
	if e.Pattern().Tracks[0].Sound != w.session.Kit[instrument.Kick][1] {
		t.Fatal("fresh preset click missed")
	}
}

func TestIndependentShelfScroll(t *testing.T) {
	w := window(t, 820, 480)
	if err := w.session.Editor.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	for i := range 23 {
		m := w.session.Editor.Pattern().Tracks[0].Made.Independent()
		m.Name = fmt.Sprintf("Drum %d", i+1)
		w.shelf = append(w.shelf, m)
	}
	w.activate(t, "1/sound")
	w.focusButton(t, "1/library")
	w.shortcut(key.NameReturn, 0)
	pos := w.list.Position
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: f32.Pt(200, 150)}, pointer.Event{Source: pointer.Mouse, Kind: pointer.Scroll, Scroll: f32.Pt(0, 51), Position: f32.Pt(200, 150)})
	w.frame()
	w.frame()
	if w.chooser.page != 1 || pos != w.list.Position {
		t.Fatal("wheel escaped chooser", w.chooser.page, pos, w.list.Position)
	}
	w.shortcut(key.NamePageDown, 0)
	if w.chooser.page != 2 {
		t.Fatal("last page")
	}
	w.shortcut(key.NamePageUp, 0)
	if w.chooser.page != 1 {
		t.Fatal("previous page")
	}
	w.shortcut(key.NameEscape, 0)
	w.wantFocus(t, "1/library")
}

func TestSoundSurvivesNeighbourRemoval(t *testing.T) {
	w := window(t, 1200, 1050)
	e := w.session.Editor
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/duplicate")
	w.activate(t, "1/make/duplicate")
	row := func() document.Track { return e.Pattern().Tracks[0] }
	id := row().Sound.ID
	keyID := fmt.Sprintf("1/make/sound%d", id)
	w.focusButton(t, keyID)
	d := w.controls[keyID]
	if err := e.EditInstrument(e.Target(row()), func(m *instrument.Made, _ *instrument.Preset) error { m.Sounds = m.Sounds[1:]; return nil }); err != nil {
		t.Fatal(err)
	}
	w.frame()
	w.frame()
	if row().Sound.ID != id || w.controls[keyID] != d {
		t.Fatal("lost survivor")
	}
	w.wantFocus(t, keyID)
	old := w.controls["1/make/remove"]
	target := e.Target(row())
	if err := e.EditInstrument(target, func(m *instrument.Made, s *instrument.Preset) error {
		m.LoadPreset(s.Slot, w.session.Kit[instrument.Snare][0])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	old.Click()
	w.frame()
	w.frame()
	if _, err := e.Selected(target); err == nil || len(row().Made.Sounds) != 2 || row().Sound.ID == id || w.controls[keyID] != nil {
		t.Fatal("stale action reached new preset")
	}
	w.activate(t, "1/make/remove")
	if len(row().Made.Sounds) != 1 {
		t.Fatal("fresh removal")
	}
}

func TestSpaceRouting(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	field := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: field})
	w.frame()
	end := field.Len()
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.EditEvent{Range: key.Range{Start: end, End: end}, Text: " "}, key.Event{Name: key.NameSpace, State: key.Release})
	w.frame()
	if w.session.WantPlay || field.Text() != "X.x.x.. " || w.session.Editor.Pattern().Tracks[0].Error == "" {
		t.Fatal("space did not stay in field")
	}
	w.shortcut(key.NameEscape, 0)
	w.focusButton(t, "1/mute")
	w.shortcut(key.NameSpace, 0)
	if w.session.WantPlay || !w.session.Editor.Pattern().Tracks[0].Muted {
		t.Fatal("space should activate button")
	}
	w.shortcut(key.NameEscape, 0)
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	w.frame()
	w.accessItem(t, "button", "Stop")
	if !w.session.WantPlay {
		t.Fatal("free Space did not play")
	}
}
func TestDraftAndReplacement(t *testing.T) {
	w := window(t, 1200, 1100)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/duplicate")
	w.focusButton(t, "1/make/rename")
	w.shortcut(key.NameReturn, 0)
	d := w.chooser
	w.typeText(t, &d.field, "Mellow")
	e := w.session.Editor
	row := func() document.Track { return e.Pattern().Tracks[0] }
	if err := e.EditInstrument(e.Target(row()), func(m *instrument.Made, s *instrument.Preset) error { m.Sounds = m.Sounds[1:]; return nil }); err != nil {
		t.Fatal(err)
	}
	w.frame()
	if !w.router.Source().Focused(&d.field) || d.field.Text() != "Mellow" {
		t.Fatal("lost draft")
	}
	w.shortcut(key.NameReturn, 0)
	if row().Sound.Name != "Mellow" {
		t.Fatal("surviving draft did not apply")
	}
	w.wantFocus(t, "1/make/rename")
	w.shortcut(key.NameReturn, 0)
	d = w.chooser
	w.typeText(t, &d.field, "Old sound")
	if err := e.EditInstrument(e.Target(row()), func(m *instrument.Made, s *instrument.Preset) error {
		m.LoadPreset(s.Slot, w.session.Kit[instrument.Snare][0])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.shortcut(key.NameReturn, 0)
	if w.chooser == nil || w.chooser.message == "" || row().Sound.Name != "Mellow" {
		t.Fatal("old sound edit was not rejected")
	}
}

func TestKeyboardSurvivesEdits(t *testing.T) {
	w := window(t, 1000, 900)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	e := w.session.Editor
	row := func() document.Track { return e.Pattern().Tracks[e.Pattern().Index(1)] }
	w.focusButton(t, "1/make/name")
	if err := e.EditInstrument(e.Target(row()), func(m *instrument.Made, s *instrument.Preset) error { m.Name = "Brush"; return nil }); err != nil {
		t.Fatal(err)
	}
	w.frame()
	w.wantFocus(t, "1/make/name")
	for _, mods := range []key.Modifiers{key.ModShortcut, key.ModShortcut | key.ModShift} {
		w.shortcut("Z", mods)
		w.wantFocus(t, "1/make/name")
	}
	if row().Name() != "Brush" {
		t.Fatal(row().Name())
	}
	if !e.Move(1, 1) {
		t.Fatal("move")
	}
	w.frame()
	w.frame()
	w.wantFocus(t, "1/make/name")
	w.shortcut("Z", key.ModShortcut)
	w.wantFocus(t, "1/make/name")
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	w.wantFocus(t, "1/make/name")
	w.focusButton(t, "1/make/duplicate")
	for range 2 {
		w.shortcut(key.NameReturn, 0)
		w.frame()
		w.wantFocus(t, "1/make/duplicate")
	}
	if len(row().Made.Sounds) != 3 {
		t.Fatal("lost duplicate")
	}
	w.focusButton(t, "1/make/remove")
	for range 12 {
		w.router.Queue(key.Event{Name: key.NameReturn, State: key.Press})
		w.frame()
	}
	w.router.Queue(key.Event{Name: key.NameReturn, State: key.Release})
	w.frame()
	w.frame()
	w.frame()
	w.wantFocus(t, "1/make/remove")
	if len(row().Made.Sounds) != 2 {
		t.Fatal("held key removed a second sound")
	}
	w.shortcut(key.NameSpace, 0)
	w.frame()
	if len(row().Made.Sounds) != 1 || w.session.WantPlay || w.nav.last.tag == nil || w.nav.last.row != 2 || w.nav.last.id == "1/make/remove" {
		t.Fatal("no nearby focus after Remove disappeared", w.nav.last.id)
	}
}

func TestTrackSettingsReturn(t *testing.T) {
	for _, size := range []image.Point{image.Pt(820, 480), image.Pt(1200, 820)} {
		for _, opener := range []string{"1/edit", "1/sound", "1/rate"} {
			t.Run(size.String()+"/"+opener, func(t *testing.T) {
				w := window(t, size.X, size.Y)
				w.focusButton(t, opener)
				w.shortcut(key.NameReturn, 0)
				w.focusButton(t, "1/close")
				w.shortcut(key.NameReturn, 0)
				w.frame()
				if w.inspector != 0 {
					t.Fatal("panel stayed open")
				}
				w.wantFocus(t, opener)
			})
		}
	}
}

func TestPointerClosesTrackSettings(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	for _, button := range []string{"Track 1 settings", "Close track settings"} {
		p := w.accessItem(t, "button", button).Bounds
		w.click((p.Min.X+p.Max.X)/2, (p.Min.Y+p.Max.Y)/2, pointer.ButtonPrimary)
		w.frame()
	}
	w.shortcut(key.NameSpace, 0)
	if w.inspector != 0 || !w.session.WantPlay {
		t.Fatal("Space should play after closing by mouse", w.inspector, w.nav.last.id)
	}
}
