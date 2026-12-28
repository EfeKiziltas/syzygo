// Package app connects editable patterns to the renderer. Preparation never
// runs in the device callback.
package app

import (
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
// crosses into the mixer. Its size is bounded by the shipped kit.
type Library struct {
	presets map[*instrument.Preset]*synth.Sound
	clicks  [3]*[2]synth.Hit
}

func (l *Library) sound(p *instrument.Preset) *synth.Sound {
	if l.presets == nil {
		l.presets = map[*instrument.Preset]*synth.Sound{}
	}
	if l.presets[p] == nil {
		l.presets[p] = synth.Render(p.Design)
	}
	return l.presets[p]
}

func (l *Library) Prepare(p document.Pattern, practice Practice) *audio.Plan {
	return l.plan(p, practice, nil)
}

func (l *Library) plan(p document.Pattern, practice Practice, batch recordings) *audio.Plan {
	plan := &audio.Plan{BPM: p.BPM, Master: audio.NewStrip(p.Master.Gain(), p.Master.EQ), Parts: make([]audio.Part, len(p.Tracks))}
	for i, t := range p.Tracks {
		audible := p.Audible(i)
		gain := t.Gain()
		if !audible {
			gain = 0
		}
		sound := batch[t.Recording()].sound
		if sound == nil {
			sound = l.sound(t.Sound)
		}
		plan.Parts[i] = audio.Part{
			ID: uint64(t.ID), Cell: t.Cell, Grid: t.Grid, OwnBPM: t.OwnBPM,
			Audible: audible, Sound: sound, Hat: t.Sound.Hat,
			Strip: audio.NewStrip(gain, t.EQ),
		}
	}
	if practice.Enabled {
		if l.clicks[practice.Sound] == nil {
			clicks := synth.Clicks(practice.Sound)
			l.clicks[practice.Sound] = &clicks
		}
		v := float32(practice.Volume) / 100
		plan.Click = audio.Click{On: true, WhilePlaying: practice.WhilePlaying,
			BeatsPerBar: practice.BeatsPerBar, CountBars: practice.CountBars, Gain: v * v, Sounds: l.clicks[practice.Sound]}
	}
	return plan
}
