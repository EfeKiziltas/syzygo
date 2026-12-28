package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// A sampleCache has a single owner on a preparation worker. A batch hands
// immutable recordings to the window. Audio never checks a file or a clock.
type sampleCache struct {
	entries map[sampleKey]recording
	now     func() time.Time
	read    func(string, int64) ([]byte, error)
}

type sampleKey struct {
	path string
	rate int
}

type recording struct {
	sound  *synth.Sound
	err    error
	info   os.FileInfo
	readAt time.Time
}

type recordings map[string]recording

type refresh uint8

const (
	checkChanges refresh = iota
	playAgain
	reopen
	reselect
)

func settled(info os.FileInfo, at time.Time) bool {
	return info == nil || !at.Before(info.ModTime().Add(3*time.Second))
}

func unchanged(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && changeTime(a) == changeTime(b)
}

func (c *sampleCache) get(key sampleKey, why refresh) recording {
	if c.entries == nil {
		c.entries = make(map[sampleKey]recording)
		if c.now == nil {
			c.now = time.Now
		}
		if c.read == nil {
			c.read = storage.ReadRegular
		}
	}
	now := c.now()
	info, _ := os.Stat(key.path)
	old, known := c.entries[key]
	if known && why != reselect && unchanged(old.info, info) {
		stable := settled(info, old.readAt)
		switch {
		case old.err == nil && (why == checkChanges || stable):
			return old
		case old.err != nil && why == checkChanges && (stable || !settled(info, now)):
			return old
		}
	}
	r := recording{info: info, readAt: now}
	b, err := c.read(key.path, synth.MaxWAVBytes)
	if err == nil {
		r.sound, err = synth.DecodeWAV(b, key.rate)
	}
	if err != nil {
		r.err = fmt.Errorf("%s: %w", storage.Display(filepath.Base(key.path)), err)
		if why < reopen {
			r.sound = old.sound
		}
	} else if old.sound != nil && slices.Equal(old.sound.Accent.Samples, r.sound.Accent.Samples) {
		// Mixer.Update preserves the tail of a voice with the same buffer.
		r.sound = old.sound
	}
	c.entries[key] = r
	return r
}

func (c *sampleCache) collect(p document.Pattern, rate int, why refresh, export bool) (recordings, error) {
	out := make(recordings)
	for i, t := range p.Tracks {
		path := t.Recording()
		if path == "" || (export && !p.Audible(i)) {
			continue
		}
		if _, ok := out[path]; ok {
			continue
		}
		r := c.get(sampleKey{path, rate}, why)
		if export && r.err != nil {
			return nil, fmt.Errorf("cannot export track %d: %w", i+1, r.err)
		}
		out[path] = r
	}
	for key := range c.entries {
		if _, ok := out[key.path]; !ok || key.rate != rate {
			delete(c.entries, key)
		}
	}
	return out, nil
}

func (batch recordings) warning(p document.Pattern) string {
	var first string
	count := 0
	var seen [document.MaxTracks]string
	for _, t := range p.Tracks {
		path := t.Recording()
		r := batch[path]
		if r.err == nil || slices.Contains(seen[:count], path) {
			continue
		}
		seen[count] = path
		count++
		if first == "" {
			message := "using the instrument sound"
			if r.sound != nil {
				message = "keeping the last loaded audio"
			}
			first = fmt.Sprintf("%s · %s", message, storage.Display(r.err.Error()))
		}
	}
	if count > 1 {
		return fmt.Sprintf("%d recordings unavailable · %s", count, first)
	}
	return first
}
