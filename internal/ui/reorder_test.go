package ui

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) handle(kind pointer.Kind, y int) {
	buttons := pointer.ButtonPrimary
	if kind == pointer.Release {
		buttons = 0
	}
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: kind, Buttons: buttons, Position: f32.Pt(20, float32(y))})
	w.frame()
}
func TestDragMove(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	w.handle(pointer.Press, 188)
	w.handle(pointer.Move, 337)
	if !w.order.dragging || w.order.to != 2 || w.order.line != 358 {
		t.Fatal("wrong preview", w.order)
	}
	w.shortcut(key.NameEscape, 0)
	w.handle(pointer.Release, 337)
	if w.order.from != 0 || s.Dirty() || s.Editor.CanUndo() {
		t.Fatal("Escape did not cancel", w.order)
	}
	w.handle(pointer.Press, 188)
	w.handle(pointer.Move, 337)
	w.handle(pointer.Release, 337)
	w.frame()
	if s.Editor.Pattern().Index(1) != 2 || s.Score.Labels[2] != "3 Ride · Bow" {
		t.Fatal("drop did not move score", w.order, s.Score.Labels)
	}
	w.shortcut("Z", key.ModShortcut)
	if s.Dirty() {
		t.Fatal("undo")
	}
	w.activate(t, "2/sound")
	w.list.ScrollTo(0)
	w.frame()
	w.frame()
	w.handle(pointer.Press, 188)
	w.handle(pointer.Move, 350)
	if w.order.from != 1 || !w.order.dragging || w.order.to != 0 {
		t.Fatal("drag ignored the open settings", w.order)
	}
	w.handle(pointer.Release, 350)
	if s.Dirty() {
		t.Fatal("drop ignored the open settings")
	}
}

func TestMoveBeforeSaveAndQuit(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	s.Path = filepath.Join(t.TempDir(), "groove.json")
	if _, err := app.WriteFile(s.Path, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	w.handle(pointer.Press, 188)
	w.handle(pointer.Move, 337)
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: f32.Pt(20, 337)})
	w.menu("save")
	w.finishFile(t)
	saved, err := storage.Load(s.Path, s.Kit)
	p := s.Editor.Pattern()
	if err != nil || p.Index(1) != 2 || !saved.SameNotes(p) || s.Dirty() {
		t.Fatal("Save missed the drop", p.Index(1), s.Dirty(), err)
	}
	w.focusButton(t, "1/grip")
	w.router.Queue(key.Event{Name: key.NameUpArrow, State: key.Press})
	w.WindowClose()
	w.frame()
	if w.CloseApproved || !w.confirmClose || s.Editor.Pattern().Index(1) != 1 {
		t.Fatal("closing lost the arrow move")
	}
}

func TestDragAutoScroll(t *testing.T) {
	w := window(t, 820, 480)
	e := w.session.Editor
	for e.Add(w.session.Kit) {
	}
	w.frame()
	w.frame()
	w.handle(pointer.Press, 188)
	w.handle(pointer.Move, 479)
	for range 65 {
		w.frame()
	}
	if w.list.Position.First < 10 || w.order.to != 15 || !w.order.dragging {
		t.Fatal("edge did not scroll through 16 rows", w.order, w.list.Position)
	}
	w.handle(pointer.Release, 479)
	w.frame()
	if e.Pattern().Index(1) != 15 || w.order.dragging {
		t.Fatal("drop missed bottom", w.order)
	}
	area := w.findLabel(t, "Track 16 move").Bounds
	w.handle(pointer.Press, (area.Min.Y+area.Max.Y)/2)
	w.handle(pointer.Move, 4)
	for range 65 {
		w.frame()
	}
	if w.order.to != 0 || w.list.Position.First > 1 || !w.order.dragging {
		t.Fatal("could not drag back", w.order, w.list.Position)
	}
	w.handle(pointer.Release, 4)
	w.frame()
	if e.Pattern().Index(1) != 0 {
		t.Fatal("drop missed top")
	}
}

