// Package analysis builds the written cycle once per relevant edit. Muting
// a track changes how it is drawn and heard, never what the score contains.
package analysis

import (
	"fmt"
	"math/bits"
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const (
	MaxBeats = 2000
	MaxSteps = 20000
)

type Slot struct {
	Start, End                music.Beat
	Step                      music.Step
	Meeting, Conflict, Choked bool
	Mark                      string
}

// Mask is a set of track indices in this score's order.
type Mask uint16

func (m Mask) Contains(i int) bool { return m&(1<<i) != 0 }

type Meeting struct {
	At     music.Beat
	Tracks Mask
	Until  music.Beat // end of the shortest participating step
}

type Score struct {
	Cycle                       music.Beat
	Hidden                      string
	Lanes                       [][]Slot
	Labels                      []string
	HasChokes                   bool
	Meetings                    []Meeting
	LimbMeetings                int
	Conflicts                   []Conflict
	CycleLabel, LimbNotice      string
	MeetingLabel, ConflictLabel string
	Summary                     string // description of the complete chart
}

// SameScore compares just the inputs to Build and Advice. Gain, EQ, mute,
// solo and unfinished text must not rebuild a large cycle on every drag.
func SameScore(a, b document.Pattern) bool {
	if a.BPM != b.BPM || len(a.Tracks) != len(b.Tracks) {
		return false
	}
	for i, x := range a.Tracks {
		y := b.Tracks[i]
		if x.ID != y.ID || x.Cell != y.Cell || x.Grid != y.Grid || x.OwnBPM != y.OwnBPM || x.Pin != y.Pin || !samePart(x, y) {
			return false
		}
	}
	return true
}

// A knob edit leaves all written markings alone. Unselected pedal sounds
// still matter because they can change the suggested cure for a conflict.
func samePart(a, b document.Track) bool {
	if a.Sound == b.Sound && a.Made == b.Made {
		return true
	}
	if a.Made == nil || b.Made == nil || a.Made.Name != b.Made.Name || len(a.Made.Sounds) != len(b.Made.Sounds) || a.Sound.Stroke != b.Sound.Stroke {
		return false
	}
	for i, x := range a.Made.Sounds {
		y := b.Made.Sounds[i]
		if x.Name != y.Name || x.Stroke != y.Stroke {
			return false
		}
	}
	return true
}

func Build(p document.Pattern) Score {
	cycle, ok := p.Cycle()
	s := Score{Cycle: cycle, CycleLabel: cycle.Label("beat")}
	if len(p.Tracks) == 0 {
		s.Hidden = "Add a track to see the overview."
		return s
	}
	// Only a complete overview can rule out a double booking.
	s.LimbNotice = "Limbs not checked"
	for _, t := range p.Tracks {
		if t.OwnBPM != 0 {
			s.Hidden = "A track has its own tempo. Follow the master on every track to see the overview."
			return s
		}
	}
	if !ok {
		s.Hidden = "The cycle is too large to calculate exactly."
		return s
	}
	if music.Beats(MaxBeats, 1).Less(cycle) {
		s.Hidden = "The cycle is too long to draw in full."
		return s
	}
	// Count before allocating. All loops divide the common cycle exactly.
	var counts [document.MaxTracks]int
	total := 0
	for i, t := range p.Tracks {
		n := cycle.Num * uint64(t.Grid.Steps) / (cycle.Den * uint64(t.Grid.Beats))
		total += int(n)
		if total > MaxSteps {
			s.Hidden = "The overview needs more than 20,000 steps."
			return s
		}
		counts[i] = int(n)
	}

	first := make(map[music.Beat]Mask)
	s.Lanes = make([][]Slot, len(p.Tracks))
	for i, t := range p.Tracks {
		label := fmt.Sprintf("%d %s", i+1, t.Part())
		if code := t.Limb().Code(); code != "" {
			label += " · " + code
		}
		s.Labels = append(s.Labels, label)
		lane := make([]Slot, counts[i])
		start := music.Beats(0, 1)
		for j := range lane {
			end := t.Grid.Time(j+1, p.BPM, 0)
			step := t.Cell.At(j)
			lane[j] = Slot{Start: start, End: end, Step: step}
			if step != music.Rest {
				first[start] |= 1 << i
			}
			start = end
		}
		s.Lanes[i] = lane
	}
	for at, mask := range first {
		if bits.OnesCount16(uint16(mask)) > 1 {
			s.Meetings = append(s.Meetings, Meeting{At: at, Tracks: mask, Until: cycle})
		}
	}
	slices.SortFunc(s.Meetings, func(a, b Meeting) int {
		if a.At.Less(b.At) {
			return -1
		}
		if b.At.Less(a.At) {
			return 1
		}
		return 0
	})

	limbs := assignments(p)
	for n := range s.Meetings {
		m := &s.Meetings[n]
		met, problems := check(m.Tracks, limbs)
		if met {
			s.LimbMeetings++
		}
		var marked Mask
		for kind, mask := range problems {
			if mask != 0 {
				s.Conflicts = append(s.Conflicts, Conflict{m.At, mask, kind})
				marked |= mask
			}
		}
		tight := instrument.NoHat
		for i, t := range p.Tracks {
			h := t.Sound.Hat
			if m.Tracks.Contains(i) && h != instrument.NoHat && (tight == instrument.NoHat || h < tight) {
				tight = h
			}
		}
		for i, t := range p.Tracks {
			if !m.Tracks.Contains(i) {
				continue
			}
			j := indexAt(m.At, t.Grid)
			a := &s.Lanes[i][j]
			if a.End.Less(m.Until) {
				m.Until = a.End
			}
			a.Meeting = true
			a.Conflict = marked.Contains(i)
			a.Choked = t.Sound.Hat > tight && tight != instrument.NoHat
			s.HasChokes = s.HasChokes || a.Choked
			if a.Conflict || a.Choked {
				a.Mark = stepLabel(i, j, t)
				if a.Conflict {
					a.Mark += " · Limb conflict"
				}
				if a.Choked {
					a.Mark += " · Closed by a tighter hi-hat"
				}
			}
		}
	}
	s.MeetingLabel = labelCount(s.LimbMeetings, "limb meeting")
	conflicts := "no limb conflicts"
	if n := len(s.Conflicts); n > 0 {
		s.ConflictLabel = labelCount(n, "conflict")
		s.LimbNotice = labelCount(n, "limb conflict")
		conflicts = s.LimbNotice
	} else {
		s.ConflictLabel = "No conflicts"
		s.LimbNotice = ""
	}
	s.Summary = s.CycleLabel + ", " + labelCount(len(p.Tracks), "track") + ", " + s.MeetingLabel + ", " + conflicts + "."
	return s
}

func labelCount(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func stepLabel(i, j int, track document.Track) string {
	return fmt.Sprintf("Track %d step %d (%s)", i+1, j%len(track.Cell)+1, track.Part())
}

func indexAt(at music.Beat, g music.Grid) int {
	return int(at.Num * uint64(g.Steps) / (at.Den * uint64(g.Beats)))
}
