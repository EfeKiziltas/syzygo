// Package document owns playable patterns, drafts and edit history.
package document

import (
	"slices"
	"unicode/utf8"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const (
	MaxTracks = music.MaxTracks
	// MaxDraftRunes bounds unfinished notation, including invalid steps.
	MaxDraftRunes = 256
)

// ID follows a track through reordering. IDs are local to an editing session.
type ID uint64

// Strip holds whole percentages and the low, mid and high gains in dB.
type Strip struct {
	Volume int
	EQ     [3]int
}

func (s Strip) Gain() float32 {
	v := float32(s.Volume) / 100
	return v * v
}

type Track struct {
	ID    ID
	Sound *instrument.Preset
	Made  *instrument.Made
	// File replaces the audio only. The selected slot still supplies
	// technique, hat behaviour, MIDI note and the live fallback.
	File   string
	Cell   music.Cell
	Grid   music.Grid
	OwnBPM int
	Strip
	Muted, Solo bool
	Pin         instrument.Limb
	// A non-empty Error means the draft is unfinished. Only Cell is played.
	Draft, Error string
}

func (t Track) BPM(master int) int {
	if t.OwnBPM != 0 {
		return t.OwnBPM
	}
	return master
}

func (t Track) Limb() instrument.Limb {
	if t.Pin == 0 {
		return t.Sound.Limb
	}
	return t.Pin
}

// Recording returns the source that replaces the selected design, if any.
func (t Track) Recording() string {
	if t.File != "" {
		return t.File
	}
	return t.Sound.File
}

func (t *Track) Select(p *instrument.Preset) {
	if p.ID != 0 {
		if t.Made == nil {
			return
		}
		slot := t.Made.Slot(p.ID)
		if slot < 0 {
			return
		}
		t.File = ""
		t.Use(t.Made, slot)
		return
	}
	t.File = ""
	t.Switch(p)
}

// Switch changes instrument, keeping a track recording if present.
func (t *Track) Switch(p *instrument.Preset) {
	if !p.Allows(t.Pin) {
		t.Pin = 0
	}
	t.Made = nil
	t.Sound = p
}

func (t Track) Notation() string {
	if t.Error != "" {
		return t.Draft
	}
	return string(t.Cell)
}

func (t *Track) Type(text string) {
	if utf8.RuneCountInString(text) > MaxDraftRunes {
		text = string([]rune(text)[:MaxDraftRunes])
	}
	c, err := music.ParseCell(text)
	if err != nil {
		t.Draft, t.Error = text, err.Error()+"."
		return
	}
	t.SetCell(c)
}

func (t *Track) SetCell(c music.Cell) {
	t.Cell, t.Draft, t.Error = c, "", ""
}

type Pattern struct {
	BPM    int
	Master Strip
	Tracks []Track
}

func Starter(kit instrument.Kit) Pattern {
	row := func(id ID, f instrument.Family, slot int, c music.Cell, vol int) Track {
		return Track{ID: id, Sound: kit[f][slot], Grid: music.Sixteenth, Cell: c, Strip: Strip{Volume: vol}}
	}
	return Pattern{BPM: 100, Master: Strip{Volume: 100}, Tracks: []Track{
		row(1, instrument.Ride, 0, "X.x.x..", 80),
		row(2, instrument.HiHat, 9, "X...", 100),
		row(3, instrument.Snare, 0, "....X...", 100),
		row(4, instrument.Kick, 0, "X..", 100),
	}}
}

// ThreeLimbs is the output check from Syzygy v2.1.0, crates/app/examples/smoke.rs.
// Use the first preset for each stroke and unity gain on every strip.
func ThreeLimbs(kit instrument.Kit) Pattern {
	unity := Strip{Volume: 100}
	return Pattern{BPM: 100, Master: unity, Tracks: []Track{
		{ID: 1, Sound: kit[instrument.Kick][0], Cell: "X...", Grid: music.Sixteenth, Strip: unity},
		{ID: 2, Sound: kit[instrument.HiHat][9], Cell: "X..", Grid: music.Sixteenth, Strip: unity},
		{ID: 3, Sound: kit[instrument.Ride][3], Cell: "X.xx.", Grid: music.Sixteenth, Strip: unity},
	}}
}

func (p Pattern) Clone() Pattern {
	p.Tracks = slices.Clone(p.Tracks)
	return p
}

func (p Pattern) Equal(other Pattern) bool {
	return p.equal(other, false)
}

func (p Pattern) Index(id ID) int {
	for i, t := range p.Tracks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (p Pattern) Audible(i int) bool {
	t := p.Tracks[i]
	if t.Muted || t.Solo {
		return !t.Muted
	}
	return !slices.ContainsFunc(p.Tracks, func(t Track) bool { return t.Solo })
}

func (p Pattern) Cycle() (music.Beat, bool) {
	var loops [MaxTracks]music.Beat
	for i, t := range p.Tracks {
		loops[i] = t.Grid.Time(len(t.Cell), p.BPM, t.OwnBPM)
	}
	return music.CommonCycle(loops[:len(p.Tracks)])
}

// ExportSpan also counts silent tracks. Unbounded cycles get a short excerpt.
func (p Pattern) ExportSpan() music.Beat {
	if b, ok := p.Cycle(); ok && !music.Beats(512, 1).Less(b) {
		return b
	}
	return music.Beats(64, 1)
}

// SameNotes compares saved musical work in editor snapshots. Unfinished
// typing and runtime row identities never go into a playable crash copy.
func (p Pattern) SameNotes(q Pattern) bool {
	return p.equal(q, true)
}

func (p Pattern) equal(q Pattern, playable bool) bool {
	if p.BPM != q.BPM || p.Master != q.Master || len(p.Tracks) != len(q.Tracks) {
		return false
	}
	if slices.Equal(p.Tracks, q.Tracks) {
		return true
	}
	for i, a := range p.Tracks {
		b := q.Tracks[i]
		if playable {
			a.ID, b.ID = 0, 0
			a.SetCell(a.Cell)
			b.SetCell(b.Cell)
		}
		if a.Made != nil || b.Made != nil {
			if !a.Made.Equal(b.Made) || a.Sound.Slot != b.Sound.Slot || p.FirstUse(i) != q.FirstUse(i) {
				return false
			}
			a.Sound, a.Made = b.Sound, b.Made
		}
		if a != b {
			return false
		}
	}
	return true
}
