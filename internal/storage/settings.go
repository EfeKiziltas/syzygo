package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

const maxSettingsBytes = 64 << 10

var tones = []string{"click", "wood_block", "beep"}
var counts = []string{"off", "one_bar", "two_bars"}

type settingsFile struct {
	Version   int `json:"version"`
	Metronome struct {
		On           *bool  `json:"on"`
		Sound        string `json:"sound"`
		Volume       *int   `json:"volume"`
		Beats        int    `json:"beats_per_bar"`
		Count        string `json:"count_in"`
		WhilePlaying bool   `json:"while_playing"`
	} `json:"metronome"`
}

func ReadSettings(path string) (music.Practice, error) {
	p := music.DefaultPractice()
	b, err := localRead(path, maxSettingsBytes)
	if err != nil {
		return p, err
	}
	var probe struct{ Version int }
	if err = json.Unmarshal(b, &probe); err != nil {
		return p, err
	}
	if probe.Version != 1 {
		return p, fmt.Errorf("unknown settings version %d", probe.Version)
	}
	if err = checkKeys(json.NewDecoder(bytes.NewReader(b)), "", 0); err != nil {
		return p, err
	}
	var f settingsFile
	f.Metronome.WhilePlaying = true
	if err = decode(b, &f); err != nil {
		return p, err
	}
	m := f.Metronome
	sound, count := slices.Index(tones, m.Sound), slices.Index(counts, m.Count)
	if m.On == nil || m.Volume == nil || sound < 0 || count < 0 || m.Beats < 1 || m.Beats > 16 || *m.Volume < 0 || *m.Volume > 100 {
		return p, errors.New("invalid metronome settings")
	}
	return music.Practice{Enabled: *m.On, Volume: *m.Volume, Sound: sound, BeatsPerBar: m.Beats, CountBars: count, WhilePlaying: m.WhilePlaying}, nil
}

func SaveSettings(path string, p music.Practice) error {
	if p.Sound < 0 || p.Sound >= len(tones) || p.CountBars < 0 || p.CountBars >= len(counts) || p.Volume < 0 || p.Volume > 100 || p.BeatsPerBar < 1 || p.BeatsPerBar > 16 {
		return errors.New("invalid metronome settings")
	}
	f := settingsFile{Version: 1}
	m := &f.Metronome
	m.On, m.Sound, m.Volume, m.Beats, m.Count, m.WhilePlaying = &p.Enabled, tones[p.Sound], &p.Volume, p.BeatsPerBar, counts[p.CountBars], p.WhilePlaying
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return replaceLocal(path, append(data, '\n'), maxSettingsBytes, func() error { _, err := ReadSettings(path); return err })
}
