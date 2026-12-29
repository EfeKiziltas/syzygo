package audio

import "github.com/EfeKiziltas/syzygo/internal/music"

// Clock is the renderer's last complete position in integer ticks. The
// start of the groove is tick zero. Counting has its own clock up to that
// point. Keep the original count length until the next Play, since the
// last click can still be queued after the mixer starts the tracks.
type Clock struct {
	Ticks      uint64
	CountTicks uint64
	Counting   bool
	Lanes      [music.MaxTracks]uint64
}

func (m *Mixer) Clock() Clock {
	c := Clock{Ticks: m.ticks, CountTicks: m.countTicks, Counting: m.counting}
	if !m.counting && m.plan != nil {
		for i := range m.plan.Parts {
			c.Lanes[i] = m.lanes[i].ticks
		}
	}
	return c
}

// Position gives beats for display. During the count, the tracks stay at zero.
type Position struct {
	Beat      float64
	CountLeft int
	Lanes     [music.MaxTracks]float64
}

func (m *Mixer) Position() Position {
	return m.Clock().Position(m.plan, 0)
}

// Position backs each clock up by the same number of frames at its own
// tempo. A frame advances BPM ticks. Subtract before dividing, so a report
// landing on a beat boundary cannot round back into the previous beat.
func (c Clock) Position(p *Plan, queued int) Position {
	if p == nil {
		return Position{}
	}
	perBeat := p.ticksPerBeat()
	lag := uint64(queued) * uint64(p.BPM)
	if c.Counting || c.CountTicks > 0 && lag > c.Ticks {
		elapsed := c.Ticks
		if !c.Counting {
			elapsed += c.CountTicks
		}
		elapsed -= min(elapsed, lag)
		beats := (c.CountTicks + perBeat/2) / perBeat
		return Position{
			Beat:      float64(elapsed) / float64(perBeat),
			CountLeft: max(1, int(beats)-int(elapsed/perBeat)),
		}
	}
	out := Position{Beat: float64(c.Ticks-min(lag, c.Ticks)) / float64(perBeat)}
	for i, part := range p.Parts {
		ticks := c.Lanes[i]
		delay := uint64(queued) * part.bpm(p.BPM)
		out.Lanes[i] = float64(ticks-min(ticks, delay)) / float64(perBeat)
	}
	return out
}
