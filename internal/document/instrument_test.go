package document

import (
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestInstrumentSelection(t *testing.T) {
	e, k := starter(t)
	file := "/local/Brushes.wav"
	e.EditTrack(1, func(t *Track) { t.Select(k[instrument.Ride][3]); t.File = file })
	if err := e.Make(1, func(name string) bool { return name == "My Ride" }); err != nil {
		t.Fatal(err)
	}
	first := func() Track { return e.Pattern().Tracks[0] }
	row := first()
	if row.Made.Name != "My Ride 2" || row.Sound.Name != "Brushes" || row.Sound.Stroke != "ride_bell" || row.Sound.File != file || row.File != "" || row.Sound.Follow || row.Recording() != file {
		t.Fatal(row)
	}
	e.EditTrack(2, func(t *Track) { t.Use(row.Made, 0) })
	if err := e.AddSound(e.Target(row), k[instrument.Snare][2]); err != nil {
		t.Fatal(err)
	}
	if first().Part() != "My Ride 2 · Snare · Rim" || e.Pattern().Tracks[1].Part() != "My Ride 2 · Ride · Bell" {
		t.Fatal(first().Part(), e.Pattern().Tracks[1].Part())
	}
	if err := e.AddSound(e.Target(first()), nil); err != nil {
		t.Fatal(err)
	}
	if first().Sound.Name != "Rim 2" || first().Sound.Slot != 2 || e.Pattern().Tracks[1].Sound != first().Made.Sounds[0] {
		t.Fatal("append changed another track's selection")
	}
	selected := first().Sound.ID
	e.EditTrack(3, func(t *Track) { t.Use(first().Made, 1) })
	if err := e.RemoveSound(e.Target(e.Pattern().Tracks[1])); err != nil {
		t.Fatal(err)
	}
	p := e.Pattern()
	if p.Tracks[0].Sound.ID != selected || p.Tracks[0].Sound.Slot != 1 || p.Tracks[1].Sound != p.Tracks[2].Sound || p.Tracks[1].Sound.Name != "Rim" {
		t.Fatal("remove failed to preserve selections")
	}
	if err := e.RemoveSound(e.Target(first())); err != nil || first().Sound.Name != "Rim" {
		t.Fatal("last sound did not fall back", err)
	}
	if err := e.RemoveSound(e.Target(first())); err == nil {
		t.Fatal("removed only sound")
	}
	if !e.Undo() || !e.Pattern().Equal(p) || first().Sound.ID != selected {
		t.Fatal("undo lost identities")
	}
	if err := e.Make(1, nil); err != nil || first().Made == p.Tracks[0].Made || len(first().Made.Sounds) != 2 || first().Sound.ID == selected || first().Sound.Slot != 1 {
		t.Fatal("copy lost sounds", err)
	}
	if !e.Undo() || first().Made != e.Pattern().Tracks[1].Made {
		t.Fatal("undo did not restore link")
	}
}

func TestIndependentTwins(t *testing.T) {
	e, _ := starter(t)
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	a := e.Pattern().Tracks[0].Made
	b := a.Independent()
	e.EditTrack(2, func(t *Track) { t.Use(b, 0) })
	e.EditTrack(3, func(t *Track) { t.Use(b, 0) })
	independent := e.Pattern()
	if !e.EditTrack(2, func(t *Track) { t.Use(a, 0) }) || e.Pattern().SameNotes(independent) {
		t.Fatal("link only was ignored")
	}
	if !e.Undo() || e.Pattern().FirstUse(2) != 1 {
		t.Fatal("wrong sharing after undo")
	}
	if err := e.EditInstrument(e.Target(e.Pattern().Tracks[1]), func(m *instrument.Made, p *instrument.Preset) error { return p.Set("brightness", .32) }); err != nil {
		t.Fatal(err)
	}
	if e.Pattern().Tracks[0].Made != a || e.Pattern().Tracks[1].Made == b || e.Pattern().Tracks[2].Sound.Knobs.Brightness != .32 || independent.Tracks[2].Sound.Knobs.Brightness == .32 {
		t.Fatal("edit reached the wrong group or mutated history")
	}
}

func TestSharedControls(t *testing.T) {
	e, k := starter(t)
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	e.EditTrack(2, func(t *Track) { t.Use(e.Pattern().Tracks[0].Made, 0) })
	saved := e.Pattern()
	fromFirst, fromSecond := e.Target(saved.Tracks[0]), e.Target(saved.Tracks[1])
	turn := func(key string, value float64) func(*instrument.Made, *instrument.Preset) error {
		return func(_ *instrument.Made, p *instrument.Preset) error { return p.Set(key, value) }
	}
	e.Begin()
	if err := e.EditInstrument(fromFirst, turn("level", .25)); err != nil {
		t.Fatal(err)
	}
	if err := e.EditInstrument(fromSecond, turn("brightness", .17)); err != nil {
		t.Fatal(err)
	}
	e.End()
	p := e.Pattern().Tracks[1].Sound
	if p.Knobs.Level != .25 || p.Knobs.Brightness != .17 || e.Pattern().Tracks[0].Sound != p {
		t.Fatal("stale edit reverted unrelated knob")
	}
	if err := e.EditInstrument(fromFirst, func(m *instrument.Made, s *instrument.Preset) error {
		m.LoadPreset(s.Slot, k[instrument.Snare][0])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.EditInstrument(fromSecond, turn("level", .77)); err == nil {
		t.Fatal("retired control affected a replacement")
	}
	if !e.Undo() || e.Pattern().Tracks[0].Sound.ID != p.ID {
		t.Fatal("failed to restore preset identity")
	}
	if !e.Undo() || !e.Pattern().Equal(saved) {
		t.Fatal("failed to restore linked controls")
	}
	// Returning to the original value keeps the redo branch.
	e.Begin()
	fresh := e.Target(e.Pattern().Tracks[0])
	if err := e.EditInstrument(fresh, turn("level", .02)); err != nil {
		t.Fatal(err)
	}
	if err := e.EditInstrument(fresh, turn("level", saved.Tracks[0].Sound.Knobs.Level)); err != nil {
		t.Fatal(err)
	}
	e.End()
	if !e.CanRedo() || !e.Pattern().Equal(saved) {
		t.Fatal("no-op copied values changed history")
	}
}

func TestNewInstrument(t *testing.T) {
	e, k := starter(t)
	for len(e.Pattern().Tracks) < MaxTracks {
		id, err := e.NewInstrument(k[instrument.HiHat][9], nil)
		if err != nil {
			t.Fatal(err)
		}
		p := e.Pattern()
		r := p.Tracks[p.Index(id)]
		if r.Made == nil || r.Limb() != instrument.LeftFoot || r.Sound.Slot != 0 || r.Sound.Stroke != "hat_pedal" {
			t.Fatal(r)
		}
	}
	if _, err := e.NewInstrument(k[instrument.Ride][0], nil); err == nil || len(e.Pattern().Tracks) != MaxTracks {
		t.Fatal("accepted a seventeenth track")
	}
}
