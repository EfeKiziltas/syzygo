package lab

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

type Operation uint8

const (
	SaveKit Operation = iota
	Supply
	Replace
	Numbered
	Remove
)

var (
	ErrWriting = errors.New("wait for the current save to finish")
	ErrChanged = errors.New("the selected sound changed. Review it before trying again")
)

// Only the worker touches this cache. Transfer ownership back to the
// window with the result, including after a refusal.
type checks struct {
	passed map[instrument.Design]bool
	verify func(instrument.Design) error
}

type job struct {
	done    chan report
	total   int
	checked atomic.Int32
}

type report struct {
	draft     *Draft
	row       document.Track
	base, kit instrument.Kit
	shelf     storage.Shelf
	saved     *instrument.Made
	work      *instrument.Made
	slot      int
	checks    checks
	text      string
	err       error
}

func (s *Session) Busy() bool { return s.writing != nil }
func (s *Session) Progress() (int, int) {
	if j := s.writing; j != nil {
		return int(j.checked.Load()), j.total
	}
	return 0, 0
}

// Begin captures the final values on release. The worker has no access to
// the mutable editor, window or audio callback.
func (s *Session) Begin(target Target, op Operation, wake func()) error {
	if s.Busy() {
		return ErrWriting
	}
	if target != s.Target() {
		return ErrChanged
	}
	d := s.Current
	if (d.Family != "") != (op == SaveKit) || op > Remove {
		return errors.New("choose the correct destination for this instrument")
	}
	d.Editor.End()
	row := d.Row()
	j := &job{done: make(chan report, 1), total: len(row.Made.Sounds)}
	if op == Remove {
		j.total = 0
	}
	r := report{draft: d, row: row, slot: row.Sound.Slot, base: d.base, saved: d.saved, checks: s.checks}
	s.writing = j
	s.revision++
	go j.run(s.Dir, d.Family, s.Supplied, r, op, wake)
	return nil
}

func (j *job) run(dir string, f instrument.Family, list storage.Shelf, r report, op Operation, wake func()) {
	finished := false
	defer func() {
		if recover() != nil || !finished {
			r.err = errors.New("saving stopped unexpectedly. Your draft is still open. Check the files before retrying")
			r.work = nil
		}
		j.done <- r
		if wake != nil {
			wake()
		}
	}()
	if op == SaveKit {
		r.err = j.writeKit(filepath.Join(dir, "kit.json"), f, &r)
	} else {
		r.err = j.writeList(filepath.Join(dir, "instruments.json"), list, &r, op)
	}
	finished = true
}

func (j *job) validate(sounds []*instrument.Preset, c *checks) error {
	check := c.verify
	if check == nil {
		check = synth.CheckDesign
	}
	known := c.passed
	c.passed = make(map[instrument.Design]bool, len(sounds))
	// Forget designs outside this instrument. A long lab session cannot
	// retain a cache entry for every position of every knob.
	for _, p := range sounds {
		if known[p.Design] {
			c.passed[p.Design] = true
		}
	}
	for _, p := range sounds {
		if p.File != "" {
			return fmt.Errorf("%s uses a personal recording. Choose a synthesised sound", p.Name)
		}
		if !c.passed[p.Design] {
			if err := check(p.Design); err != nil {
				return fmt.Errorf("%s: %w", p.Name, err)
			}
			c.passed[p.Design] = true
		}
		j.checked.Add(1)
	}
	return nil
}

func (j *job) writeKit(path string, f instrument.Family, r *report) error {
	m := r.row.Made
	next, err := r.base.WithSounds(f, m.Sounds)
	if err != nil {
		return err
	}
	if err = j.validate(next[f], &r.checks); err != nil {
		return err
	}
	r.kit, err = storage.ChangeKit(path, f, r.base, next)
	switch {
	case errors.Is(err, storage.ErrKitChanged):
		var conflict error
		r.work, r.slot, conflict = combine(r.base.Draft(f), m, r.kit.Draft(f), r.slot)
		if conflict != nil {
			return errors.Join(err, conflict)
		}
		return err
	case err != nil:
		return err
	}
	r.work = r.kit.Draft(f)
	r.text = m.Name + " saved in the kit"
	return nil
}

func (j *job) writeList(path string, list storage.Shelf, r *report, op Operation) error {
	next := r.row.Made
	before := list.Named(next.Name)
	name := next.Name
	switch op {
	case Supply:
		if before != nil {
			return errors.New("this name is already supplied. Choose Replace or a numbered copy")
		}
	case Numbered:
		next = next.Clone()
		next.Name = instrument.FreeName(name, func(n string) bool { return list.Named(n) != nil })
		before = nil
	case Replace, Remove:
		if before == nil {
			return errors.New("that instrument is no longer supplied")
		}
		// Another draft can have refreshed the list in this window. Require
		// a fresh decision even if the on-disk list has since stayed still.
		if r.saved != nil && r.saved.Name == name && !before.Equal(r.saved) && (op == Remove || !before.Equal(next)) {
			r.saved = before
			return storage.ErrShelfChanged
		}
		if op == Remove {
			next = nil
		}
	}
	if next != nil {
		if err := j.validate(next.Sounds, &r.checks); err != nil {
			return err
		}
	}
	var err error
	r.shelf, err = storage.ChangeSupplied(path, before, next)
	if err != nil {
		if errors.Is(err, storage.ErrShelfChanged) {
			if current := r.shelf.Named(name); current != nil {
				r.saved = current
			}
		}
		return err
	}
	if next == nil {
		r.saved = nil
		r.text = name + " removed from the supplied list"
	} else {
		r.saved = r.shelf.Named(next.Name)
		r.work = r.saved.Independent()
		r.text = next.Name + " saved to the app"
	}
	return nil
}

// Wait is only for a forced window teardown. A normal close keeps the
// event loop running and collects the result without blocking.
func (s *Session) Wait() error {
	if !s.Busy() {
		return nil
	}
	r := <-s.writing.done
	s.writing = nil
	_, err, _ := s.accept(r)
	return err
}

// Collect never waits for a check or write. A compatible change on disk
// refreshes the comparison and draft, without silently approving a retry.
func (s *Session) Collect() (string, error, bool) {
	if !s.Busy() {
		return "", nil, false
	}
	select {
	case r := <-s.writing.done:
		s.writing = nil
		return s.accept(r)
	default:
		return "", nil, false
	}
}

func (s *Session) accept(r report) (string, error, bool) {
	s.revision++
	s.checks = r.checks
	if r.shelf != nil {
		s.Supplied = r.shelf
	}
	if r.kit != nil {
		s.Kit = r.kit
		s.catalogue++
		if s.Side.Slot >= len(s.Kit[s.Side.Family]) {
			s.Side = Comparison{Family: s.Side.Family}
		}
	}
	d := s.Current
	if d != r.draft || d.Row() != r.row {
		return "", errors.Join(r.err, ErrChanged), true
	}
	d.saved = r.saved
	if r.work != nil {
		d.Editor = editable(r.work, r.slot)
		s.last = d.Row()
		if r.kit != nil {
			d.base = r.kit
			d.start = r.kit.Draft(d.Family)
		} else {
			d.start = r.work
		}
	}
	if r.err != nil {
		return "", r.err, true
	}
	return r.text + ". Rebuild Syzygo to use these changes.", nil, true
}
