package music

import (
	"fmt"
	"math"
	"math/bits"
)

const (
	MinBPM = 20
	MaxBPM = 400
)

// Grid gives the spacing independently of the number of steps in the cell.
// A tuplet retains both numbers as entered, even if the fraction reduces.
type Grid struct {
	Steps, Beats int
	Tuplet       bool
}

var (
	Quarter       = Grid{1, 1, false}
	Eighth        = Grid{2, 1, false}
	Triplet       = Grid{3, 1, false}
	Sixteenth     = Grid{4, 1, false}
	DefaultTuplet = Grid{5, 4, true}
)

func (g Grid) Valid() bool {
	if g.Tuplet {
		return g.Steps >= 1 && g.Steps <= 32 && g.Beats >= 1 && g.Beats <= 32
	}
	return g.Beats == 1 && g.Steps >= 1 && g.Steps <= 4
}

func (g Grid) String() string {
	if !g.Valid() {
		return "–"
	}
	if g.Tuplet {
		return fmt.Sprintf("%d:%d", g.Steps, g.Beats)
	}
	return [...]string{"", "1/4", "1/8", "1/8 T", "1/16"}[g.Steps]
}

// Beat is a reduced fraction of a quarter note. The zero value signals
// unavailable timing, distinct from position zero (0/1).
type Beat struct{ Num, Den uint64 }

func Beats(n, d uint64) Beat {
	if d == 0 {
		return Beat{}
	}
	f := gcd(n, d)
	return Beat{n / f, d / f}
}

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Time gives a step boundary in master beats. Inputs are bounded by the
// size of an overview or export. A zero own tempo follows the master.
func (g Grid) Time(index, master, own int) Beat {
	if own == 0 {
		own = master
	}
	return Beats(uint64(index)*uint64(g.Beats)*uint64(master), uint64(g.Steps)*uint64(own))
}

// StepAt gives the playhead's zero-based step on the track's own clock.
func (g Grid) StepAt(beat float64) int {
	if !(beat > 0) || !g.Valid() {
		return 0
	}
	// Multiplying a rounded position by the tuplet divisor can cross
	// a boundary. Compare with the boundary itself, rounded just once.
	near := math.Round(beat * float64(g.Steps) / float64(g.Beats))
	if near >= math.MaxInt {
		return 0
	}
	if beat < g.boundary(near) {
		near--
	}
	return int(near)
}

// NextStep is the end of the displayed step, in the track's own beats.
func (g Grid) NextStep(beat float64) float64 {
	return g.boundary(float64(g.StepAt(beat)) + 1)
}

func (g Grid) boundary(step float64) float64 {
	return step * float64(g.Beats) / float64(g.Steps)
}

// CommonCycle returns the earliest common repeat of positive loop lengths.
// For reduced fractions this is lcm(numerators) / gcd(denominators).
func CommonCycle(lengths []Beat) (Beat, bool) {
	var cycle Beat
	for i, b := range lengths {
		if b.Num == 0 || b.Den == 0 {
			return Beat{}, false
		}
		if i == 0 {
			cycle = b
			continue
		}
		hi, n := bits.Mul64(cycle.Num/gcd(cycle.Num, b.Num), b.Num)
		if hi != 0 {
			return Beat{}, false
		}
		cycle = Beat{n, gcd(cycle.Den, b.Den)}
	}
	return cycle, len(lengths) > 0
}

func (b Beat) Float64() float64 { return float64(b.Num) / float64(b.Den) }

// StepsBefore counts the starts at 0, step, 2*step, … strictly before the
// end of a bounded export. A start can round to the same tick as the end.
func (b Beat) StepsBefore(step Beat) uint64 {
	if b.Num == 0 {
		return 0
	}
	return (b.Num*step.Den-1)/(b.Den*step.Num) + 1
}

// Bars keeps the written cycle exact even when the last bar is a fraction.
func (b Beat) Bars(beatsPerBar int) Beat {
	if beatsPerBar < 1 || b.Den == 0 {
		return Beat{}
	}
	bar := uint64(beatsPerBar)
	cancel := gcd(b.Num, bar)
	hi, den := bits.Mul64(b.Den, bar/cancel)
	if hi != 0 {
		return Beat{}
	}
	return Beat{b.Num / cancel, den}
}

// Label formats a count in the given unit, including fractional counts.
func (b Beat) Label(unit string) string {
	if b.Den == 0 {
		return "–"
	}
	if b != Beats(1, 1) {
		unit += "s"
	}
	return b.String() + " " + unit
}

func (b Beat) Less(c Beat) bool {
	a1, a0 := bits.Mul64(b.Num, c.Den)
	b1, b0 := bits.Mul64(c.Num, b.Den)
	return a1 < b1 || (a1 == b1 && a0 < b0)
}

// Frames rounds one absolute, bounded export position to the closest frame.
// Taking a difference of rounded positions prevents accumulated timing error.
func (b Beat) Frames(tempo, rate int) uint64 {
	d := b.Den * uint64(tempo)
	return (b.Num*60*uint64(rate) + d/2) / d
}

func (b Beat) String() string {
	if b.Den == 0 {
		return "–"
	}
	whole, r := b.Num/b.Den, b.Num%b.Den
	if r == 0 {
		return fmt.Sprint(whole)
	}
	glyph := map[Beat]string{
		{1, 2}: "½", {1, 3}: "⅓", {2, 3}: "⅔", {1, 4}: "¼", {3, 4}: "¾",
		{1, 5}: "⅕", {2, 5}: "⅖", {3, 5}: "⅗", {4, 5}: "⅘", {1, 6}: "⅙", {5, 6}: "⅚",
		{1, 8}: "⅛", {3, 8}: "⅜", {5, 8}: "⅝", {7, 8}: "⅞",
	}[Beat{r, b.Den}]
	if glyph != "" {
		if whole == 0 {
			return glyph
		}
		return fmt.Sprint(whole) + glyph
	}
	if whole == 0 {
		return fmt.Sprintf("%d/%d", r, b.Den)
	}
	return fmt.Sprintf("%d %d/%d", whole, r, b.Den)
}
