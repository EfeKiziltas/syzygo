// Package instrument owns the immutable built-in kit. Slot numbers are part
// of the Syzygy file format. See docs/syzygy-LICENSE-MIT.txt for the source.
package instrument

import (
	_ "embed"
	"encoding/json"
	"fmt"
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

// Load parses only the embedded catalogue. Multiple tracks can safely refer
// to the same preset across edits and in a concurrently rendering export.
func Load() (Kit, error) {
	var rows map[Family][]struct {
		Name, Articulation string
		Design
	}
	dec := json.NewDecoder(strings.NewReader(catalogue))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rows); err != nil {
		return nil, fmt.Errorf("read kit: %w", err)
	}
	kit := Kit{}
	for _, family := range Families {
		if len(rows[family]) == 0 {
			return nil, fmt.Errorf("no presets for %s", family)
		}
		for slot, row := range rows[family] {
			p := &Preset{
				Slot: slot, Name: row.Name, Follow: true, Design: row.Design,
			}
			if err := p.SetStroke(row.Articulation); err != nil || p.Family != family {
				return nil, fmt.Errorf("unknown %s technique %q", family, row.Articulation)
			}
			p.Label = soundLabel(p.Area, p.Name)
			kit[family] = append(kit[family], p)
		}
	}
	return kit, nil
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
