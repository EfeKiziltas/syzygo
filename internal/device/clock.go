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
}

// A negative lead means the first frame was already due when Core
// Audio called us. INT64_MIN distinguishes an absent host timestamp.
const noHostTime = time.Duration(math.MinInt64)

type callbackMeter struct {
	buffers, overPeriod, lateEntry, lateRender    atomic.Uint64
	firstNative, firstEntry, firstSilent, longest atomic.Int64
	longestEntry, longestMix                      atomic.Int64
	lateBeforeMix                                 atomic.Uint64
}

// All three times start when the native callback reads the clock.
type renderCost struct {
	native, entry, total time.Duration
}

// Time startup once. All subsequent measurements cover the same
// playing buffers as the player's output delay check.
func (m *callbackMeter) record(first bool, cost renderCost, period, lead time.Duration) {
	if first {
		m.firstNative.Store(int64(cost.native))
		m.firstEntry.Store(int64(cost.entry))
		m.firstSilent.Store(int64(cost.total))
		return
	}
	if int64(cost.total) > m.longest.Load() {
		m.longest.Store(int64(cost.total))
	}
	if int64(cost.entry) > m.longestEntry.Load() {
		m.longestEntry.Store(int64(cost.entry))
	}
	if mix := int64(cost.total - cost.entry); mix > m.longestMix.Load() {
		m.longestMix.Store(mix)
	}
	if cost.total > period {
		m.overPeriod.Add(1)
	}
	switch {
	case lead == noHostTime:
	case lead < 0:
		m.lateEntry.Add(1)
	case cost.total > lead:
		m.lateRender.Add(1)
		if cost.entry > lead {
			m.lateBeforeMix.Add(1)
		}
	}
	m.buffers.Add(1)
}

func (m *callbackMeter) timing() CallbackTiming {
	return CallbackTiming{
		FirstNative:      time.Duration(m.firstNative.Load()),
		FirstEntry:       time.Duration(m.firstEntry.Load()),
		FirstSilent:      time.Duration(m.firstSilent.Load()),
		Buffers:          m.buffers.Load(),
		OverPeriod:       m.overPeriod.Load(),
		Longest:          time.Duration(m.longest.Load()),
		LongestEntry:     time.Duration(m.longestEntry.Load()),
		LongestMix:       time.Duration(m.longestMix.Load()),
		LateAtEntry:      m.lateEntry.Load(),
		LateDuringRender: m.lateRender.Load(),
		LateBeforeMix:    m.lateBeforeMix.Load(),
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

func (c *renderClock) report(p *player.Player, buffer player.PendingBuffer, position float64, ahead time.Duration) {
	frames := buffer.Frames()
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
	buffer.Submit(queued)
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
