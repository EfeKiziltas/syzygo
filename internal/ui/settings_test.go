package ui

import (
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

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
