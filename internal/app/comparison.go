package app

import (
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// ComparisonLibrary is confined to the Sound Lab preparation worker.
// The catalogue itself is editable there, so even kit sounds must age out.
// Keep the backing and two most recently heard designs across A/B switches.
type ComparisonLibrary struct {
	library     Library
	last, other instrument.Design
}

func (l *ComparisonLibrary) Prepare(p document.Pattern, place, rate int) *audio.Plan {
	if rate != l.library.rate {
		*l = ComparisonLibrary{library: Library{rate: rate}}
	}
	if d := p.Tracks[place].Sound.Design; d != l.last {
		l.last, l.other = d, l.last
	}
	for design := range l.library.presets {
		if design != l.other && !slices.ContainsFunc(p.Tracks, func(t document.Track) bool { return t.Sound.Design == design }) {
			delete(l.library.presets, design)
		}
	}
	return l.library.plan(p, DefaultPractice(), nil)
}