func TestKeyboardMove(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	for s.Editor.Add(s.Kit) {
	}
	w.frame()
	s.Attach(new(app.Library))
	w.activate(t, "play")
	s.Player.Render(make([]float32, 256))
	w.router.Source().Execute(key.FocusCmd{Tag: &w.controls["1/grip"].Clickable})
	w.frame()
	for _, dir := range []key.Name{key.NameDownArrow, key.NameUpArrow} {
		for i := range 16 {
			before := s.Editor.Pattern().Index(1)
			want := min(15, before+1)
			if dir == key.NameUpArrow {
				want = max(0, before-1)
			}
			w.router.Queue(key.Event{Name: dir, State: key.Press}, key.Event{Name: dir, State: key.Press})
			w.frame()
			w.frame()
			if got := s.Editor.Pattern().Index(1); got != want || !w.router.Source().Focused(&w.controls["1/grip"].Clickable) {
				t.Fatal(dir, i, "lost focus or moved too far", got, want, w.list.Position)
			}
			m := w.findLabel(t, fmt.Sprintf("Track %d move", want+1)).Bounds
			if m.Min.Y < 116 || m.Max.Y > 480 {
				t.Fatal("handle out of view", m, w.list.Position)
			}
			w.router.Queue(key.Event{Name: dir, State: key.Release})
			w.frame()
			s.Player.Render(make([]float32, 256))
			if !s.Player.State().Playing || s.Player.State().Plan.Parts[want].ID != 1 {
				t.Fatal("move interrupted playback")
			}
		}
	}
	w.shortcut(key.NameEscape, 0)
	if w.router.Source().Focused(&w.controls["1/grip"].Clickable) {
		t.Fatal("Escape kept handle focus")
	}
}

func TestFinishEditBeforeRemoval(t *testing.T) {
	w := window(t, 1000, 736)
	w.activate(t, "1/sound")
	w.activate(t, "1/own")
	field := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: field})
	w.frame()
	w.router.Queue(key.EditEvent{Range: key.Range{End: field.Len()}, Text: "x.g."})
	w.activate(t, "1/remove")
	e := w.session.Editor
	if e.Pattern().Index(1) >= 0 {
		t.Fatal("remove failed")
	}
	w.shortcut("Z", key.ModShortcut)
	row := e.Pattern().Tracks[0]
	if row.ID != 1 || row.Cell != "x.g." || row.OwnBPM != 100 || w.inspector != document.ID(1) {
		t.Fatal("lost edit or inspector", row, w.inspector)
	}
	w.shortcut("Z", key.ModShortcut)
	if e.Pattern().Tracks[0].Cell != "X.x.x.." {
		t.Fatal("last text edit merged with removal")
	}
}

func TestMoveWithPendingFieldAndOwnClock(t *testing.T) {
	w := window(t, 1200, 1100)
	s := w.session
	e := s.Editor
	w.activate(t, "1/sound")
	w.activate(t, "1/own")
	w.numberText(t, "1/bpm/value", "127")
	s.Attach(new(app.Library))
	w.activate(t, "play")
	buf := make([]float32, 256)
	s.Player.Render(buf)
	before := s.Player.State()
	target := e.Target(e.Pattern().Tracks[0])
	field := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: field})
	w.frame()
	w.router.Queue(key.EditEvent{Range: key.Range{End: field.Len()}, Text: "x.g."})
	w.handle(pointer.Press, 203)
	y := w.findLabel(t, "Track 3 move").Bounds.Max.Y
	w.handle(pointer.Move, y)
	w.handle(pointer.Release, y)
	w.frame()
	s.Player.Render(buf)
	after := s.Player.State()
	tgt, err := e.Selected(target)
	if err != nil || tgt.ID != 1 || tgt.Cell != "x.g." || e.Pattern().Index(1) != 2 || w.inspector != 1 || w.rows[1].notation.Text() != "x.g." {
		t.Fatal("lost move or target", tgt, err, e.Pattern().Index(1))
	}
	if after.Plan.Parts[2].Sound != before.Plan.Parts[0].Sound || after.Position.Lanes[2] <= before.Position.Lanes[0] || !after.Playing {
		t.Fatal("lost independent clock or sound")
	}
	var data bytes.Buffer
	if err := storage.Write(&data, e.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	copy, err := storage.Read(&data, s.Kit)
	if err != nil || !copy.SameNotes(e.Pattern()) || copy.Tracks[2].OwnBPM != 127 || copy.Tracks[2].Cell != "x.g." {
		t.Fatal("saved order", err, copy)
	}
	w.shortcut("Z", key.ModShortcut)
	if e.Pattern().Index(1) != 0 || e.Pattern().Tracks[0].Cell != "x.g." {
		t.Fatal("edit merged with move")
	}
}

func TestMenuUndoFollowsTrack(t *testing.T) {
	w := window(t, 820, 480)
	e := w.session.Editor
	for e.Add(w.session.Kit) {
	}
	for _, to := range []int{15, 14, 0} {
		if !e.Move(1, to) {
			t.Fatal("move", to)
		}
	}
	w.frame()
	w.focusButton(t, "1/mute")
	for range 2 {
		w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "undo"})
	}
	w.frame()
	w.frame()
	w.wantFocus(t, "1/mute")
	w.shortcut(key.NameSpace, 0)
	p := e.Pattern()
	if p.Index(1) != 15 || !p.Tracks[15].Muted || p.Tracks[0].Muted {
		t.Fatal("expected Space to mute the original track after two Undo commands")
	}
}
