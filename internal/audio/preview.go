package audio

import (
	"math/bits"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// Preview schedules one accent in each selected lane at the next sample.
// Combining it with the scheduled attacks keeps hat priority independent
// of their order. A click due on the same frame replaces a test click.
func (m *Mixer) Preview(lanes uint16, click bool) {
	if m.plan == nil {
		return
	}
	m.preview |= lanes
	for todo := lanes; todo != 0; todo &= todo - 1 {
		i := bits.TrailingZeros16(todo)
		if i >= len(m.plan.Parts) {
			break
		}
		p := &m.plan.Parts[i]
		if p.Audible {
			m.ring = max(m.ring, len(p.Sound.Accent.Samples)+Rate/4)
		}
	}
	c := m.plan.Click
	if click && c.On {
		m.click = hitVoice(&c.Sounds[0], 0, c.Gain, instrument.NoHat, 0)
		m.ring = max(m.ring, len(m.click.samples)+Rate/4)
	}
}

// RenderPreviews uses the ordinary strips, master EQ and limiter but leaves
// the beat clock and attack rotation stationary. Allow filter tails to settle
// after the longest recording before returning to the idle fast path.
func (m *Mixer) RenderPreviews(out []float32) {
	clear(out)
	if m.plan == nil || m.ring == 0 {
		return
	}
	if m.preview != 0 {
		m.schedule(false)
	}
	n := min(len(out), m.ring)
	out = out[:n]
	m.ring -= n
	for len(out) > 0 {
		buf := out[:min(blockFrames, len(out))]
		m.mix(buf)
		for i, x := range buf {
			buf[i] = limit(m.master.tick(x))
		}
		out = out[len(buf):]
	}
}
