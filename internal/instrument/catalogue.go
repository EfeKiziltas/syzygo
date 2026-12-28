package instrument

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

//go:embed instruments.json
var supplied string

// SuppliedData is the editable collection compiled into the app. It has
// the same file format as a personal library but forbids private files.
func SuppliedData() []byte { return []byte(supplied) }

type kitSound struct {
	Name   string             `json:"name"`
	Stroke string             `json:"articulation"`
	Kind   string             `json:"kind"`
	Knobs  map[string]float64 `json:"knobs"`
}

func ParseKit(data []byte) (Kit, error) {
	var rows map[Family][]kitSound
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rows); err != nil {
		return nil, fmt.Errorf("read kit: %w", err)
	}
	if len(rows) != len(Families) || !json.Valid(data) {
		return nil, errors.New("expected the six kit instruments in one file")
	}
	kit := make(Kit, len(Families))
	for _, f := range Families {
		sounds := make([]*Preset, 0, len(rows[f]))
		for _, row := range rows[f] {
			if row.Knobs == nil {
				return nil, fmt.Errorf("%s %s has no knob settings", f, row.Name)
			}
			design, err := NewDesign(row.Kind, row.Knobs)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", f, row.Name, err)
			}
			s := &Preset{Name: row.Name, Design: design}
			if err := s.SetStroke(row.Stroke); err != nil {
				return nil, err
			}
			sounds = append(sounds, s)
		}
		slots, err := kitSlots(f, sounds)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		kit[f] = slots
	}
	return kit, nil
}

// Draft returns a private, editable copy of all sounds of one family.
// A pattern slot in the kit has no runtime identity. An editable sound does.
func (k Kit) Draft(f Family) *Made {
	if len(k[f]) == 0 {
		return nil
	}
	m := (&Made{Name: f.Name(), Tint: "sand", Sounds: k[f]}).Independent()
	for _, s := range m.Sounds {
		s.Label = s.Name
	}
	return m
}

// WithSounds validates the append-only slot contract before expensive
// checks. A successful result shares all other immutable families with k.
func (k Kit) WithSounds(f Family, sounds []*Preset) (Kit, error) {
	if f.Name() == "" {
		return nil, errors.New("choose a kit instrument")
	}
	for i, old := range k[f] {
		if i >= len(sounds) || sounds[i] == nil || old.Name != sounds[i].Name || old.Stroke != sounds[i].Stroke {
			return nil, fmt.Errorf("keep %s in position %d with its original technique", old.Label, i+1)
		}
	}
	m := &Made{Name: f.Name(), Tint: "sand", Sounds: sounds}
	for _, p := range sounds {
		if p == nil {
			return nil, errors.New("missing kit sound")
		}
	}
	slots, err := kitSlots(f, m.Clone().Sounds)
	if err != nil {
		return nil, err
	}
	next := maps.Clone(k)
	next[f] = slots
	return next, nil
}

// Both disk and editor paths must yield the exact same public labels
// and MIDI keys. Only made instruments can override a technique's note.
func kitSlots(f Family, sounds []*Preset) ([]*Preset, error) {
	m := &Made{Name: f.Name(), Tint: "sand", Sounds: sounds}
	if err := m.Finish(); err != nil {
		return nil, err
	}
	for i, s := range sounds {
		if s.File != "" {
			return nil, fmt.Errorf("%s uses a personal recording", s.Name)
		}
		if s.Family != f || s.Stroke == "" || s.Note != techniques[s.Stroke].Note {
			return nil, fmt.Errorf("%s needs a %s technique and its original MIDI note", s.Name, f.Name())
		}
		s.ID, s.Follow, s.Label = 0, true, soundLabel(s.Area, s.Name)
		for _, prev := range sounds[:i] {
			if prev.Design == s.Design {
				return nil, fmt.Errorf("%s and %s have the same sound design", prev.Name, s.Name)
			}
			if prev.Label == s.Label {
				return nil, fmt.Errorf("two sounds appear as %s in the kit", s.Label)
			}
		}
	}
	return m.Sounds, nil
}

// Matches compares only the requested family, so an unrelated edit in
// another window need not block saving.
func (k Kit) Matches(other Kit, f Family) bool {
	return slices.EqualFunc(k[f], other[f], func(a, b *Preset) bool { return *a == *b })
}

// FamilyJSON encodes just the list that Sound Lab has permission to edit.
func (k Kit) FamilyJSON(f Family) ([]byte, error) {
	slots := make([]kitSound, 0, len(k[f]))
	for _, s := range k[f] {
		slots = append(slots, kitSound{s.Name, s.Stroke, s.Kind, s.Values()})
	}
	return json.MarshalIndent(slots, "  ", "  ")
}
