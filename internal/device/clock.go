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
	startup   int
	primed    atomic.Bool
	jumps     [4]ClockJump
	published atomic.Uint32
	cost      callbackMeter
}

// A negative lead means the first frame was already due when Core
// Audio called us. INT64_MIN distinguishes an absent host timestamp.
const noHostTime = time.Duration(math.MinInt64)

type callbackMeter struct {
	buffers, overPeriod, lateEntry, lateRender    atomic.Uint64
	firstNative, firstEntry, firstSilent, longest atomic.Int64
}

// Time startup once. All subsequent measurements cover the same
// playing buffers as the player's output delay check.
func (c *renderClock) recordRender(elapsed, period, lead time.Duration) {
	if c.frames == 0 {
		c.cost.firstSilent.Store(int64(elapsed))
		return
	}
	c.cost.record(elapsed, period, lead)
}

func (m *callbackMeter) record(elapsed, period, lead time.Duration) {
	if int64(elapsed) > m.longest.Load() {
		m.longest.Store(int64(elapsed))
	}
	if elapsed > period {
		m.overPeriod.Add(1)
	}
	switch {
	case lead == noHostTime:
	case lead < 0:
		m.lateEntry.Add(1)
	case elapsed > lead:
		m.lateRender.Add(1)
	}
	m.buffers.Add(1)
}

func (m *callbackMeter) timing() CallbackTiming {
	return CallbackTiming{
		FirstNative: time.Duration(m.firstNative.Load()),
		FirstEntry:  time.Duration(m.firstEntry.Load()),
		FirstSilent: time.Duration(m.firstSilent.Load()),
		Buffers:     m.buffers.Load(), OverPeriod: m.overPeriod.Load(),
		Longest:     time.Duration(m.longest.Load()),
		LateAtEntry: m.lateEntry.Load(), LateDuringRender: m.lateRender.Load(),
	}
}

// Initialising the device can move its sample clock after the very
// first callback. Wait for two successive buffer intervals before Play.
const primeBuffers = 3

// Each slot is written once. Copy only published entries on the control
// thread. The player keeps counting even after the four examples fill.
func (c *renderClock) changes() []ClockJump {
	return slices.Clone(c.jumps[:c.published.Load()])
}

func (c *renderClock) report(p *player.Player, frames int, position float64, ahead time.Duration) {
	valid := !math.IsNaN(position) && !math.IsInf(position, 0)
	jump := valid && c.valid && math.Abs(position-c.next) > .5
	if jump {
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
	if c.startup < primeBuffers {
		if jump {
			c.startup = 0
		}
		c.startup++
		if c.startup == primeBuffers {
			c.primed.Store(true)
		}
	}
}
