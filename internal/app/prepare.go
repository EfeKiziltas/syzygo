// Package app connects editable patterns to the renderer. Preparation never
// runs in the device callback.
package app

import (
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// Practice is independent of the pattern, history and exports.
type Practice = music.Practice

func DefaultPractice() Practice { return music.DefaultPractice() }

// Library is owned by one preparation worker. Only immutable sound data
// crosses into the mixer. Equal designs share sound, even when notes,
// names, tracks or editing identities differ.
type Library struct {
	rate    int
	presets map[instrument.Design]*synth.Sound
	fixed   map[instrument.Design]bool
	clicks  [3]*[2]synth.Hit
}

// NewLibrary binds a live cache to the validated rate of one output. Kit
// sounds are prepared on first use and retained for subsequent selections.
// A zero Library still renders offline files at the standard WAV rate.
func NewLibrary(rate int) *Library {
	return &Library{rate: rate, fixed: make(map[instrument.Design]bool)}
}

func (l *Library) sampleRate() int {
	if l == nil || l.rate == 0 {
		return audio.Rate
	}
	return l.rate
}

func (l *Library) sound(p *instrument.Preset) *synth.Sound {
	if l.presets == nil {
		l.presets = map[instrument.Design]*synth.Sound{}
	}
	if l.presets[p.Design] == nil {
		l.presets[p.Design] = synth.RenderAt(p.Design, l.sampleRate())
	}
	if l.fixed != nil && p.ID == 0 {
		l.fixed[p.Design] = true
	}
	return l.presets[p.Design]
}

// Keep selected designs and a bounded set of previously played alternatives.
// A drag through many knob positions cannot grow the cache indefinitely.
func (l *Library) retain(p document.Pattern) {
	if l == nil || len(l.presets) == len(l.fixed) {
		return
	}
	keep := make(map[instrument.Design]bool)
	for _, t := range p.Tracks {
		keep[t.Sound.Design] = true
	}
	for _, t := range p.Tracks {
		if t.Made != nil {
			for _, s := range t.Made.Sounds {
				if len(keep) < 2*document.MaxTracks && l.presets[s.Design] != nil {
					keep[s.Design] = true
				}
			}
		}
	}
	for key := range l.presets {
		if !l.fixed[key] && !keep[key] {
			delete(l.presets, key)
		}
	}
}

func (l *Library) Prepare(p document.Pattern, practice Practice) *audio.Plan {
	l.retain(p)
	return l.plan(p, practice, nil)
}

func (l *Library) plan(p document.Pattern, practice Practice, batch recordings) *audio.Plan {
	return l.update(nil, document.Pattern{}, p, practice, batch)
}

// Reuse the previous parts slice until a cell, timing, audibility or sound
// actually changes. A level edit keeps the existing filter coefficients.
func (l *Library) update(previous *audio.Plan, old, p document.Pattern, practice Practice, batch recordings) *audio.Plan {
	rate := l.sampleRate()
	plan := audio.Plan{Rate: rate, BPM: p.BPM}
	if previous != nil && previous.Rate == rate && len(previous.Parts) == len(p.Tracks) {
		plan.Parts = previous.Parts
	} else {
		previous = nil
		plan.Parts = make([]audio.Part, len(p.Tracks))
	}
	if previous != nil && old.Master.EQ == p.Master.EQ {
		plan.Master = previous.Master.WithGain(p.Master.Gain())
	} else {
		plan.Master = audio.NewStripAt(p.Master.Gain(), p.Master.EQ, rate)
	}
	for i, t := range p.Tracks {
		audible := p.Audible(i)
		gain := t.Gain()
		if !audible {
			gain = 0
		}
		if previous != nil && old.Tracks[i].EQ == t.EQ {
			plan.Strips[i] = previous.Strips[i].WithGain(gain)
		} else {
			plan.Strips[i] = audio.NewStripAt(gain, t.EQ, rate)
		}
		sound := batch[t.Recording()].sound
		if sound == nil {
			sound = l.sound(t.Sound)
		}
		part := audio.Part{
			ID: uint64(t.ID), Cell: t.Cell, Grid: t.Grid, OwnBPM: t.OwnBPM,
			Audible: audible, Sound: sound, Hat: t.Sound.Hat,
		}
		if plan.Parts[i] != part {
			if previous != nil && plan.SameParts(previous) {
				plan.Parts = slices.Clone(plan.Parts)
			}
			plan.Parts[i] = part
		}
	}
	plan.Click = l.click(practice)
	if previous != nil && plan.SameParts(previous) && plan.BPM == previous.BPM && plan.Master == previous.Master && plan.Strips == previous.Strips && plan.Click == previous.Click {
		return previous
	}
	return &plan
}

func (l *Library) click(practice Practice) audio.Click {
	if !practice.Enabled {
		return audio.Click{}
	}
	if l.clicks[practice.Sound] == nil {
		clicks := synth.ClicksAt(practice.Sound, l.sampleRate())
		l.clicks[practice.Sound] = &clicks
	}
	v := float32(practice.Volume) / 100
	return audio.Click{On: true, WhilePlaying: practice.WhilePlaying,
		BeatsPerBar: practice.BeatsPerBar, CountBars: practice.CountBars, Gain: v * v, Sounds: l.clicks[practice.Sound]}
}
