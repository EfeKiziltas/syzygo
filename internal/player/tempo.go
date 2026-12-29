package player

import (
	"sync/atomic"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// A device can still be playing earlier buffers at a different tempo.
// Keep the clocks at the end of each run, never the sounds or plans.
// Sixteen edits cover 20 ms at 192 kHz even with a change every 256
// frames. For longer queues extrapolate at the oldest available tempo.
type tempoHistory struct {
	frames, edits atomic.Uint64
	past          [16]tempoEdit
}

type tempoEdit struct {
	end, bpm, ticks, countTicks atomic.Uint64
	counting                    atomic.Bool
	parts                       atomic.Uint32
	lanes                       [music.MaxTracks]struct {
		id, ticks, own atomic.Uint64
	}
}

func sameClocks(a, b *audio.Plan) bool {
	if a.BPM != b.BPM || len(a.Parts) != len(b.Parts) {
		return false
	}
	if a.SameParts(b) {
		return true
	}
	for i, part := range a.Parts {
		if part.ID != b.Parts[i].ID || part.OwnBPM != b.Parts[i].OwnBPM {
			return false
		}
	}
	return true
}

// Called inside the report's sequence write, before replacing the
// previous clocks. Stopping or cancelling a count takes effect at once.
func (s *report) remember(before, after *audio.Plan) {
	h := &s.history
	if s.counting.Load() && !after.Click.On {
		h.edits.Store(0)
		return
	}
	if sameClocks(before, after) {
		return
	}
	n := h.edits.Load()
	e := &h.past[n%uint64(len(h.past))]
	e.end.Store(h.frames.Load())
	e.bpm.Store(uint64(before.BPM))
	e.ticks.Store(s.ticks.Load())
	e.countTicks.Store(s.countTicks.Load())
	e.counting.Store(s.counting.Load())
	e.parts.Store(uint32(len(before.Parts)))
	for i, part := range before.Parts {
		e.lanes[i].id.Store(part.ID)
		e.lanes[i].own.Store(uint64(part.OwnBPM))
		e.lanes[i].ticks.Store(s.lanes[i].Load())
	}
	h.edits.Store(n + 1)
}

// The window does the lookup. Only walk back over changes whose first
// sample has yet to reach the output. The sequence check guards the read.
func (h *tempoHistory) earlier(p *audio.Plan, delay int) (audio.Position, bool) {
	n := h.edits.Load()
	if n == 0 {
		return audio.Position{}, false
	}
	end := h.frames.Load()
	var previous *tempoEdit
	var left uint64
	for i := range min(n, uint64(len(h.past))) {
		e := &h.past[(n-1-i)%uint64(len(h.past))]
		elapsed := end - e.end.Load()
		if elapsed >= uint64(delay) {
			break
		}
		previous, left = e, uint64(delay)-elapsed
	}
	if previous == nil {
		return audio.Position{}, false
	}
	return previous.position(p, int(left)), true
}

// Express the previous clocks in the current track order. A track
// added since this buffer has no position of its own yet.
func (e *tempoEdit) position(p *audio.Plan, delay int) audio.Position {
	c := audio.Clock{Ticks: e.ticks.Load(), CountTicks: e.countTicks.Load(), Counting: e.counting.Load()}
	var parts [music.MaxTracks]audio.Part
	before := audio.Plan{Rate: p.Rate, BPM: int(e.bpm.Load()), Parts: parts[:len(p.Parts)]}
	lanes := e.lanes[:e.parts.Load()]
	for i, part := range p.Parts {
		for j := range lanes {
			if lanes[j].id.Load() == part.ID {
				c.Lanes[i] = lanes[j].ticks.Load()
				parts[i].OwnBPM = int(lanes[j].own.Load())
				break
			}
		}
	}
	return c.Position(&before, delay)
}
