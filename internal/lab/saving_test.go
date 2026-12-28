package lab

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func waitFor(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(30 * time.Second):
		t.Fatal("worker did not wake the window")
	}
}

func save(t *testing.T, s *Session, op Operation) error {
	t.Helper()
	done := make(chan struct{})
	if err := s.Begin(s.Target(), op, func() { close(done) }); err != nil {
		return err
	}
	waitFor(t, done)
	text, err, ok := s.Collect()
	if !ok || s.Busy() || err == nil && !strings.Contains(text, "Rebuild Syzygo") {
		t.Fatal(text, err, ok)
	}
	return err
}

func read(t *testing.T, s *Session, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.Dir, name+".json"))
	must(t, err)
	return b
}

func TestSaveKit(t *testing.T) {
	s := newSession(t)
	before := s.Kit
	const f = instrument.HiHat
	must(t, s.OpenKit(f))
	d := s.Current
	slot := d.Row().Sound
	must(t, d.Editor.EditInstrument(d.Editor.Target(d.Row()), func(m *instrument.Made, p *instrument.Preset) error {
		m.LoadKnobs(p.Slot, s.Kit[instrument.Snare][0])
		return nil
	}))
	changed := *d.Row().Sound
	if changed.ID == slot.ID || changed.Design != s.Kit[instrument.Snare][0].Design {
		t.Fatal("design not loaded")
	}
	changed.ID, changed.Design = slot.ID, slot.Design
	if changed != *slot {
		t.Fatal("load knobs changed more than the design")
	}
	must(t, save(t, s, SaveKit))
	if d.Dirty() || s.Unsaved() != 0 || s.Kit.Matches(before, f) {
		t.Fatal("kit save")
	}
	disk, err := storage.ReadKit(filepath.Join(s.Dir, "kit.json"))
	must(t, err)
	for _, other := range instrument.Families {
		if !disk.Matches(s.Kit, other) || other != f && !disk.Matches(before, other) {
			t.Fatal(other)
		}
	}
	if err := save(t, s, Supply); err == nil {
		t.Fatal("kit written to the supplied list")
	}
	initial := read(t, s, "kit")
	for _, invalid := range []func(p *instrument.Preset){
		func(p *instrument.Preset) { p.Name = "Moved" },
		func(p *instrument.Preset) { p.File = "/personal.wav" },
		func(p *instrument.Preset) { p.Note = 38 },
		func(p *instrument.Preset) { p.Design = s.Kit[f][1].Design },
		func(p *instrument.Preset) { must(t, p.SetStroke("kick")) },
	} {
		edit(t, s, invalid)
		if err := save(t, s, SaveKit); err == nil || !bytes.Equal(read(t, s, "kit"), initial) || !d.Dirty() {
			t.Fatal("invalid kit accepted", err)
		}
		d.Editor.Undo()
	}
	duplicate(t, s, .71)
	edit(t, s, func(p *instrument.Preset) { must(t, p.SetStroke("kick")) })
	if err := save(t, s, SaveKit); err == nil {
		t.Fatal("added an incompatible slot")
	}
	edit(t, s, func(p *instrument.Preset) { must(t, p.SetStroke("hat_pedal")) })
	must(t, save(t, s, SaveKit))
	if d.Protected() != len(before[f])+1 || d.Row().Sound.Note != 44 {
		t.Fatal("new kit slot")
	}
}

