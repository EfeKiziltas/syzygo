package ui

import (
	"testing"

	"gioui.org/layout"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestKnobAfterTrackChange(t *testing.T) {
	w := savedRide(t)
	c := canvas{View: w.View, gtx: layout.Context{Source: w.router.Source(), Now: w.now}}
	e := w.session.Editor
	var stick adjustment
	for _, a := range w.nav.adjustments {
		if a.track == 1 && a.knob == "stick" {
			stick = a
		}
	}
	if stick.sound == 0 {
		t.Fatal("missing Stick slider")
	}
	e.Move(1, 2)
	stick.bind(c).set(42)
	if e.Pattern().Tracks[2].Sound.Knobs.Stick != 0.42 {
		t.Fatal("slider did not follow the ride")
	}
	e.Undo()
	if stick.bind(c).value != 96 {
		t.Fatal("did not read the restored value")
	}
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	if stick.bind(c).set != nil {
		t.Fatal("old slider reached an independent copy")
	}
	e.Undo()
	e.EditTrack(1, func(row *document.Track) { row.File = "ride.wav" })
	if stick.bind(c).set != nil {
		t.Fatal("slider stayed active behind a recording")
	}
	e.Remove(1)
	if stick.bind(c).set != nil {
		t.Fatal("slider survived removal of its track")
	}
}

func TestSettingAfterTrackChange(t *testing.T) {
	w := window(t, 1000, 736)
	e := w.session.Editor
	level := setting{field: mixLevel, track: 1}
	band := setting{field: equalisation, track: 1, band: 2}
	e.Move(1, 2)
	level.bind(w.View).set(51)
	band.bind(w.View).set(-7)
	p := e.Pattern()
	if p.Tracks[2].Volume != 51 || p.Tracks[2].EQ[2] != -7 || p.Tracks[0].Volume != 100 || p.Master.EQ != [3]int{} {
		t.Fatal("edited another strip after moving the ride")
	}
	e.Undo()
	if band.bind(w.View).value != 0 || level.bind(w.View).value != 51 {
		t.Fatal("did not read the restored values")
	}
	e.EditTrack(1, func(t *document.Track) {
		t.OwnBPM = 97
		t.Grid = music.DefaultTuplet
	})
	for _, field := range []quantity{trackTempo, tupletBeats, tupletSteps} {
		if (setting{field: field, track: 1}).bind(w.View).set == nil {
			t.Error("lost an active control", field)
		}
	}
	e.Undo()
	for _, field := range []quantity{trackTempo, tupletBeats, tupletSteps} {
		if (setting{field: field, track: 1}).bind(w.View).set != nil {
			t.Error("kept a hidden control", field)
		}
	}
	e.Remove(1)
	for _, s := range []setting{level, band, {field: trackLength, track: 1}} {
		if s.bind(w.View).set != nil {
			t.Error("kept a removed track", s)
		}
	}
}
