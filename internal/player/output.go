package player

import (
	"errors"
	"fmt"
	"math"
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
	return nil
}

func (p *Player) Rate() int {
	if p.rate == 0 {
		return audio.Rate
	}
	return p.rate
}

// RenderChannels duplicates the mono mix without allocating per callback.
// Render all frames once, then expand in reverse in the device's buffer.
func (p *Player) RenderChannels(out []float32, channels int) {
	if channels < 1 || len(out)%channels != 0 {
		clear(out)
		return
	}
	frames := len(out) / channels
	p.Render(out[:frames])
	if channels == 1 {
		return
	}
	for i := frames - 1; i >= 0; i-- {
		value := out[i]
		for j := range channels {
			out[i*channels+j] = value
		}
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

// AudiblePosition projects the report back over the queued frames in each
// clock's own tempo. It never advances an unreported or stopped transport.
func (s State) AudiblePosition() audio.Position {
	pos := s.Position
	if !s.Playing || !s.Timing.Measured || s.Plan == nil {
		return pos
	}
	delay := float64(s.Timing.LatencyFrames) / (60 * float64(s.Plan.Rate))
	pos.Beat = max(0, pos.Beat-delay*float64(s.Plan.BPM))
	if pos.CountLeft > 0 {
		pos.CountLeft += int(s.Position.Beat) - int(pos.Beat)
		return pos
	}
	for i, part := range s.Plan.Parts {
		bpm := part.OwnBPM
		if bpm == 0 {
			bpm = s.Plan.BPM
		}
		pos.Lanes[i] = max(0, pos.Lanes[i]-delay*float64(bpm))
	}
	return pos
}
