package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// The knob edits hundredths, but the control and both accessibility
// descriptions must give the drummer seconds.
func TestSliderUnits(t *testing.T) {
	w := window(t, 1200, 1020)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	check := func(name, value, limits string) {
		t.Helper()
		item := w.accessItem(t, "slider", name)
		if item.Value != value {
			t.Fatalf("%s: got %q, want %q", name, item.Value, value)
		}
		for _, node := range w.router.AppendSemantics(nil) {
			d := node.Desc
			if !strings.HasPrefix(d.Label, name+" ") || !strings.HasPrefix(d.Description, "Adjust from ") {
				continue
			}
			if d.Label != name+" "+value || d.Description != "Adjust from "+limits+" with the arrow keys" {
				t.Fatal(d)
			}
			return
		}
		t.Fatal("missing slider", name)
	}
	const length = "Track 1 Bright Length"
	id := w.accessItem(t, "slider", length).ID
	w.assisted(id, "set", "1.25")
	check(length, "1.25 s", "0.05 to 6 s")
	w.assisted(id, "increment", "")
	check(length, "1.26 s", "0.05 to 6 s")
	const level = "Track 1 Bright Level"
	w.assisted(w.accessItem(t, "slider", level).ID, "set", "42")
	check(level, "42 %", "0 to 100 %")
}

func TestUnchangedNumberLabels(t *testing.T) {
	var s slider
	var w control
	volume := integer{value: 80, high: 100}
	describe := func() {
		s.describe("Track 1 volume", volume, "%", 1)
		w.amount = w.describeAmount("Edit Track 1 volume", percent, volume.value)
	}
	describe()
	if n := testing.AllocsPerRun(1000, describe); n != 0 {
		t.Fatal("reformatted the same number", n)
	}
	s.describe("Length", integer{value: 80, low: 5, high: 600}, "s", 100)
	if s.title != "Length 0.8 s" || s.rangeHint != "Adjust from 0.05 to 6 s with the arrow keys" {
		t.Fatal(s.title, s.rangeHint)
	}
	if a := w.describeAmount("Gain", decibels, 4); a.label != "+4 dB" || a.reading != "4 dB" {
		t.Fatal(a)
	}
}

func TestTrackDescriptionsAfterEdits(t *testing.T) {
	w := window(t, 1200, 1020)
	w.EnableAccess(true)
	w.frame()
	e := w.session.Editor
	check := func() {
		t.Helper()
		w.frame()
		w.frame()
		p := e.Pattern()
		i := p.Index(1)
		track := p.Tracks[i]
		prefix := fmt.Sprintf("Track %d ", i+1)
		title := prefix + track.Name() + " · " + soundLabel(track) + " · " + techniqueLabel(track)
		w.accessItem(t, "button", title)
		if f := w.accessItem(t, "slider", prefix+"position"); f.Value != fmt.Sprintf("%d of %d", i+1, len(p.Tracks)) {
			t.Fatal(f)
		}
		value := fmt.Sprintf("%d %%", track.Volume)
		if f := w.accessItem(t, "slider", prefix+"volume"); f.Value != value {
			t.Fatal(f)
		}
		if f := w.accessItem(t, "slider", "Edit "+prefix+"volume"); f.Value != value {
			t.Fatal(f)
		}
		if n := w.findLabel(t, "Edit "+prefix+"volume"); !strings.Contains(n.Label, fmt.Sprintf(" %d percent", track.Volume)) {
			t.Fatal(n)
		}
	}
	check()
	e.EditTrack(1, func(row *document.Track) {
		row.File = "Ride head.wav"
		row.Volume = 71
	})
	check()
	e.EditTrack(1, func(row *document.Track) { row.Select(w.session.Kit[instrument.Snare][0]) })
	check()
	e.Move(1, 2)
	check()
	if !e.Add(w.session.Kit) {
		t.Fatal("could not add a track")
	}
	check()
	if err := e.Make(1, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	check()
	p := e.Pattern()
	target := e.Target(p.Tracks[p.Index(1)])
	if err := e.EditInstrument(target, func(m *instrument.Made, s *instrument.Preset) error {
		m.Name = "Evening"
		s.Name = "Back beat"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check()
	for range 6 {
		if !e.Undo() {
			t.Fatal("missing Undo")
		}
		check()
	}
}
