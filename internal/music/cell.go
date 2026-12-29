// Package music describes the written rhythm, independent of sound and layout.
package music

import (
	"fmt"
	"strings"
	"unicode"
)

const (
	MaxSteps  = 32
	MaxTracks = 16
)

// A Cell is an immutable repeating line of valid ASCII notation.
type Cell string
type Step byte

const (
	Rest   Step = '.'
	Ghost  Step = 'g'
	Stroke Step = 'x'
	Accent Step = 'X'
)

var steps = [...]struct {
	symbol   Step
	spoken   string
	name     string
	next     Step
	velocity uint8
	gain     float32
}{
	{Accent, "capital X", "accent", Ghost, 120, 1},
	{Stroke, "lower-case x", "stroke", Accent, 80, .55},
	{Ghost, "lower-case g", "ghost", Rest, 30, .2},
	{Rest, "full stop", "rest", Stroke, 0, 0},
}

func (s Step) Name() string    { return steps[s.index()].name }
func (s Step) Next() Step      { return steps[s.index()].next }
func (s Step) Velocity() uint8 { return steps[s.index()].velocity }
func (s Step) Gain() float32   { return steps[s.index()].gain }

func (s Step) index() int {
	for i, t := range steps {
		if t.symbol == s {
			return i
		}
	}
	return -1
}

func key(sep, last string) string {
	var b strings.Builder
	for i, s := range steps {
		if i == len(steps)-1 {
			b.WriteString(last)
		} else if i > 0 {
			b.WriteString(sep)
		}
		b.WriteByte(byte(s.symbol))
		b.WriteByte(' ')
		b.WriteString(s.name)
	}
	return b.String()
}

var NotationKey = key(" · ", " · ")

// Spell out case and punctuation even if the screen reader skips them.
var SpokenNotationKey = func() string {
	var parts []string
	for _, step := range steps {
		parts = append(parts, step.spoken+" for "+step.name)
	}
	return "Use " + strings.Join(parts, ", ") + "."
}()

func ParseCell(text string) (Cell, error) {
	if text == "" {
		return "", fmt.Errorf("enter at least one step")
	}
	for i, r := range text {
		if r > 127 || Step(r).index() < 0 {
			// Every earlier character is a valid single-byte step.
			return "", fmt.Errorf("%s is not a step. Use %s", unknownStep(r, i+1), key(", ", " or "))
		}
	}
	if len(text) > MaxSteps {
		return "", fmt.Errorf("a track can have at most %d steps", MaxSteps)
	}
	return Cell(text), nil
}

// Name invisible characters without letting a pasted line break or
// direction mark change the warning. Keep the draft itself intact.
func unknownStep(r rune, position int) string {
	var name string
	switch r {
	case ' ':
		name = "Space"
	case '\t':
		name = "Tab"
	case '\r', '\n':
		name = "Line break"
	case '\x00':
		name = "Null character"
	case '\u00a0':
		name = "Non-breaking space"
	case '\u200b':
		name = "Zero-width space"
	default:
		if unicode.IsPrint(r) && !unicode.IsMark(r) {
			return fmt.Sprintf("'%c'", r)
		}
		name = fmt.Sprintf("Character %U", r)
	}
	return fmt.Sprintf("%s at position %d", name, position)
}

func (c Cell) At(i int) Step { return Step(c[i%len(c)]) }

func (c Cell) Set(i int, s Step) Cell {
	if i < 0 || i >= len(c) || s.index() < 0 {
		return c
	}
	b := []byte(c)
	b[i] = byte(s)
	return Cell(b)
}

func (c Cell) Resize(n int) Cell {
	n = max(1, min(n, MaxSteps))
	if n <= len(c) {
		return c[:n]
	}
	return c + Cell(strings.Repeat(".", n-len(c)))
}
