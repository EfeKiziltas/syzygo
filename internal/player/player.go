// Package player bridges the window and an audio device. There is one
// command producer and one render consumer. Neither waits for the other.
package player

import (
	"math"
	"slices"
	"sync/atomic"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

type request struct {
	generation uint64
	plan       *audio.Plan
	playing    bool
	hits       [music.MaxTracks]uint64
	click      uint64
}

// Player must not be copied after first use.
type Player struct {
	rate       int // selected before the first callback
	desired    atomic.Pointer[request]
	resting    atomic.Pointer[audio.Plan] // strip changes and ringing sounds while stopped
	generation uint64                     // window only
	issued     uint64                     // monotonically increasing preview number, window only

	active            *request // renderer only
	heard             uint64
	mixer             audio.Mixer
	status            report
	recentPeak        atomic.Uint32
	timing, underruns atomic.Uint64
	meter             *outputMeter // optional, fixed before the first callback
}

// Play always rewinds, even if Stop and Play both arrived between buffers.
func (p *Player) Play(plan *audio.Plan) {
	p.generation++
	p.resting.Store(nil)
	p.desired.Store(&request{generation: p.generation, plan: plan, playing: true})
}

// Requested reports acceptance immediately, independently of the first
// rendered buffer. An edit never needs to wait for the output report.
func (p *Player) Requested() bool {
	r := p.desired.Load()
	return r != nil && r.playing
}

// OutputReports lets the monitor detect a stalled device. A preview
// needs just one delivery. Idle silence owes no report.
func (p *Player) OutputReports() (completed uint64, expected bool) {
	r := p.desired.Load()
	expected = p.status.active.Load() != nil // includes a Stop still to be delivered
	if !expected && r != nil {
		last := p.status.preview.Load()
		expected = r.playing || r.click > last || slices.Max(r.hits[:]) > last
	}
	return p.status.sequence.Load() / 2, expected
}

// Update publishes the latest complete edit. It can never start playback.
func (p *Player) Update(plan *audio.Plan) {
	if old := p.desired.Load(); old != nil {
		p.desired.Store(old.withPlan(plan))
	} else {
		p.resting.Store(plan)
	}
}

// Stop needs no free queue slot and cancels an unobserved Play.
func (p *Player) Stop() {
	if r := p.desired.Load(); r != nil {
		p.resting.Store(r.plan)
		p.desired.Store(nil)
	}
}

// Render fills the mono mix for one callback.
func (p *Player) Render(out []float32) {
	p.RenderChannels(out, 1)
}

// Only the render thread sees the new clock until the device takes
// the buffer. A blocking write may still be a whole period away.
func (p *Player) render(out []float32) float32 {
	req := p.desired.Load()
	if req != p.active {
		switch {
		case req == nil:
			p.mixer.Stop()
		case p.active == nil || p.active.generation != req.generation:
			if !req.playing {
				p.mixer.Stop()
			}
			p.mixer.Start(req.plan)
		default:
			p.mixer.Update(req.plan)
		}
		if req != nil {
			p.applyPreviews(req)
		}
		p.active = req
	}
	if req == nil {
		if edit := p.resting.Load(); edit != nil {
			p.mixer.Update(edit)
		}
		p.mixer.Render(out)
		return 0
	}
	if !req.playing {
		p.mixer.RenderPreviews(out)
		return 0
	}
	p.mixer.Render(out)
	var peak float32
	for _, x := range out {
		peak = max(peak, x, -x)
	}
	return peak
}

// TakePeak returns the highest level since the window last read the
// meter. State.Peak still describes just the last completed buffer.
func (p *Player) TakePeak() float32 {
	return math.Float32frombits(p.recentPeak.Swap(0))
}

type State struct {
	Timing             Timing
	Requested, Playing bool
	ClockPending       bool // the displayed beat still uses a previous tempo or track clock
	Plan               *audio.Plan
	Position           audio.Position
	Peak               float32
	rendered           *request
}

// Awaiting reports whether the window still needs a fresh playback
// report. An edit or a restart can arrive while a frame is being drawn.
func (p *Player) Awaiting(s State) bool {
	r := p.desired.Load()
	if r == nil || !r.playing {
		return s.Playing
	}
	return r != s.rendered
}

// An odd sequence means a report is in progress. Readers can retry, the
// renderer can always publish without allocating or taking a lock.
type report struct {
	sequence          atomic.Uint64
	preview           atomic.Uint64 // latest one-shot delivered while stopped
	active            atomic.Pointer[request]
	ticks, countTicks atomic.Uint64
	counting          atomic.Bool
	peak              atomic.Uint32
	lanes             [music.MaxTracks]atomic.Uint64
	history           tempoHistory
}

// Device submissions include the driver's delay in the same report.
// A standalone render advances the clocks but reports no device frames.
func (b PendingBuffer) publish(deviceFrames, queued int) {
	p := b.player
	s := &p.status
	peak := b.peak
	prev, r := s.active.Load(), p.active
	var pos audio.Clock
	if r == nil || !r.playing {
		if prev == nil && p.heard == s.preview.Load() {
			p.ReportOutput(deviceFrames, queued)
			return // silent buffers and ringing tails need no new position
		}
		r = nil
	} else {
		pos = p.mixer.Clock()
	}
	// Only the renderer raises this value. Reset it on Stop and Play.
	reset := prev == nil || r == nil || prev.generation != r.generation
	if reset || peak > math.Float32frombits(p.recentPeak.Load()) {
		p.recentPeak.Store(math.Float32bits(peak))
	}
	s.sequence.Add(1)
	if reset {
		s.history.edits.Store(0)
	} else if prev.plan != r.plan {
		s.remember(prev.plan, r.plan)
	}
	s.history.frames.Add(uint64(b.frames))
	s.active.Store(r)
	s.ticks.Store(pos.Ticks)
	s.countTicks.Store(pos.CountTicks)
	s.counting.Store(pos.Counting)
	s.peak.Store(math.Float32bits(peak))
	if r != nil {
		for i := range r.plan.Parts {
			s.lanes[i].Store(pos.Lanes[i])
		}
	} else {
		s.preview.Store(p.heard)
	}
	p.ReportOutput(deviceFrames, queued)
	s.sequence.Add(1)
}

// State reports the last buffer delivered, including queued frames.
func (p *Player) State() State { return p.state(false) }

// AudibleState follows the sound when the output delay is known.
// Before the first measurement the rendered position is all we have.
func (p *Player) AudibleState() State { return p.state(true) }

func (p *Player) state(audible bool) State {
	s := &p.status
	for {
		seq := s.sequence.Load()
		if seq%2 != 0 {
			continue
		}
		r := s.active.Load()
		out := State{Requested: p.Requested(), Playing: r != nil, Timing: p.Timing(), rendered: r}
		if r != nil {
			out.Plan = r.plan
			out.Peak = math.Float32frombits(s.peak.Load())
			delay := 0
			if audible && out.Timing.Measured {
				delay = out.Timing.LatencyFrames
			}
			out.Position, out.ClockPending = s.position(r.plan, delay)
		}
		if seq == s.sequence.Load() {
			return out
		}
	}
}

func (s *report) position(plan *audio.Plan, delay int) (audio.Position, bool) {
	if delay > 0 {
		if pos, ok := s.history.earlier(plan, delay); ok {
			return pos, true
		}
	}
	var clock audio.Clock
	clock.Ticks = s.ticks.Load()
	clock.CountTicks = s.countTicks.Load()
	clock.Counting = s.counting.Load()
	for i := range plan.Parts {
		clock.Lanes[i] = s.lanes[i].Load()
	}
	return clock.Position(plan, delay), false
}
