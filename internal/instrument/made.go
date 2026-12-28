package instrument

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

const MaxSounds = 16

// A Made instrument is immutable once published in a document. Linked
// tracks share one pointer. Draft copies keep their runtime identities,
// whilst an independent copy gets new identities throughout.
type Made struct {
	ID     uint64
	Name   string
	Tint   Tint
	Sounds []*Preset
}

var identity atomic.Uint64

func (m *Made) Clone() *Made {
	out := *m
	out.Sounds = make([]*Preset, len(m.Sounds))
	for i, p := range m.Sounds {
		s := *p
		out.Sounds[i] = &s
	}
	return &out
}

func (m *Made) Independent() *Made {
	out := m.Clone()
	out.ID = identity.Add(1)
	for _, s := range out.Sounds {
		s.ID = identity.Add(1)
	}
	return out
}

// Finish validates a new draft and derives labels and positions before it
// becomes visible to any other reader.
func (m *Made) Finish() error {
	name, err := Name(m.Name)
	if err != nil {
		return fmt.Errorf("instrument name: %w", err)
	}
	m.Name = name
	if !slices.Contains(Tints[:], m.Tint) {
		return fmt.Errorf("unknown colour %q", m.Tint)
	}
	if len(m.Sounds) < 1 || len(m.Sounds) > MaxSounds {
		return errors.New("an instrument needs 1–16 sounds")
	}
	if m.ID == 0 {
		m.ID = identity.Add(1)
	}
	for i, s := range m.Sounds {
		if s == nil {
			return fmt.Errorf("sound %d is missing", i+1)
		}
		name, err := Name(s.Name)
		if err != nil {
			return fmt.Errorf("sound %d: %w", i+1, err)
		}
		s.Slot, s.Name, s.Label = i, name, name
		if s.ID == 0 {
			s.ID = identity.Add(1)
		}
		for _, prev := range m.Sounds[:i] {
			if prev.Name == name || prev.ID == s.ID {
				return fmt.Errorf("repeated sound %q", name)
			}
		}
		if err := s.SetStroke(s.Stroke); err != nil {
			return err
		}
		if NoteName(s.Note) == "" {
			return fmt.Errorf("MIDI note for %s must be between 35 and 81", name)
		}
		if len(s.Controls()) == 0 {
			return fmt.Errorf("unknown sound design %q", s.Kind)
		}
		for _, k := range s.Controls() {
			if v := k.Value(s.Design); !(v >= k.Min && v <= k.Max) {
				return fmt.Errorf("%s on %s must be between %g and %g", k.Label, name, k.Min, k.Max)
			}
		}
	}
	return nil
}

// Equal compares settings only. The document separately compares which
// rows share a definition.
func (m *Made) Equal(n *Made) bool {
	if m == n {
		return true
	}
	if m == nil || n == nil || m.Name != n.Name || m.Tint != n.Tint || len(m.Sounds) != len(n.Sounds) {
		return false
	}
	for i, p := range m.Sounds {
		a, b := *p, *n.Sounds[i]
		a.ID, b.ID = 0, 0
		if a != b {
			return false
		}
	}
	return true
}

func (m *Made) Slot(id uint64) int {
	for i, s := range m.Sounds {
		if s.ID == id {
			return i
		}
	}
	return -1
}

func (m *Made) taken(name string) bool {
	return slices.ContainsFunc(m.Sounds, func(p *Preset) bool { return p.Name == name })
}

func (m *Made) Add(source *Preset) (int, error) {
	if len(m.Sounds) >= MaxSounds {
		return 0, errors.New("an instrument can have up to 16 sounds")
	}
	p := *source
	if m.taken(p.Name) {
		name := p.Name
		if i := strings.LastIndexByte(name, ' '); i > 0 && m.taken(name[:i]) {
			if _, err := strconv.ParseUint(name[i+1:], 10, 32); err == nil {
				name = name[:i]
			}
		}
		p.Name = FreeName(name, m.taken)
	}
	p.Slot, p.ID, p.Label = len(m.Sounds), identity.Add(1), p.Name
	m.Sounds = append(m.Sounds, &p)
	return p.Slot, nil
}

// AddFile reuses the chosen copy first. A different technique, design or
// MIDI note gives the same recording a different musical role.
func (m *Made) AddFile(slot int, path string) (int, error) {
	like := m.Sounds[slot]
	if like.File == path {
		return slot, nil
	}
	for i, s := range m.Sounds {
		if s.File == path && s.Matches(like) {
			return i, nil
		}
	}
	p := *like
	p.Record(path)
	return m.Add(&p)
}

func (p *Preset) Record(path string) {
	file := filepath.Base(path)
	stem := strings.TrimSuffix(file, filepath.Ext(file))
	if stem == "" {
		stem = file
	}
	p.Name = FreeName(stem, nil)
	p.Label, p.File, p.Follow = p.Name, path, false
}

func (m *Made) LoadPreset(slot int, p *Preset) {
	s := m.Sounds[slot]
	before := *s
	if s.Follow {
		s.Name = FreeName(p.Name, func(name string) bool {
			for i, other := range m.Sounds {
				if i != slot && other.Name == name {
					return true
				}
			}
			return false
		})
	}
	s.Label, s.Stroke, s.Family, s.Technique, s.Design, s.File = s.Name, p.Stroke, p.Family, p.Technique, p.Design, ""
	if before != *s {
		s.ID = identity.Add(1)
	}
}

// LoadKnobs replaces only the synthesiser settings. Released kit slots
// keep their name, technique and note even when borrowing another voice.
func (m *Made) LoadKnobs(slot int, p *Preset) {
	s := m.Sounds[slot]
	if s.Design != p.Design {
		s.Design = p.Design
		s.ID = identity.Add(1)
	}
}

func (m *Made) NeedsNewFormat() bool {
	for _, s := range m.Sounds {
		if s.Knobs.Body != 0 || s.Stroke != "" || s.Follow || s.Note != m.Sounds[0].Note {
			return true
		}
	}
	return false
}
