package lab

import (
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const Alone music.Cell = "X.x.x.g.X.xgx.g."

// Pattern puts either sound on the very same part. Track IDs and the
// unedited backing stay stable so the mixer can let their tails ring.
func (s *Session) Pattern() (document.Pattern, int) {
	p := document.Starter(s.Kit)
	row := s.Current.Row()
	place := 0
	if s.Groove {
		p.Tracks, place = s.backing(p.Tracks, row.Sound)
	} else {
		p.Tracks = []document.Track{part(5, Alone)}
	}
	if s.Side.Kit {
		p.Tracks[place].Switch(s.Heard())
	} else {
		p.Tracks[place].Use(row.Made, row.Sound.Slot)
	}
	return p, place
}

func part(id document.ID, cell music.Cell) document.Track {
	return document.Track{ID: id, Cell: cell, Grid: music.Sixteenth, Strip: document.Strip{Volume: 100}}
}

func (s *Session) backing(rows []document.Track, own *instrument.Preset) ([]document.Track, int) {
	rival := s.Side.Family
	// A second copy can mask the audition or close its hi-hat.
	rows = slices.DeleteFunc(rows, func(t document.Track) bool { return t.Sound.Family == own.Family && own.Family != rival })
	hands, pedal := 0, false
	for _, t := range rows {
		if t.Limb().Hand() {
			hands++
		} else if t.Sound.Family == rival {
			pedal = true
		}
	}
	// Make room for a stick on a pedal part, on both sides of the comparison.
	if pedal && hands >= 2 && (own.Limb.Hand() || slices.ContainsFunc(s.Kit[rival], func(p *instrument.Preset) bool { return p.Limb.Hand() })) {
		rows = slices.DeleteFunc(rows, func(t document.Track) bool { return t.Sound.Family == instrument.Ride })
	}
	for i, t := range rows {
		if t.Sound.Family == rival {
			return rows, i
		}
	}
	// A fill leaves the second and fourth beats clear for the snare.
	return append(rows, part(6, "X.x...g.X.xg..g.")), len(rows)
}
