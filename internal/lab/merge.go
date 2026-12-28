package lab

import (
	"errors"
	"fmt"
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// Combine into a draft only. A second, explicit save checks these values
// again against the newer release. No released slot changes position.
func combine(opened, local, disk *instrument.Made, selected int) (*instrument.Made, int, error) {
	out := disk.Clone()
	for i, old := range opened.Sounds {
		if i >= len(disk.Sounds) || disk.Sounds[i].Name != old.Name || disk.Sounds[i].Stroke != old.Stroke {
			return nil, 0, errors.New("the kit was reordered elsewhere. Compare before reopening it. Your draft is still here")
		}
		sound := out.Sounds[i]
		var err error
		sound.Design, err = mergeDesign(old.Design, local.Sounds[i].Design, sound.Design)
		if err != nil {
			return nil, 0, fmt.Errorf("%s: %w", old.Name, err)
		}
	}
	chosen := selected
	for i, sound := range local.Sounds[len(opened.Sounds):] {
		place := slices.IndexFunc(disk.Sounds, func(p *instrument.Preset) bool { return p.Name == sound.Name && p.Matches(sound) })
		if place < 0 {
			var err error
			place, err = out.Add(sound)
			if err != nil {
				return nil, 0, fmt.Errorf("no room for both additions. Your draft is still here: %w", err)
			}
		}
		if i+len(opened.Sounds) == selected {
			chosen = place
		}
	}
	return out, chosen, nil
}

func mergeDesign(old, local, disk instrument.Design) (instrument.Design, error) {
	switch {
	case old == local:
		return disk, nil
	case old == disk || local.Kind != old.Kind:
		return local, nil
	case disk.Kind != old.Kind:
		return local, nil
	}
	// Leave unrelated knobs alone. If both windows touched the same knob,
	// show the local value in the draft and the new disk value in comparison.
	for _, knob := range local.Controls() {
		if value := knob.Value(local); value != knob.Value(old) {
			if err := disk.Set(knob.ID, value); err != nil {
				return instrument.Design{}, err
			}
		}
	}
	return disk, nil
}
