package app

import (
	"fmt"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// A live tempo change can leave independent clocks out of phase. A pure
// reorder preserves each clock. Stop keeps the advice until the next Play.
func (s *Session) checkAlignment(before, now document.Pattern) {
	independent := false
	changed := before.BPM != now.BPM
	for _, row := range now.Tracks {
		independent = independent || row.OwnBPM != 0
		was := 0
		if i := before.Index(row.ID); i >= 0 {
			was = before.Tracks[i].OwnBPM
		}
		changed = changed || was != row.OwnBPM
	}
	if !independent {
		s.afterPlay = false
		return
	}
	if changed && s.WantPlay {
		state := s.Player.State()
		if state.Requested && state.Position.CountLeft == 0 {
			s.afterPlay = true
		}
	}
}

func (s *Session) BarLength() int {
	if s.Practice.Enabled {
		return s.Practice.BeatsPerBar
	}
	return 4
}

// Realignment gives the short link and its complete accessible wording.
func (s *Session) Realignment() (string, string) {
	if len(s.Editor.Pattern().Tracks) == 0 {
		return "Overview needs a track", "Overview needs a track"
	}
	cycle := s.Score.Cycle
	if cycle.Den == 0 {
		return "Cycle too long", "The cycle is too large to calculate exactly"
	}
	beats := cycle.Label("beat")
	if s.afterPlay {
		return "After next Play", "Tempo changed while playing. Realigns every " + beats + " after the next Play."
	}
	n := s.BarLength()
	bars := cycle.Bars(n).Label("bar")
	return beats + " · " + bars, fmt.Sprintf("Realigns every %s (%s of %d/4)", beats, bars, n)
}
