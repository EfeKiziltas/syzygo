package document

import (
	"errors"
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func (t Track) Name() string {
	if t.Made != nil {
		return t.Made.Name
	}
	return t.Sound.Family.Name()
}

func (t Track) Sounds(kit instrument.Kit) []*instrument.Preset {
	if t.Made != nil {
		return t.Made.Sounds
	}
	return kit[t.Sound.Family]
}

// Part names the playing area. With mixed instruments it also names the
// family so a cymbal edge and snare edge remain distinguishable.
func (t Track) Part() string {
	if t.Made == nil {
		return t.Sound.Part()
	}
	name := t.Made.Name
	if f := t.Sound.Family; f != "" && slices.ContainsFunc(t.Made.Sounds, func(p *instrument.Preset) bool { return p.Family != f }) {
		name += " · " + f.Name()
	}
	if t.Sound.Area != "" {
		name += " · " + t.Sound.Area
	}
	return name
}

func (t Track) LightRGB() uint32 {
	if t.Made == nil {
		return t.Sound.LightRGB()
	}
	_, light := t.Made.Tint.Colours()
	return light
}

// Use attaches a particular definition and slot, preserving a separate
// track override and any explicit limb still valid for this technique.
func (t *Track) Use(m *instrument.Made, slot int) {
	t.Made, t.Sound = m, m.Sounds[slot]
	if !t.Sound.Allows(t.Pin) {
		t.Pin = 0
	}
}

// FirstUse gives each group a stable description within this track order.
func (p Pattern) FirstUse(i int) int {
	if m := p.Tracks[i].Made; m != nil {
		for j := range i {
			if p.Tracks[j].Made == m {
				return j
			}
		}
	}
	return i
}

func (p Pattern) newcomer(base string, taken func(string) bool) (string, instrument.Tint) {
	name := instrument.FreeName(base, func(name string) bool {
		return taken != nil && taken(name) || slices.ContainsFunc(p.Tracks, func(t Track) bool { return t.Made != nil && t.Made.Name == name })
	})
	for _, tint := range instrument.Tints {
		if !slices.ContainsFunc(p.Tracks, func(t Track) bool { return t.Made != nil && t.Made.Tint == tint }) {
			return name, tint
		}
	}
	return name, instrument.Tints[0]
}

func (p Pattern) makeFrom(row Track, taken func(string) bool) (Track, error) {
	slot := row.Sound.Slot
	var m *instrument.Made
	if row.Made == nil {
		m = &instrument.Made{}
		m.Name, m.Tint = p.newcomer("My "+row.Name(), taken)
		sound := *row.Sound
		if row.File != "" {
			sound.Record(row.File)
			row.File = ""
		}
		m.Sounds = []*instrument.Preset{&sound}
		slot = 0
	} else {
		m = row.Made.Independent()
		m.Name, m.Tint = p.newcomer(row.Name(), taken)
		if row.File != "" {
			if at, err := m.AddFile(slot, row.File); err == nil {
				row.File = ""
				slot = at
			}
		}
	}
	if err := m.Finish(); err != nil {
		return Track{}, err
	}
	row.Use(m, slot)
	return row, nil
}

func (e *Editor) Make(id ID, taken func(string) bool) error {
	i := e.current.Index(id)
	if i < 0 {
		return errors.New("track was removed")
	}
	row, err := e.current.makeFrom(e.current.Tracks[i], taken)
	if err == nil {
		e.EditTrack(id, func(t *Track) { *t = row })
	}
	return err
}

func (e *Editor) NewInstrument(preset *instrument.Preset, taken func(string) bool) (ID, error) {
	if len(e.current.Tracks) >= MaxTracks {
		return 0, errors.New("the pattern already has 16 tracks")
	}
	row, err := e.current.makeFrom(Track{Sound: preset, Cell: "X...", Grid: music.Sixteenth, Strip: Strip{Volume: 100}}, taken)
	if err != nil {
		return 0, err
	}
	e.next++
	row.ID = e.next
	e.Change(func(p *Pattern) { p.Tracks = append(p.Tracks, row) })
	return row.ID, nil
}

// EditInstrument applies a precise edit to the latest shared snapshot. A
// movement in another inspector therefore cannot reset an unrelated knob.
func (e *Editor) EditInstrument(target SoundTarget, edit func(*instrument.Made, *instrument.Preset) error) error {
	return e.revise(target, func(m *instrument.Made, slot int) (int, error) {
		return -1, edit(m, m.Sounds[slot])
	})
}

func (e *Editor) AddSound(target SoundTarget, source *instrument.Preset) error {
	return e.revise(target, func(m *instrument.Made, slot int) (int, error) {
		if source == nil {
			source = m.Sounds[slot]
		}
		return m.Add(source)
	})
}

func (e *Editor) RemoveSound(target SoundTarget) error {
	return e.revise(target, func(m *instrument.Made, slot int) (int, error) {
		if len(m.Sounds) == 1 {
			return -1, errors.New("keep at least one sound")
		}
		m.Sounds = slices.Delete(m.Sounds, slot, slot+1)
		return -1, nil
	})
}

// revise commits the list and every track selection as one Undo step.
// A non-negative selection affects only the track that started the edit.
func (e *Editor) revise(target SoundTarget, edit func(*instrument.Made, int) (int, error)) error {
	row, err := e.Selected(target)
	if err != nil {
		return err
	}
	if row.Made == nil {
		return errors.New("make an editable instrument first")
	}
	next := row.Made.Clone()
	choose, err := edit(next, row.Sound.Slot)
	if err != nil {
		return err
	}
	if err = next.Finish(); err != nil {
		return err
	}
	e.Change(func(p *Pattern) {
		for i := range p.Tracks {
			t := &p.Tracks[i]
			if t.Made != row.Made {
				continue
			}
			at := next.Slot(t.Sound.ID)
			if at < 0 {
				at = min(t.Sound.Slot, len(next.Sounds)-1)
			}
			if choose >= 0 && t.ID == row.ID {
				at = choose
				t.File = ""
			}
			t.Use(next, at)
		}
	})
	return nil
}
