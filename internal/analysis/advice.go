package analysis

import (
	"fmt"
	"math/bits"
	"strings"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Kinds 0..3 follow the four fixed limbs. The last is a shortage of hands.
const tooManyHands = 4

type Conflict struct {
	At     music.Beat
	Tracks Mask
	Kind   int
}

type limbs [document.MaxTracks]instrument.Limb

func assignments(p document.Pattern) limbs {
	var a limbs
	for i, t := range p.Tracks {
		a[i] = t.Limb()
	}
	return a
}

// A busy hand is occupied just once, however many tracks demand it.
// Only the flexible strokes compete for the remaining hands.
func check(played Mask, a limbs) (bool, [5]Mask) {
	var demand [5]Mask
	for m := uint16(played); m != 0; m &= m - 1 {
		i := bits.TrailingZeros16(m)
		demand[a[i]] |= 1 << i
	}
	used, free := 0, 2
	var problems [5]Mask
	for l := instrument.RightHand; l <= instrument.LeftFoot; l++ {
		if m := demand[l]; m != 0 {
			used++
			if l.Hand() {
				free--
			}
			if m&(m-1) != 0 {
				problems[l-1] = m
			}
		}
	}
	anyHand := demand[instrument.EitherHand]
	n := bits.OnesCount16(uint16(anyHand))
	if n > free {
		problems[tooManyHands] = anyHand | demand[instrument.LeftHand] | demand[instrument.RightHand]
	}
	return used+min(free, n) >= 2, problems
}

// resolves uses the same detector on every meeting changed by this choice.
// Unrelated conflicts can stay. Even a changed set of tracks at the same
// instant counts as a new conflict.
func (s *Score) resolves(before limbs, c Conflict, i int, choice instrument.Limb) bool {
	after := before
	after[i] = choice
	for _, m := range s.Meetings {
		if !m.Tracks.Contains(i) {
			continue
		}
		_, old := check(m.Tracks, before)
		_, next := check(m.Tracks, after)
		for kind, mask := range next {
			if mask != 0 && (mask != old[kind] || (m.At == c.At && kind == c.Kind)) {
				return false
			}
		}
	}
	return true
}

type Advice struct {
	Reason, Steps, Suggestion string
	Text                      string // The same explanation as one continuous reading.
}

// Advice is computed on selection, outside the per-frame draw path.
func (s *Score) Advice(p document.Pattern, kit instrument.Kit, index int) Advice {
	if index < 0 || index >= len(s.Conflicts) {
		return Advice{}
	}
	c := s.Conflicts[index]
	var tracks, steps []string
	for i, t := range p.Tracks {
		if c.Tracks.Contains(i) {
			tracks = append(tracks, fmt.Sprint(i+1))
			steps = append(steps, stepLabel(i, indexAt(c.At, t.Grid), t))
		}
	}
	reason := "need more than two hands"
	if c.Kind != tooManyHands {
		reason = "need the same " + strings.ToLower(instrument.Limb(c.Kind+1).String())
	}
	beat := music.Beats(c.At.Num+c.At.Den, c.At.Den)
	a := Advice{
		Reason:     fmt.Sprintf("Beat %s · Tracks %s %s", beat, strings.Join(tracks, ", "), reason),
		Steps:      strings.Join(steps, "   /   "),
		Suggestion: s.suggest(p, kit, c),
	}
	a.Text = a.Reason + " " + a.Steps + " " + a.Suggestion
	return a
}

func (s *Score) suggest(p document.Pattern, kit instrument.Kit, c Conflict) string {
	a := assignments(p)
	for i, t := range p.Tracks {
		if !c.Tracks.Contains(i) {
			continue
		}
		if c.Kind == tooManyHands {
			for _, foot := range []instrument.Limb{instrument.RightFoot, instrument.LeftFoot} {
				for _, sound := range t.Sounds(kit) {
					if sound.Limb != foot {
						continue
					}
					if s.resolves(a, c, i, foot) {
						return fmt.Sprintf("Choose the sound %s on track %d.", sound.Label, i+1)
					}
					break
				}
			}
			continue
		}
		choice := instrument.EitherHand
		switch a[i] {
		case instrument.RightFoot:
			choice = instrument.LeftFoot
		case instrument.LeftFoot:
			choice = instrument.RightFoot
		}
		if s.resolves(a, c, i, choice) {
			return fmt.Sprintf("Choose %s on track %d.", choice, i+1)
		}
	}
	return "Move a hit to another step."
}
