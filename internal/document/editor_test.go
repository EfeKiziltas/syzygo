package document

import (
	"slices"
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

func TestLengthEdit(t *testing.T) {
	e, _ := starter(t)
	e.EditTrack(1, func(t *Track) { t.Type("") })
	before := e.Pattern()
	e.Begin()
	var length LengthEdit
	resize := func(n int) {
		e.EditTrack(1, func(t *Track) { length.Resize(t, n) })
	}
	resize(1)
	if row := e.Pattern().Tracks[0]; row.Cell != "X" || row.Error != "" {
		t.Fatal("resizing did not repair the draft", row.Cell, row.Error)
	}
	resize(7)
	e.End()
	if !before.Equal(e.Pattern()) || !e.Undo() || e.Pattern().Tracks[0].Error != "" {
		t.Fatal("returning to seven should restore the unfinished part without another Undo")
	}
	length = LengthEdit{}
	resize(3)
	e.EditTrack(1, func(t *Track) { t.SetCell("ggg") })
	e.Move(1, 2)
	resize(1)
	resize(7)
	if row := e.Pattern().Tracks[2]; row.ID != 1 || row.Cell != "ggg...." {
		t.Fatal("resize used the old notes or track position", row.ID, row.Cell)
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

func TestAddTrackDefaults(t *testing.T) {
	_, kit := starter(t)
	e := New(Pattern{BPM: 83, Master: Strip{Volume: 100}})
	order := []instrument.Family{instrument.Kick, instrument.Snare, instrument.HiHat, instrument.Ride, instrument.Cowbell, instrument.Tom}
	for i := range 16 {
		if !e.Add(kit) {
			t.Fatalf("cannot add track %d", i+1)
		}
		f := instrument.Kick
		if i < len(order) {
			f = order[i]
		}
		row := e.Pattern().Tracks[i]
		if row.Sound != kit[f][0] || row.Cell != "X..." || row.Grid != music.Sixteenth ||
			row.OwnBPM != 0 || row.BPM(83) != 83 || row.Strip != (Strip{Volume: 100}) {
			t.Fatalf("unexpected defaults for track %d, %+v", i+1, row)
		}
	}
	if e.Add(kit) || len(e.Pattern().Tracks) != 16 {
		t.Fatal("accepted a seventeenth track")
	}
	for n := 16; n > 0; n-- {
		if !e.Remove(e.Pattern().Tracks[0].ID) || len(e.Pattern().Tracks) != n-1 {
			t.Fatalf("failed to remove first of %d tracks", n)
		}
	}
	if !e.Add(kit) || e.Pattern().Tracks[0].ID <= 16 {
		t.Fatal("could not start again with a fresh identity")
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

func TestFullHistory(t *testing.T) {
	e, kit := starter(t)
	history := []Pattern{e.Pattern()}
	record := func() {
		t.Helper()
		p := e.Pattern()
		if p.Equal(history[len(history)-1]) {
			t.Fatal("missed edit", len(history))
		}
		history = append(history, p)
	}
	for i := range 90 {
		e.Change(func(p *Pattern) { p.BPM = 101 + i })
		record()
	}
	e.EditTrack(1, func(t *Track) { t.Pin = instrument.LeftHand })
	record()
	e.EditTrack(1, func(t *Track) { t.Volume = 33; t.EQ[0] = -8 })
	record()
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	record()
	if err := e.AddSound(e.Target(e.Pattern().Tracks[0]), kit[instrument.Ride][3]); err != nil {
		t.Fatal(err)
	}
	record()
	e.EditTrack(2, func(t *Track) { t.Use(e.Pattern().Tracks[0].Made, 1) })
	record()
	e.EditTrack(2, func(t *Track) { *t = e.Pattern().Tracks[0]; t.ID = 2 })
	record()
	// The rows have equal written content, but move by runtime identity.
	e.Move(1, 1)
	record()
	e.Add(kit)
	record()
	e.Remove(2)
	record()
	e.EditTrack(1, func(t *Track) { t.Grid = music.DefaultTuplet; t.OwnBPM = 230 })
	record()
	if len(history) != 101 || e.CanRedo() {
		t.Fatal("history setup", len(history))
	}
	for i := 99; i >= 0; i-- {
		if !e.Undo() || !e.Pattern().Equal(history[i]) || !slices.Equal(e.Pattern().Tracks, history[i].Tracks) {
			t.Fatal("undo", i)
		}
	}
	if e.Undo() || e.CanUndo() {
		t.Fatal("past oldest")
	}
	for i := 1; i < len(history); i++ {
		if !e.Redo() || !e.Pattern().Equal(history[i]) || !slices.Equal(e.Pattern().Tracks, history[i].Tracks) {
			t.Fatal("redo", i)
		}
	}
	if e.Redo() || e.CanRedo() {
		t.Fatal("past newest")
	}
}
