package document

import (
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func starter(t *testing.T) (*Editor, instrument.Kit) {
	t.Helper()
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(Starter(kit)), kit
}

func TestDraftAndSnapshot(t *testing.T) {
	e, _ := starter(t)
	saved := e.Pattern()
	e.Begin()
	for _, v := range []string{"X", "Xx", "Xx?"} {
		e.EditTrack(1, func(t *Track) { t.Type(v) })
	}
	e.End()
	r := e.Pattern().Tracks[0]
	if r.Cell != "Xx" || r.Notation() != "Xx?" || r.Error != "'?' is not a step. Use X accent, x stroke, g ghost or . rest." {
		t.Fatal(r)
	}
	if saved.Tracks[0].Cell != "X.x.x.." {
		t.Fatal("old snapshot changed")
	}
	e.EditTrack(1, func(t *Track) { t.SetCell(t.Cell.Set(1, music.Rest)) })
	if e.Pattern().Tracks[0].Notation() != "X." {
		t.Fatal("pad did not clear the error")
	}
	if !e.Undo() || e.Pattern().Tracks[0] != r || !e.Undo() || !e.Pattern().Equal(saved) || e.CanUndo() {
		t.Fatal("undo")
	}
	r.Type(strings.Repeat("ŋ", 300))
	if len([]rune(r.Draft)) != 256 {
		t.Fatal("draft limit")
	}
}

func TestGestureAndHistoryLimit(t *testing.T) {
	e, _ := starter(t)
	set := func(v int) { e.EditTrack(1, func(t *Track) { t.Volume = v }) }
	set(60)
	e.Undo()
	e.Begin()
	set(20)
	set(80)
	e.End()
	if !e.Redo() || e.Pattern().Tracks[0].Volume != 60 {
		t.Fatal("no-op drag lost redo")
	}
	e.Begin()
	for v := 59; v >= 0; v-- {
		set(v)
	}
	e.End()
	if !e.Undo() || e.Pattern().Tracks[0].Volume != 60 {
		t.Fatal("drag not grouped")
	}
	for i := 0; i < 101; i++ {
		set(i)
	}
	if e.CanRedo() {
		t.Fatal("new edit kept redo")
	}
	n := 0
	for e.Undo() {
		n++
	}
	if n != 100 || e.Pattern().Tracks[0].Volume != 0 {
		t.Fatalf("history length %d", n)
	}
}

func TestMoveAndStaleAction(t *testing.T) {
	e, k := starter(t)
	if !e.Move(2, 3) || e.Pattern().Tracks[3].ID != 2 || e.Pattern().Tracks[1].ID != 3 {
		t.Fatal("move")
	}
	if !e.Remove(2) || !e.Add(k) || e.EditTrack(2, func(*Track) { t.Fatal("delayed mute reached a replacement") }) {
		t.Fatal("remove")
	}
	if e.Pattern().Tracks[3].Sound.Family != instrument.HiHat {
		t.Fatal("first unused instrument")
	}
	e.Undo()
	e.Undo()
	if e.Pattern().Tracks[3].ID != 2 {
		t.Fatal("lost ID")
	}
	for e.Add(k) {
	}
	if len(e.Pattern().Tracks) != 16 || e.Pattern().Tracks[15].Sound.Family != instrument.Kick || e.Add(k) {
		t.Fatal("track limit")
	}
}

func TestMasterCycleAndSolo(t *testing.T) {
	e, _ := starter(t)
	p := e.Pattern().Clone()
	if cycle, ok := p.Cycle(); !ok || cycle != music.Beats(42, 1) || cycle.Frames(100, 48000) != 1209600 {
		t.Fatal(cycle)
	}
	p.Tracks[1].Muted = true
	p.Tracks[1].Solo = true
	for i := range p.Tracks {
		if p.Audible(i) {
			t.Fatal("muted solo admitted a track")
		}
	}
	p.Tracks[2].Solo = true
	if !p.Audible(2) || p.Audible(1) {
		t.Fatal("solo")
	}
	if p.ExportSpan() != music.Beats(42, 1) {
		t.Fatal("silent tracks excluded from cycle")
	}
	p.Tracks[0].OwnBPM = 101
	if p.ExportSpan() != music.Beats(64, 1) {
		t.Fatal("long cycle")
	}
	p.Tracks = nil
	if _, ok := p.Cycle(); ok {
		t.Fatal("empty pattern has a cycle")
	}
}
