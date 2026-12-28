package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

type madeFile struct {
	Name   string          `json:"name"`
	Colour instrument.Tint `json:"colour"`
	Note   uint8           `json:"midi_key"`
	Sounds []soundFile     `json:"sounds"`
}

type soundFile struct {
	Name   string             `json:"name"`
	Follow bool               `json:"use_preset_name,omitempty"`
	Stroke *string            `json:"articulation,omitempty"`
	Note   *uint8             `json:"midi_key,omitempty"`
	Kind   string             `json:"kind"`
	Knobs  map[string]float64 `json:"knobs"`
	File   *string            `json:"file,omitempty"`
}

// definition keeps paths as written until sharing has been established.
func (f madeFile) definition() (*instrument.Made, error) {
	if instrument.NoteName(f.Note) == "" {
		return nil, errors.New("instrument MIDI note must be between 35 and 81")
	}
	if len(f.Sounds) < 1 || len(f.Sounds) > instrument.MaxSounds {
		return nil, errors.New("expected 1–16 sounds")
	}
	m := &instrument.Made{Name: f.Name, Tint: f.Colour}
	for i, r := range f.Sounds {
		design, err := instrument.NewDesign(r.Kind, r.Knobs)
		if err != nil {
			return nil, fmt.Errorf("sound %d: %w", i+1, err)
		}
		s := &instrument.Preset{Name: r.Name, Follow: r.Follow, Design: design}
		if r.Stroke != nil {
			if *r.Stroke == "" {
				return nil, fmt.Errorf("sound %d has an empty technique", i+1)
			}
			s.Stroke = *r.Stroke
		}
		s.Note = f.Note
		if r.Note != nil {
			s.Note = *r.Note
		}
		if r.File != nil {
			if *r.File == "" {
				return nil, fmt.Errorf("sound %d has an empty WAV path", i+1)
			}
			s.File = *r.File
		}
		m.Sounds = append(m.Sounds, s)
	}
	if err := m.Finish(); err != nil {
		return nil, err
	}
	return m, nil
}

func locate(m *instrument.Made, folder string) (*instrument.Made, error) {
	out := m.Clone()
	for _, s := range out.Sounds {
		if s.File == "" {
			continue
		}
		name, err := samplePath(s.File, folder)
		if err != nil {
			return nil, fmt.Errorf("sound %s: %w", s.Name, err)
		}
		s.File = name
	}
	return out, nil
}

func saveMade(m *instrument.Made, folder string) (madeFile, error) {
	var f madeFile
	if err := m.Clone().Finish(); err != nil {
		return f, err
	}
	f.Name, f.Colour, f.Note = m.Name, m.Tint, m.Sounds[0].Note
	for _, s := range m.Sounds {
		r := soundFile{Name: s.Name, Follow: s.Follow, Kind: s.Kind, Knobs: s.Values()}
		if s.Stroke != "" {
			r.Stroke = &s.Stroke
		}
		if s.Note != f.Note {
			r.Note = &s.Note
		}
		if s.File != "" {
			file, err := writtenSample(s.File, folder)
			if err != nil {
				return f, err
			}
			r.File = &file
		}
		f.Sounds = append(f.Sounds, r)
	}
	return f, nil
}

type group struct {
	label             *uint64
	written, resolved *instrument.Made
}

func sameLabel(a, b *uint64) bool { return a == b || a != nil && b != nil && *a == *b }

// groupFor resolves independent twins by both their written values and
// their local copy label. A label alone cannot link unrelated instruments.
func groupFor(raw json.RawMessage, label *uint64, folder string, groups *[]group) (*instrument.Made, error) {
	var file madeFile
	if err := decode(raw, &file); err != nil {
		return nil, err
	}
	asWritten, err := file.definition()
	if err != nil {
		return nil, err
	}
	for _, g := range *groups {
		if sameLabel(g.label, label) && g.written.Equal(asWritten) {
			return g.resolved, nil
		}
	}
	resolved, err := locate(asWritten, folder)
	if err != nil {
		return nil, err
	}
	*groups = append(*groups, group{label, asWritten, resolved})
	return resolved, nil
}

func (f *patternFile) setInstrument(p document.Pattern, i int, folder string) error {
	t, r := p.Tracks[i], &f.Tracks[i]
	if t.Made == nil {
		if t.Sound.ID != 0 {
			return errors.New("missing editable instrument")
		}
		r.Instrument, _ = json.Marshal(t.Sound.Family)
		if t.Sound.Slot > 2 || t.Sound.Family == instrument.Cowbell || t.Sound.Family == instrument.Tom {
			f.Version = max(f.Version, 2)
		}
		return nil
	}
	if slot := t.Sound.Slot; slot < 0 || slot >= len(t.Made.Sounds) || t.Sound != t.Made.Sounds[slot] {
		return errors.New("invalid instrument selection")
	}
	if first := p.FirstUse(i); first < i {
		r.Instrument = f.Tracks[first].Instrument
		r.Copy = f.Tracks[first].Copy
		return nil
	}
	m, err := saveMade(t.Made, folder)
	if err != nil {
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	r.Instrument = data
	f.Version = max(f.Version, 2)
	if t.Made.NeedsNewFormat() {
		f.Version = max(f.Version, 3)
	}
	// Values may become equal only after converting their WAV paths.
	for _, earlier := range f.Tracks[:i] {
		if bytes.Equal(data, earlier.Instrument) {
			label := uint64(i)
			r.Copy = &label
			f.Version = 4
			break
		}
	}
	return nil
}
