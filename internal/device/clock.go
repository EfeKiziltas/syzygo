package device

import (
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// renderClock belongs to one output unit's serial callbacks. A sample
// position is independent of the host time and the size of the next buffer.
type renderClock struct {
	next      float64
	valid     bool
	frames    uint64
	jumps     [4]ClockJump
	published atomic.Uint32
}

// Each slot is written once. Copy only published entries on the control
// thread. The player keeps counting even after the four examples fill.
func (c *renderClock) changes() []ClockJump {
	return slices.Clone(c.jumps[:c.published.Load()])
}

func (c *renderClock) report(p *player.Player, frames int, position float64, ahead time.Duration) {
	valid := !math.IsNaN(position) && !math.IsInf(position, 0)
	if valid && c.valid && math.Abs(position-c.next) > .5 {
		if i := c.published.Load(); i < uint32(len(c.jumps)) {
			c.jumps[i] = ClockJump{AfterFrames: c.frames, Delta: int64(math.Round(position - c.next)), Requested: p.Requested()}
			c.published.Store(i + 1)
		}
		p.Underrun()
	}
	c.frames += uint64(frames)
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
