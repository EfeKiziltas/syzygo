// Package instrument owns the immutable built-in kit. Slot numbers are part
// of the Syzygy file format. See docs/syzygy-LICENSE-MIT.txt for the source.
package instrument

import (
	_ "embed"
	"strings"
)

//go:embed kit.json
var catalogue string

type Family string

const (
	Kick    Family = "kick"
	Snare   Family = "snare"
	HiHat   Family = "hi_hat"
	Ride    Family = "ride"
	Cowbell Family = "cowbell"
	Tom     Family = "tom"
)

var Families = [...]Family{Kick, Snare, HiHat, Ride, Cowbell, Tom}

func (f Family) Name() string {
	switch f {
	case Kick:
		return "Kick"
	case Snare:
		return "Snare"
	case HiHat:
		return "Hi-hat"
	case Ride:
		return "Ride"
	case Cowbell:
		return "Cowbell"
	case Tom:
		return "Tom"
	}
	return ""
}

// Design retains the released knob values. Synthesising a hit needs no
// knowledge of kit names, slots or MIDI notes.
type Design struct {
	Kind  string
	Knobs struct {
		Seconds, Level, Body, Brightness     float64
		Pitch                                float64 `json:"pitch_hz"`
		Drop, Overtones, Click, Wires, Punch float64
		Stick, Clank, Ping, Wash, Ring       float64
	}
}

// A kit preset is immutable. A made sound is a private copy with its own
// identity, optional recording and editable name, technique and MIDI note.
type Preset struct {
	ID           uint64
	Stroke, File string
	Follow       bool
	Family       Family
	Slot         int
	Name, Label  string
	Technique
	Design
}

type Kit map[Family][]*Preset

// Part identifies the playing area on the score and in MIDI.
func (p *Preset) Part() string {
	if p.Area == "" {
		return p.Family.Name()
	}
	return p.Family.Name() + " · " + p.Area
}

// Load returns the immutable kit embedded when the app was built.
func Load() (Kit, error) { return ParseKit([]byte(catalogue)) }

// Description combines the stroke and name without repeating a playing
// area, including after a preset has become an editable sound.
func (p *Preset) Description() string {
	if p.Family == "" {
		return p.Name
	}
	return p.Family.Name() + " · " + soundLabel(p.Area, p.Name)
}

func soundLabel(area, name string) string {
	if area == "" {
		return name
	}
	for _, word := range strings.Fields(strings.ToLower(name)) {
		found := false
		for _, part := range strings.Fields(area) {
			if strings.EqualFold(word, part) {
				found = true
				break
			}
		}
		if !found {
			return area + " · " + name
		}
	}
	return area
}
