package player

import (
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
)

// Configure binds a fresh player to the rate chosen by the device,
// before handing it to the output thread. Reconnection uses a new player.
func (p *Player) Configure(rate int) error {
	if !audio.ValidRate(rate) {
		return fmt.Errorf("unsupported output sample rate %d Hz", rate)
	}
	if p.rate != 0 || p.desired.Load() != nil {
		return errors.New("output already configured")
	}
	p.rate = rate
	if p.meter != nil {
		p.meter.mix = make([]float32, MeasuredSeconds*rate)
	}
	return nil
}

func (p *Player) Rate() int {
	if p.rate == 0 {
		return audio.Rate
	}
	return p.rate
}

// RenderChannels duplicates the mono mix without allocating per callback.
func (p *Player) RenderChannels(out []float32, channels int) {
	b := p.PrepareChannels(out, channels)
	if b.frames > 0 {
		b.publish(0, 0)
	}
}

// PendingBuffer belongs to the single writer until the device accepts
// the samples. Submit it once before preparing another buffer.
type PendingBuffer struct {
	player *Player
	frames int
	peak   float32
}

// Frames is the number of complete frames, independent of channel count.
func (b PendingBuffer) Frames() int { return b.frames }

// PrepareChannels fills the device's buffer without moving the
// reported playheads. Render once, then expand in reverse in place.
func (p *Player) PrepareChannels(out []float32, channels int) PendingBuffer {
	if channels < 1 || len(out) == 0 || len(out)%channels != 0 {
		clear(out)
		return PendingBuffer{}
	}
	frames := len(out) / channels
	b := PendingBuffer{p, frames, p.render(out[:frames])}
	if m := p.meter; m != nil && p.active != nil && p.active.playing {
		// Copy the mono samples before expanding them in place. The
		// driver still has to accept the buffer before they count.
		offset := m.delivered.Load()
		m.pending = uint32(copy(m.mix[offset:], out[:frames]))
	}
	if channels == 1 {
		return b
	}
	for i := frames - 1; i >= 0; i-- {
		value := out[i]
		for j := range channels {
			out[i*channels+j] = value
		}
	}
	return b
}

// Submit publishes the delivered position and its delay together.
func (b PendingBuffer) Submit(queued int) {
	if b.frames > 0 {
		b.publish(b.frames, queued)
	}
}

// ReportOutput records the buffer just sent, and how many frames separate
// the last submitted frame from the speakers. Negative means unavailable.
func (p *Player) ReportOutput(frames, queued int) {
	if frames <= 0 {
		return
	}
	delay := uint32(0)
	if queued >= 0 && queued < math.MaxInt32 {
		delay = uint32(queued) + 1
	}
	p.timing.Store(uint64(uint32(frames))<<32 | uint64(delay))
	if p.MeasuringPlayback() {
		p.meter.record(delay, p.status.peak.Load() != 0)
	}
}

// NewMeasured creates a diagnostic player. The usual player only needs
// the most recent report to draw the playhead.
func NewMeasured() *Player { return &Player{meter: new(outputMeter)} }

// Measuring is fixed before a driver opens, including its initial silence.
func (p *Player) Measuring() bool { return p.meter != nil }

// MeasuringPlayback lets a driver time the same buffers as ReportOutput.
// Check the last render, even if Stop has since been requested.
func (p *Player) MeasuringPlayback() bool {
	return p.Measuring() && p.status.active.Load() != nil
}

type outputMeter struct {
	buffers, missing atomic.Uint64
	maxFrames        atomic.Uint32
	signal           atomic.Bool
	mix              []float32
	pending          uint32 // render thread only
	delivered        atomic.Uint32
}

// MeasuredSeconds bounds the mix kept for the optional output check.
const MeasuredSeconds = 3

// MeasuredMix returns the read-only start of a configured diagnostic
// player's output, up to MeasuredSeconds. Only the producer writes beyond
// this prefix. Ordinary playback keeps no samples here.
func (p *Player) MeasuredMix() []float32 {
	m := p.meter
	if m == nil {
		return nil
	}
	n := m.delivered.Load()
	return m.mix[:n:n]
}

// Only the render thread writes these totals. Encoded delays include
// one extra frame so zero distinguishes an unavailable timestamp.
func (m *outputMeter) record(delay uint32, signal bool) {
	if m.pending > 0 {
		m.delivered.Add(m.pending)
		m.pending = 0
	}
	if delay == 0 {
		m.missing.Add(1)
	} else if delay-1 > m.maxFrames.Load() {
		m.maxFrames.Store(delay - 1)
	}
	if signal && !m.signal.Load() {
		m.signal.Store(true)
	}
	m.buffers.Add(1)
}

type OutputStats struct {
	Buffers, Missing uint64
	Longest          time.Duration
	Signal           bool
}

// Measurements counts every buffer delivered during playback, including
// those between progress readings. Read after Stop for the final totals.
func (p *Player) Measurements() OutputStats {
	m := p.meter
	if m == nil {
		return OutputStats{}
	}
	return OutputStats{
		Buffers: m.buffers.Load(), Missing: m.missing.Load(), Signal: m.signal.Load(),
		Longest: time.Duration(m.maxFrames.Load()) * time.Second / time.Duration(p.Rate()),
	}
}

func (p *Player) Underrun() { p.underruns.Add(1) }

type Timing struct {
	Rate          int
	Frames        int
	LatencyFrames int
	Measured      bool
	Underruns     uint64
}

func (p *Player) Timing() Timing {
	raw := p.timing.Load()
	n := uint32(raw)
	return Timing{Rate: p.Rate(), Frames: int(raw >> 32), LatencyFrames: max(int(n)-1, 0), Measured: n != 0, Underruns: p.underruns.Load()}
}

func (t Timing) Buffer() time.Duration {
	return time.Duration(t.Frames) * time.Second / time.Duration(max(1, t.Rate))
}
func (t Timing) Latency() time.Duration {
	return time.Duration(t.LatencyFrames) * time.Second / time.Duration(max(1, t.Rate))
}
