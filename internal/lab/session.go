// Package lab owns the contributor's Sound Lab. A draft is a single
// editable instrument. Published instruments and the user's personal shelf
// never serve as working copies.
package lab

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Draft keeps its own editor, selection and the precise version opened
// from disk, even while another draft is active.
type Draft struct {
	Editor       *document.Editor
	Family       instrument.Family
	base         instrument.Kit
	start, saved *instrument.Made
}

func (d *Draft) Row() document.Track { return d.Editor.Pattern().Tracks[0] }
func (d *Draft) Dirty() bool         { return !d.Row().Made.Equal(d.start) }
func (d *Draft) Protected() int      { return len(d.base[d.Family]) }

// Comparison changes the sound, never the part it substitutes for.
type Comparison struct {
	Family instrument.Family
	Slot   int
	Kit    bool
}

type Session struct {
	Dir       string
	Kit       instrument.Kit
	Supplied  storage.Shelf
	Current   *Draft
	Parked    []*Draft
	Side      Comparison
	Groove    bool
	last      document.Track
	revision  uint64
	catalogue uint64
	writing   *job
	checks    checks
}

func Open(dir string) (*Session, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	k, err := storage.ReadKit(filepath.Join(dir, "kit.json"))
	if err != nil {
		return nil, fmt.Errorf("open kit: %w", err)
	}
	built, err := instrument.Load()
	if err != nil {
		return nil, err
	}
	for _, f := range instrument.Families {
		if _, err = built.WithSounds(f, k[f]); err != nil {
			return nil, fmt.Errorf("kit %s: %w", f.Name(), err)
		}
	}
	supplied, err := storage.ReadSupplied(filepath.Join(dir, "instruments.json"))
	if err != nil {
		return nil, fmt.Errorf("open supplied instruments: %w", err)
	}
	s := &Session{Kit: k, Supplied: supplied, Dir: dir}
	if err = s.New(k[instrument.Ride][0]); err != nil {
		return nil, err
	}
	return s, nil
}

func editable(m *instrument.Made, slot int) *document.Editor {
	row := document.Track{ID: 1, Cell: Alone, Grid: music.Sixteenth, Strip: document.Strip{Volume: 100}}
	row.Use(m, slot)
	return document.New(document.Pattern{BPM: 100, Master: document.Strip{Volume: 100}, Tracks: []document.Track{row}})
}

func (s *Session) New(source *instrument.Preset) error {
	if source == nil || !slices.Contains(s.Kit[source.Family], source) {
		return errors.New("choose a current kit preset")
	}
	name := instrument.FreeName("My "+source.Family.Name(), func(name string) bool { return s.Supplied.Named(name) != nil })
	m := (&instrument.Made{Name: name, Tint: instrument.Tints[0], Sounds: []*instrument.Preset{source}}).Independent()
	if err := m.Finish(); err != nil {
		return err
	}
	return s.switchTo(&Draft{Editor: editable(m, 0), start: m})
}

func (s *Session) OpenKit(f instrument.Family) error {
	m := s.Kit.Draft(f)
	if m == nil {
		return errors.New("unknown kit instrument")
	}
	return s.switchTo(&Draft{Editor: editable(m, 0), start: m, base: s.Kit, Family: f})
}

func (s *Session) OpenSupplied(m *instrument.Made) error {
	if m == nil || !slices.Contains(s.Supplied, m) {
		return errors.New("open the current list of supplied instruments")
	}
	return s.switchTo(&Draft{Editor: editable(m.Independent(), 0), start: m, saved: m})
}

func (s *Session) Resume(d *Draft) error {
	if d == nil || !slices.Contains(s.Parked, d) {
		return errors.New("this draft is no longer parked")
	}
	return s.switchTo(d)
}

func (s *Session) switchTo(d *Draft) error {
	if s.writing != nil {
		return ErrWriting
	}
	if i := slices.Index(s.Parked, d); i >= 0 {
		s.Parked = slices.Delete(s.Parked, i, i+1)
	}
	if old := s.Current; old != nil {
		old.Editor.End()
		if old.Dirty() {
			s.Parked = append(s.Parked, old)
		}
	}
	s.Current = d
	s.last = d.Row()
	f := d.Family
	if f == "" {
		f = s.last.Sound.Family
	}
	if f == "" {
		f = s.Side.Family
	}
	s.Side = Comparison{Family: f}
	s.revision++
	return nil
}

func (s *Session) Unsaved() int {
	n := len(s.Parked)
	if s.Current.Dirty() {
		n++
	}
	return n
}

// Observe is called after the shared instrument editor has finished its
// input. A MIDI or name change alone leaves the comparison and audio alone.
func (s *Session) Observe() {
	before, after := s.last, s.Current.Row()
	if before == after {
		return
	}
	a, b := before.Sound, after.Sound
	if a.ID != b.ID || len(before.Made.Sounds) != len(after.Made.Sounds) {
		s.revision++
	}
	if a.ID != b.ID || a.Design != b.Design || a.Stroke != b.Stroke || len(before.Made.Sounds) != len(after.Made.Sounds) {
		family := s.Side.Family
		if s.Current.Family != "" {
			family = s.Current.Family
		} else if a.Family != b.Family && b.Family != "" {
			family = b.Family
		}
		s.Side = Comparison{Family: family}
	}
	s.last = after
}

func (s *Session) Compare(to Comparison) bool {
	if s.writing != nil {
		return false
	}
	if sounds := s.Kit[to.Family]; len(sounds) == 0 || to.Kit && (to.Slot < 0 || to.Slot >= len(sounds)) {
		return false
	}
	if !to.Kit {
		to.Slot = 0
	}
	if s.Side == to {
		return false
	}
	s.Side = to
	s.revision++
	return true
}

func (s *Session) Heard() *instrument.Preset {
	if s.Side.Kit {
		return s.Kit[s.Side.Family][s.Side.Slot]
	}
	return s.Current.Row().Sound
}

// Target excludes a knob value still under the pointer. The final value
// belongs to this edit. A new sound, draft, source or comparison does not.
type Target struct {
	version, sound uint64
	count          int
	side           Comparison
	groove         bool
}

func (s *Session) Target() Target {
	row := s.Current.Row()
	return Target{s.revision, row.Sound.ID, len(row.Made.Sounds), s.Side, s.Groove}
}

// Code includes even a zero Body. It remains reusable for a standalone
// sound such as a practice click without a track, MIDI note or kit entry.
func Code(design instrument.Design) string {
	var b strings.Builder
	fmt.Fprintf(&b, "instrument.NewDesign(%q, map[string]float64{\n", design.Kind)
	for _, k := range design.Controls() {
		fmt.Fprintf(&b, "\t%q: %s,\n", k.ID, strconv.FormatFloat(k.Value(design), 'g', -1, 64))
	}
	b.WriteString("})\n")
	return b.String()
}
