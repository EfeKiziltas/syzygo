package ui

import (
	"strconv"
	"strings"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func (w *testWindow) typeText(t *testing.T, field *widget.Editor, text string) {
	t.Helper()
	if field == nil || !w.router.Source().Focused(field) {
		t.Fatal("text input was not focused")
	}
	w.router.Queue(key.EditEvent{Range: key.Range{End: field.Len()}, Text: text})
	w.frame()
	w.frame()
}

func (w *testWindow) activate(t *testing.T, id string) {
	t.Helper()
	if w.controls[id] == nil {
		t.Fatalf("missing control %q", id)
	}
	w.controls[id].Click()
	w.frame()
	w.frame()
}

func TestTempoField(t *testing.T) {
	w := window(t, 1200, 820)
	w.click(225, 85, pointer.ButtonPrimary)
	for _, step := range []struct {
		text     string
		expected int
	}{
		{"1", 100}, {"12", 100}, {"121", 121}, {"401", 121}, {"400", 400}, {"20", 20}, {"19", 20}, {"97", 97},
	} {
		w.typeText(t, &w.number.field, step.text)
		if got := w.session.Editor.Pattern().BPM; got != step.expected {
			t.Fatalf("after %s got %d", step.text, got)
		}
	}
	w.shortcut(key.NameReturn, 0)
	if w.number != nil {
		t.Fatal("field still open")
	}
	w.shortcut("Z", key.ModShortcut)
	if w.session.Dirty() || w.session.Editor.CanUndo() {
		t.Fatal("expected one Undo for the tempo edit")
	}
	w.shortcut("Z", key.ModShortcut|key.ModShift)
	if w.session.Editor.Pattern().BPM != 97 {
		t.Fatal("tempo redo failed")
	}
}

func TestNotationAndPads(t *testing.T) {
	w := window(t, 1200, 820)
	w.click(130, 203, pointer.ButtonPrimary)
	w.click(153, 382, pointer.ButtonPrimary)
	field := &w.rows[1].notation
	for _, text := range []string{"x", "g.Xx", strings.Repeat(".", 32), "."} {
		w.typeText(t, field, text)
		row := w.session.Editor.Pattern().Tracks[0]
		if string(row.Cell) != text || row.Error != "" {
			t.Fatalf("entry %q gave %q (%s)", text, row.Cell, row.Error)
		}
	}
	for _, text := range []string{"", strings.Repeat(".", 33), "X?", strings.Repeat("x", 280)} {
		w.typeText(t, field, text)
		row := w.session.Editor.Pattern().Tracks[0]
		if row.Cell != "." || row.Error == "" || row.Draft != text[:min(256, len(text))] {
			t.Fatalf("lost draft or replaced valid cell, %q, %q", row.Cell, row.Draft)
		}
	}
	for _, step := range []string{"x", "X", "g", "."} {
		w.click(279, 203, pointer.ButtonPrimary)
		row := w.session.Editor.Pattern().Tracks[0]
		if field.Text() != step || row.Notation() != step || row.Error != "" {
			t.Fatalf("pad expected %q, got %q and %q", step, field.Text(), row.Notation())
		}
	}
	w.click(279, 203, pointer.ButtonPrimary)
	w.click(279, 203, pointer.ButtonSecondary)
	if field.Text() != "." {
		t.Fatal("secondary click did not synchronise notation")
	}
	w.shortcut(key.NameSpace, 0)
	if !w.session.WantPlay {
		t.Fatal("mouse did not release editor focus")
	}
}

func TestTrackSettings(t *testing.T) {
	w := window(t, 1200, 820)
	w.activate(t, "2/sound")
	w.activate(t, "2/preset2")
	if len(w.session.Score.Conflicts) != 9 {
		t.Fatal("choosing Bow · Open did not flag the nine conflicts")
	}
	w.activate(t, "2/preset9")
	if len(w.session.Score.Conflicts) != 0 {
		t.Fatal("pedal suggestion failed")
	}
	w.activate(t, "2/own")
	w.activate(t, "Faster")
	if row := w.session.Editor.Pattern().Tracks[1]; row.OwnBPM != 100 || row.Sound != w.session.Kit[instrument.HiHat][9] {
		t.Fatal("master tempo changed independent part")
	}
	w.activate(t, "2/own")
	w.activate(t, "2/Tuplet")
	if row := w.session.Editor.Pattern().Tracks[1]; row.Grid != music.DefaultTuplet || len(row.Cell) != 4 {
		t.Fatal("tuplet changed the length")
	}
	w.activate(t, "2/tsteps/plus")
	w.activate(t, "2/tbeats/minus")
	w.activate(t, "2/length/plus")
	if row := w.session.Editor.Pattern().Tracks[1]; row.Grid.Steps != 6 || row.Grid.Beats != 3 || row.Cell != "X...." {
		t.Fatal("tuplet spacing and repeat length are coupled")
	}
	w.activate(t, "2/length/minus")
	if w.rows[2].notation.Text() != "X..." {
		t.Fatal("resize did not update text")
	}
	w.activate(t, "2/mute")
	w.activate(t, "2/solo")
	p := w.session.Editor.Pattern()
	for i := range p.Tracks {
		if p.Audible(i) {
			t.Fatal("muted solo let a track through")
		}
	}
	w.activate(t, "2/mute")
	p = w.session.Editor.Pattern()
	if !p.Audible(1) || p.Audible(0) || p.Tracks[1].Volume != 100 {
		t.Fatal("unmute did not keep strip settings")
	}
}

func TestEveryPresetIsSelectable(t *testing.T) {
	w := window(t, 820, 600)
	w.activate(t, "1/sound")
	for _, family := range instrument.Families {
		w.activate(t, "1/"+string(family))
		if w.session.Editor.Pattern().Tracks[0].Sound != w.session.Kit[family][0] {
			t.Fatalf("wrong first sound for %s", family)
		}
		for i, preset := range w.session.Kit[family] {
			w.activate(t, "1/preset"+strconv.Itoa(i))
			if p := w.session.Editor.Pattern(); p.Tracks[0].Sound != preset || p.Tracks[1].Sound.Label != "Pedal · Chick" {
				t.Fatalf("track selections after choosing %s", preset.Label)
			}
		}
	}
}

func TestRevealLastTrack(t *testing.T) {
	w := window(t, 820, 480)
	w.click(118, 391, pointer.ButtonPrimary)
	if w.inspector != 4 || w.list.Position.First == 0 || w.controls["4/own"] == nil {
		t.Fatal("last inspector was not revealed", w.inspector, w.list.Position)
	}
	w.activate(t, "4/remove")
	w.shortcut("Z", key.ModShortcut)
	if len(w.session.Editor.Pattern().Tracks) != 4 {
		t.Fatal("undo did not restore track")
	}
}

func TestPadSpacing(t *testing.T) {
	w := window(t, 1200, 820)
	g := canvas{width: 1200}.geometry()
	row := w.session.Editor.Pattern().Tracks[0]
	width, _, _ := g.spacing(row, 100)
	row.Grid = music.Eighth
	double, _, _ := g.spacing(row, 100)
	row.OwnBPM = 200
	normal, _, _ := g.spacing(row, 100)
	row.Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
	narrow, _, _ := g.spacing(row, 100)
	if double != 2*width || normal != width || narrow != 26 || row.Grid.Time(1, 100, 200) != music.Beats(1, 64) {
		t.Fatal("width or timing changed", width, double, normal, narrow)
	}
}

func TestTrackAndMasterGain(t *testing.T) {
	w := window(t, 1200, 820)
	editor := w.session.Editor
	w.click(1043, 203, pointer.ButtonPrimary)
	w.click(917, 86, pointer.ButtonPrimary)
	p := editor.Pattern()
	if p.Tracks[0].Gain() != .25 || p.Master.Gain() != .25 || p.Tracks[1].Gain() != 1 {
		t.Fatalf("expected two independent half-volume strips, got %d%% and %d%%", p.Tracks[0].Volume, p.Master.Volume)
	}
	w.shortcut("Z", key.ModShortcut)
	p = editor.Pattern()
	if p.Master.Gain() != 1 || p.Tracks[0].Gain() != .25 {
		t.Fatal("Undo changed more than one fader")
	}
	w.shortcut("Z", key.ModShortcut)
	if w.session.Dirty() {
		t.Fatal("second Undo did not restore the ride")
	}
}

func TestRateBounds(t *testing.T) {
	w := window(t, 820, 960)
	w.activate(t, "1/sound")
	e := w.session.Editor
	for _, g := range []music.Grid{music.Quarter, music.Eighth, music.Triplet, music.Sixteenth, music.DefaultTuplet} {
		name := g.String()
		if g.Tuplet {
			name = "Tuplet"
		}
		w.activate(t, "1/"+name)
		if e.Pattern().Tracks[0].Grid != g {
			t.Fatal(g)
		}
	}
	w.activate(t, "1/own")
	for _, test := range []struct {
		which     string
		grid, bpm int
	}{{"minus", 1, 20}, {"plus", 32, 400}} {
		e.EditTrack(1, func(t *document.Track) { t.Grid.Steps = test.grid; t.Grid.Beats = test.grid; t.OwnBPM = test.bpm })
		w.frame()
		for _, id := range []string{"tsteps", "tbeats", "bpm"} {
			w.activate(t, "1/"+id+"/"+test.which)
		}
		if row := e.Pattern().Tracks[0]; row.Grid.Steps != test.grid || row.Grid.Beats != test.grid || row.OwnBPM != test.bpm || row.Cell != "X.x.x.." {
			t.Fatal(row)
		}
	}
}
