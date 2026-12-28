package ui

import (
	"fmt"
	"testing"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func TestInstrumentChoices(t *testing.T) {
	w := window(t, 1000, 900)
	k := w.session.Kit
	from := func(f instrument.Family) *instrument.Made {
		m := k.Draft(f)
		m.Name = "Ride"
		return m
	}
	a := from(instrument.Kick)
	b := a.Independent()
	saved := from(instrument.Snare)
	app := from(instrument.Cowbell)
	w.shelf = storage.Shelf{saved}
	w.supplied = storage.Shelf{app}
	e := w.session.Editor
	for i, m := range []*instrument.Made{a, b, a} {
		e.EditTrack(document.ID(i+1), func(row *document.Track) { row.Use(m, 1) })
	}
	w.frame()
	w.activate(t, "2/sound")
	w.activate(t, "2/link")
	id := func(m *instrument.Made) string { return fmt.Sprintf("choice/instrument/%d", m.ID) }
	w.findLabel(t, "Ride · Track 1 · sand")
	w.findLabel(t, "Ride · Track 2 · sand")
	w.findLabel(t, "Ride · Saved")
	w.findLabel(t, "Ride · App")
	if len(w.chooser.instruments) != 4 || !w.findLabel(t, "Ride · Track 2").Selected {
		t.Fatal("merged namesakes or lost selection")
	}
	w.shortcut(key.NameEscape, 0)
	if !e.Move(2, 3) {
		t.Fatal("move")
	}
	w.frame()
	w.activate(t, "2/link")
	if !w.findLabel(t, "Ride · Track 4").Selected {
		t.Fatal("selection did not follow row")
	}
	w.activate(t, id(a))
	if row := e.Pattern().Tracks[3]; row.Made != a || row.Sound != a.Sounds[0] {
		t.Fatal("failed to link a")
	}
	w.activate(t, "2/link")
	w.activate(t, id(app))
	row := e.Pattern().Tracks[3]
	if row.Made == app || !row.Made.Equal(app) {
		t.Fatal("app definition was shared")
	}
	w.activate(t, "2/link")
	if len(w.chooser.instruments) != 3 || w.controls[id(app)] != nil {
		t.Fatal("app copy appeared twice")
	}
	w.shortcut(key.NameEscape, 0)
	w.supplied = storage.Shelf{saved.Independent()}
	w.activate(t, "2/link")
	if len(w.chooser.instruments) != 3 || w.controls[id(saved)] == nil {
		t.Fatal("app copy should give way to Saved")
	}
	w.shortcut(key.NameEscape, 0)
	w.shelf = storage.Shelf{a.Independent()}
	w.supplied = storage.Shelf{a.Independent()}
	w.activate(t, "2/link")
	if len(w.chooser.instruments) != 2 || w.controls[id(a)] == nil {
		t.Fatal("pattern entry not first")
	}
	w.shortcut(key.NameEscape, 0)
	w.activate(t, "2/ride")
	if row = e.Pattern().Tracks[3]; row.Made != nil || row.Sound != k[instrument.Ride][0] {
		t.Fatal("kit namesake")
	}
}
