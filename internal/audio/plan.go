// Package audio renders prepared patterns to mono samples. It has no
// dependency on the editor, file formats, window or sound device.
package audio

import (
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

const (
	Rate    = synth.Rate
	MaxRate = 192000
)

// ValidRate bounds the fixed tail storage in the mixer. Even at the
// minimum, the shortest step lasts several frames.
func ValidRate(rate int) bool { return rate >= 1000 && rate <= MaxRate }

type Part struct {
	ID      uint64
	Cell    music.Cell
	Grid    music.Grid
	OwnBPM  int
	Sound   *synth.Sound
	Hat     instrument.Hat
	Audible bool
	// Zero for live playback. Export decides inclusion in musical time,
	// before rounding the last hit onto an audio frame.
	StepLimit uint64
}

func (p Part) bpm(master int) uint64 {
	if p.OwnBPM != 0 {
		return uint64(p.OwnBPM)
	}
	return uint64(master)
}

type Click struct {
	On, WhilePlaying       bool
	BeatsPerBar, CountBars int
	Gain                   float32
	Sounds                 *[2]synth.Hit
}

// A Plan is immutable once published. Live and offline mixers can safely
// share the same samples. Each owns its playback state.
type Plan struct {
	Rate   int
	BPM    int
	Master Strip
	// Strip changes reuse the immutable parts, samples and clocks.
	Parts  []Part
	Strips [music.MaxTracks]Strip
	Click  Click
}

// CanStrike checks the requested track level, even while a ringing voice
// is fading towards it. The master controls the combined signal later.
func (p *Plan) CanStrike(i int) bool {
	return p.Parts[i].Audible && p.Strips[i].gain > 0
}

// ForExport returns a finite arrangement without practice settings or
// excluded voices. A silent track still contributed to the caller's span.
func (p Plan) ForExport(span music.Beat) (Plan, int) {
	export := Plan{Rate: p.Rate, BPM: p.BPM, Master: p.Master}
	tail := p.Rate
	for i, part := range p.Parts {
		if !part.Audible {
			continue
		}
		d := part.Grid.Time(1, p.BPM, part.OwnBPM)
		part.StepLimit = span.StepsBefore(d)
		tail = max(tail, len(part.Sound.Accent.Samples), len(part.Sound.Stroke.Samples), len(part.Sound.Ghost.Samples))
		export.Strips[len(export.Parts)] = p.Strips[i]
		export.Parts = append(export.Parts, part)
	}
	return export, min(tail, 10*p.Rate)
}

// A beat is exactly 60*rate ticks. A frame advances BPM ticks, including
// across a live tempo edit. No fractional frame error carries to the next hit.
func (p *Plan) ticksPerBeat() uint64 { return 60 * uint64(p.Rate) }

type lane struct {
	ticks, tempo, next uint64
	// Step i is due at i*spacing / divisions ticks.
	spacing, divisions uint64
	contacts           [3]uint8
	strip              channel
}

func (l *lane) align(p Part, plan *Plan, ticks uint64, continuing bool) {
	// Retain a boundary rounded onto this frame even if it is slightly
	// behind it. The previous clock decided what was already rendered.
	start := 2 * ticks
	if continuing && start >= l.tempo {
		start -= l.tempo
	}
	l.ticks = ticks
	l.tempo = p.bpm(plan.BPM)
	l.divisions = uint64(p.Grid.Steps)
	l.spacing = plan.ticksPerBeat() * uint64(p.Grid.Beats)
	l.next = (start*l.divisions + 2*l.spacing - 1) / (2 * l.spacing)
}

func (l *lane) due() bool {
	// Exactly half a frame ahead rounds up to the following frame.
	return (2*l.ticks+l.tempo)*l.divisions > 2*l.next*l.spacing
}

func (l *lane) contact(step music.Step) uint8 {
	i := 0
	if step == music.Stroke {
		i = 1
	} else if step == music.Accent {
		i = 2
	}
	v := l.contacts[i]
	l.contacts[i] = (v + 1) % 3
	return v
}

// SameParts reports shared, immutable arrangement storage. A BPM, practice
// or strip edit needs no voice remapping when the arrangement is unchanged.
func (p *Plan) SameParts(other *Plan) bool {
	return len(p.Parts) == len(other.Parts) && (len(p.Parts) == 0 || &p.Parts[0] == &other.Parts[0])
}
