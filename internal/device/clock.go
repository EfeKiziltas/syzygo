package device

import (
	"math"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// renderClock belongs to one output unit's serial callbacks. A sample
// position is independent of the host time and the size of the next buffer.
type renderClock struct {
	next  float64
	valid bool
}

func (c *renderClock) report(p *player.Player, frames int, position float64, ahead time.Duration) {
	valid := !math.IsNaN(position) && !math.IsInf(position, 0)
	if valid && c.valid && math.Abs(position-c.next) > .5 {
		p.Underrun()
	}
	c.valid = valid
	c.next = position + float64(frames)
	// The host timestamp describes the first sample. The player's
	// position is just past the last one. Round the delay up to a frame.
	queued := -1
	if ahead >= 0 && ahead < time.Minute {
		queued = frames + int((ahead*time.Duration(p.Rate())+time.Second-1)/time.Second)
	}
	p.ReportOutput(frames, queued)
}
