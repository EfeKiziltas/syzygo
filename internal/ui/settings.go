package ui

import (
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

type quantity uint8

const (
	masterTempo quantity = iota + 1
	beatsPerBar
	clickVolume
	trackLength
	trackTempo
	tupletSteps
	tupletBeats
	mixLevel
	equalisation
)

// Keep the identity of a displayed number independent of its value.
// A track follows its ID through reordering. Master controls use ID zero.
type setting struct {
	field quantity
	track document.ID
	band  int
}

// Keep only the identity of a control between frames. Undo can change
// the value or remove the instrument before the next arrow or drag.
type adjustment struct {
	setting
	sound     uint64
	knob, key string
}

func (a adjustment) bind(c canvas) integer {
	if a.knob == "" {
		return a.setting.bind(c.View)
	}
	p := c.session.Editor.Pattern()
	i := p.Index(a.track)
	if i < 0 {
		return integer{}
	}
	t := p.Tracks[i]
	if t.Made != nil && t.Sound.ID == a.sound && t.Recording() == "" {
		for _, k := range t.Sound.Controls() {
			if k.ID == a.knob {
				return c.knobNumber(t, k, a.key)
			}
		}
	}
	return integer{}
}

// A tap can follow typing or Undo before the next redraw. Read the
// current value then. An empty binding retires a control whose track,
// independent tempo or tuplet has gone away.
func (s setting) bind(v *View) integer {
	e := v.session.Editor
	p := e.Pattern()
	practice := &v.session.Practice
	switch s.field {
	case masterTempo:
		return integer{p.BPM, music.MinBPM, music.MaxBPM, func(n int) {
			e.Change(func(p *document.Pattern) { p.BPM = n })
		}}
	case beatsPerBar:
		return integer{practice.BeatsPerBar, 1, 16, func(n int) { practice.BeatsPerBar = n }}
	case clickVolume:
		return integer{practice.Volume, 0, 100, func(n int) { practice.Volume = n }}
	case mixLevel, equalisation:
		return s.mix(e, p)
	}

	i := p.Index(s.track)
	if i < 0 {
		return integer{}
	}
	t := p.Tracks[i]
	switch s.field {
	case trackLength:
		gesture := &v.edit
		return integer{len(t.Cell), 1, music.MaxSteps, func(n int) {
			e.EditTrack(s.track, func(t *document.Track) { gesture.resize(t, n) })
		}}
	case trackTempo:
		if t.OwnBPM != 0 {
			return integer{t.OwnBPM, music.MinBPM, music.MaxBPM, func(n int) {
				e.EditTrack(s.track, func(t *document.Track) { t.OwnBPM = n })
			}}
		}
	case tupletSteps:
		if t.Grid.Tuplet {
			return integer{t.Grid.Steps, 1, 32, func(n int) {
				e.EditTrack(s.track, func(t *document.Track) { t.Grid.Steps = n })
			}}
		}
	case tupletBeats:
		if t.Grid.Tuplet {
			return integer{t.Grid.Beats, 1, 32, func(n int) {
				e.EditTrack(s.track, func(t *document.Track) { t.Grid.Beats = n })
			}}
		}
	}
	return integer{}
}

func (s setting) mix(e *document.Editor, p document.Pattern) integer {
	strip := p.Master
	if s.track != 0 {
		i := p.Index(s.track)
		if i < 0 {
			return integer{}
		}
		strip = p.Tracks[i].Strip
	}
	set := func(n int) {
		change := func(strip *document.Strip) {
			if s.field == mixLevel {
				strip.Volume = n
			} else {
				strip.EQ[s.band] = n
			}
		}
		if s.track == 0 {
			e.Change(func(p *document.Pattern) { change(&p.Master) })
		} else {
			e.EditTrack(s.track, func(t *document.Track) { change(&t.Strip) })
		}
	}
	if s.field == mixLevel {
		return integer{strip.Volume, 0, 100, set}
	}
	return integer{strip.EQ[s.band], -12, 12, set}
}

func (n *integer) add(delta int) {
	if n.set == nil {
		return
	}
	next := min(n.high, max(n.low, n.value+delta))
	if next != n.value {
		n.value = next
		n.set(next)
	}
}