func TestSupplied(t *testing.T) {
	s := newSession(t)
	original := s.Current.Row().Made
	kit := read(t, s, "kit")
	must(t, save(t, s, Supply))
	if s.Unsaved() != 0 || len(s.Supplied) != 1 || !original.Equal(s.Supplied[0]) {
		t.Fatal(s.Supplied)
	}
	if err := save(t, s, Supply); err == nil {
		t.Fatal("overwritten without asking")
	}
	must(t, s.OpenSupplied(s.Supplied[0]))
	edit(t, s, func(p *instrument.Preset) { p.Note = 42 })
	must(t, save(t, s, Replace))
	if !s.Supplied[0].Equal(s.Current.Row().Made) || original.Equal(s.Supplied[0]) || original.Sounds[0].Note == 42 {
		t.Fatal("original instrument edited in place")
	}
	must(t, save(t, s, Numbered))
	copy := s.Current.Row().Made
	if copy.Name != original.Name+" 2" || len(s.Supplied) != 2 {
		t.Fatal(copy)
	}
	must(t, save(t, s, Remove))
	if len(s.Supplied) != 1 || !s.Current.Row().Made.Equal(copy) || !bytes.Equal(read(t, s, "kit"), kit) {
		t.Fatal("wrong instrument removed")
	}
	edit(t, s, func(p *instrument.Preset) { p.File = "recording.wav" })
	if err := save(t, s, Supply); err == nil || len(reopen(t, s.Dir).Supplied) != 1 {
		t.Fatal("supplied personal file")
	}
}

func TestSuppliedChangesElsewhere(t *testing.T) {
	s := newSession(t)
	must(t, save(t, s, Supply))
	other := reopen(t, s.Dir)
	must(t, other.OpenSupplied(other.Supplied[0]))
	edit(t, other, func(p *instrument.Preset) { p.Note = 37 })
	edit(t, s, func(p *instrument.Preset) { p.Note = 38 })
	local := s.Current
	must(t, s.New(s.Kit[instrument.Kick][0]))
	must(t, save(t, other, Replace))
	// An unrelated save observes the new list before the original draft returns.
	must(t, save(t, s, Supply))
	must(t, s.Resume(local))
	if err := save(t, s, Replace); !errors.Is(err, storage.ErrShelfChanged) {
		t.Fatal(err)
	}
	if s.Current.Row().Sound.Note != 38 || s.Supplied[0].Sounds[0].Note != 37 {
		t.Fatal("lost competing edit")
	}
	must(t, save(t, s, Replace))
	if err := save(t, other, Remove); !errors.Is(err, storage.ErrShelfChanged) {
		t.Fatal("removed unseen changes", err)
	}
	must(t, save(t, other, Remove))
	if len(reopen(t, s.Dir).Supplied) != 1 {
		t.Fatal("wrong removal")
	}
}

func TestKitChangesWhilstParked(t *testing.T) {
	s := newSession(t)
	other := reopen(t, s.Dir)
	const f = instrument.Kick
	count := len(s.Kit[f])
	must(t, s.OpenKit(f))
	must(t, other.OpenKit(f))
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .71 })
	edit(t, other, func(p *instrument.Preset) { p.Knobs.Brightness = .77 })
	duplicate(t, s, .72)
	duplicate(t, s, .73)
	d := s.Current
	d.Editor.EditTrack(1, func(row *document.Track) { row.Use(row.Made, count) })
	duplicate(t, other, .74)
	must(t, s.OpenKit(instrument.Snare))
	must(t, save(t, other, SaveKit))
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .75 })
	must(t, save(t, s, SaveKit))
	must(t, s.Resume(d))
	before := read(t, s, "kit")
	if err := save(t, s, SaveKit); !errors.Is(err, storage.ErrKitChanged) {
		t.Fatal(err)
	}
	if !bytes.Equal(before, read(t, s, "kit")) || !d.Dirty() {
		t.Fatal("wrote without a review")
	}
	work := d.Row().Made.Sounds
	if d.Protected() != count+1 || len(work) != count+3 || work[0].Knobs.Level != .71 || work[0].Knobs.Brightness != .77 {
		t.Fatal("lost compatible changes", work[0])
	}
	if work[count].Knobs.Level != .74 || d.Row().Sound.Slot != count+1 || d.Row().Sound.Knobs.Level != .72 || work[count+2].Knobs.Level != .73 {
		t.Fatal("wrong order or selection", d.Row().Sound)
	}
	must(t, save(t, s, SaveKit))
	if d.Dirty() || d.Protected() != count+3 || reopen(t, s.Dir).Kit[instrument.Snare][0].Knobs.Level != .75 {
		t.Fatal("retry lost work")
	}
}

