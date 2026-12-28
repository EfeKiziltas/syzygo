package analysis

import (
	"iter"
	"math"
	"math/bits"
	"sort"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Sheet describes the same score on screen and on paper. Each line covers
// whole beats at a constant scale, including the final, possibly short line.
type Sheet struct {
	Lines, PerLine, Beats, Left int
	BeatWidth                   float64
	cycle                       float64
}

func (s *Score) Layout(width, maxPerLine int) Sheet {
	if len(s.Lanes) == 0 {
		return Sheet{}
	}
	left := 92
	minBeat := 32.0
	for i, lane := range s.Lanes {
		minBeat = max(minBeat, 10/lane[0].End.Float64())
		left = max(left, labelRoom(s.Labels[i])+16)
	}
	room := max(minBeat, float64(width-left-16))
	capacity := int(room / minBeat)
	if maxPerLine > 0 {
		capacity = min(capacity, maxPerLine)
	}
	cycle := s.Cycle.Float64()
	beats := int(math.Ceil(cycle))
	lines := (beats + capacity - 1) / capacity
	per := (beats + lines - 1) / lines
	return Sheet{Lines: lines, PerLine: per, Beats: beats, Left: left, BeatWidth: min(minBeat*4, room/float64(per)), cycle: cycle}
}

// Estimate conservatively in the absence of platform font metrics. The
// SVG file and Gio use the same label area, including Unicode names.
func labelRoom(label string) int {
	width := 0
	for _, r := range label {
		switch {
		case r == ' ' || r == '·' || r == 'i' || r == 'l' || r == '-':
			width += 5
		case r == 'm' || r == 'w' || r == 'W' || r == 'M' || r > 127:
			width += 13
		case r >= 'A' && r <= 'Z':
			width += 10
		default:
			width += 8
		}
	}
	return width + 8
}

type Line struct {
	First, Last int // zero-based, end exclusive
	Stop        float64
	left, scale float64
}

func (s Sheet) Line(i int) Line {
	first := i * s.PerLine
	return Line{First: first, Last: min(first+s.PerLine, s.Beats), Stop: min(s.cycle, float64(first+s.PerLine)), left: float64(s.Left), scale: s.BeatWidth}
}

func (l Line) X(beat float64) int { return int(math.Round(l.left + (beat-float64(l.First))*l.scale)) }

type Piece struct {
	X, Width, Index                 int
	Step                            music.Step
	Tail, Meeting, Conflict, Choked bool
}

// Pieces visits only the visible interval. A split step carries its colour
// onto the next line, but its attack and meeting marks occur just once.
func (l Line) Pieces(lane []Slot) iter.Seq[Piece] {
	return func(yield func(Piece) bool) {
		first := float64(l.First)
		i := sort.Search(len(lane), func(j int) bool { return lane[j].End.Float64() > first })
		for ; i < len(lane); i++ {
			slot := lane[i]
			start := slot.Start.Float64()
			if start >= l.Stop {
				break
			}
			x := l.X(max(first, start))
			right := l.X(min(l.Stop, slot.End.Float64()))
			tail := start < first
			piece := Piece{X: x + 1, Width: max(1, right-x-3), Index: i, Step: slot.Step, Tail: tail,
				Meeting: !tail && slot.Meeting, Conflict: !tail && slot.Conflict, Choked: !tail && slot.Choked}
			if !yield(piece) {
				return
			}
		}
	}
}

type Band struct{ X, Width, Top, Bottom int }

// Bands span just the tracks between the outermost participants.
func (l Line) Bands(meetings []Meeting) iter.Seq[Band] {
	return func(yield func(Band) bool) {
		first := sort.Search(len(meetings), func(j int) bool { return meetings[j].At.Float64() >= float64(l.First) })
		for _, m := range meetings[first:] {
			if m.At.Float64() >= l.Stop {
				return
			}
			x := l.X(m.At.Float64())
			width := l.X(min(l.Stop, m.Until.Float64())) - x
			tracks := uint16(m.Tracks)
			if !yield(Band{X: x - 2, Width: max(4, width+3), Top: bits.TrailingZeros16(tracks), Bottom: bits.Len16(tracks) - 1}) {
				return
			}
		}
	}
}