func TestMergeConflicts(t *testing.T) {
	s := newSession(t)
	first := s.Kit.Draft(instrument.Kick)
	a, b := first.Clone(), first.Clone()
	i, err := a.Add(a.Sounds[0])
	must(t, err)
	a.Sounds[i].Knobs.Level = .711
	same, at, err := combine(first, a, a, i)
	must(t, err)
	if at != i || !same.Equal(a) {
		t.Fatal("same addition duplicated")
	}
	b.Sounds[0], b.Sounds[1] = b.Sounds[1], b.Sounds[0]
	if _, _, err = combine(first, a, b, i); err == nil {
		t.Fatal("reordered kit merged")
	}
	b = first.Clone()
	for len(b.Sounds) < instrument.MaxSounds {
		_, err = b.Add(b.Sounds[0])
		must(t, err)
	}
	if _, _, err = combine(first, a, b, i); err == nil {
		t.Fatal("addition lost at capacity")
	}
}

func TestCheckingAndLostWorker(t *testing.T) {
	s := newSession(t)
	started, release, wake := make(chan struct{}), make(chan struct{}), make(chan struct{})
	s.checks.verify = func(instrument.Design) error { close(started); <-release; runtime.Goexit(); return nil }
	must(t, s.Begin(s.Target(), Supply, func() { close(wake) }))
	waitFor(t, started)
	if n, total := s.Progress(); n != 0 || total != 1 {
		t.Fatal(n, total)
	}
	if _, _, ready := s.Collect(); ready || s.New(s.Kit[instrument.Kick][0]) != ErrWriting || s.Compare(Comparison{Family: instrument.Kick}) || s.Begin(s.Target(), Supply, nil) != ErrWriting {
		t.Fatal("overlapping operation")
	}
	close(release)
	waitFor(t, wake)
	if _, err, ok := s.Collect(); !ok || err == nil || s.Busy() {
		t.Fatal("lost worker", err)
	}
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .712 })
	s.checks.verify = func(instrument.Design) error { panic("failed") }
	if err := save(t, s, Supply); err == nil || !s.Current.Dirty() {
		t.Fatal("worker panic discarded work")
	}
	var calls int
	s.checks.verify = func(d instrument.Design) error {
		calls++
		if d.Knobs.Level == 0 {
			return errors.New("too quiet")
		}
		return nil
	}
	must(t, save(t, s, Supply))
	must(t, save(t, s, Replace))
	if calls != 1 {
		t.Fatal("checked unchanged work twice", calls)
	}
	duplicate(t, s, 0)
	for i := range 2 {
		if err := save(t, s, Replace); err == nil || calls != i+2 {
			t.Fatal("failed check not repeated", err, calls)
		}
	}
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = .714 })
	must(t, save(t, s, Replace))
	if calls != 4 || len(s.checks.passed) != 2 {
		t.Fatal("did not reuse successful check", calls)
	}
}

func TestActualSixRateCheck(t *testing.T) {
	if testing.Short() {
		t.Skip("full synthesis")
	}
	s := newSession(t)
	s.checks.verify = nil
	must(t, s.New(s.Kit[instrument.Kick][0]))
	must(t, save(t, s, Supply))
	before := read(t, s, "instruments")
	edit(t, s, func(p *instrument.Preset) { p.Knobs.Level = 0 })
	if err := save(t, s, Replace); err == nil || !strings.Contains(err.Error(), "44100 Hz") || !bytes.Equal(before, read(t, s, "instruments")) {
		t.Fatal("failed check written", err)
	}
}
