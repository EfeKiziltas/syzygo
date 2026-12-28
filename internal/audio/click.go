package audio

import (
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// A click only goes through the master. Its short fade is kept separate
// from track tails so a transport change can retire all track voices.
type clickVoice struct {
	active               voice
	fade                 [maxFade]float32
	offset, left, length int
}

func (c *clickVoice) start(h *synth.Hit, gain float32) {
	c.finish()
	c.active = hitVoice(h, 0, gain, instrument.NoHat, 0)
}

func (c *clickVoice) finish() {
	v := &c.active
	if v.pos > 0 {
		n := min(c.length, len(v.samples)-v.pos)
		for i := range n {
			c.fade[(c.offset+i)%c.length] += float32(v.sample() * (float32(c.length-i) / float32(c.length)))
		}
		c.left = max(c.left, n)
	}
	c.active = voice{}
}

func (c *clickVoice) remaining() int {
	return max(c.left, len(c.active.samples)-c.active.pos)
}

func (c *clickVoice) addTo(out []float32) {
	if c.active.pos < len(c.active.samples) {
		c.active.addTo(out)
	}
	for i := range min(c.left, len(out)) {
		out[i] += c.fade[c.offset]
		c.fade[c.offset] = 0
		c.offset = (c.offset + 1) % c.length
		c.left--
	}
}

func (m *Mixer) renderStopped(out []float32) {
	clear(out)
	n := min(m.ring, len(out))
	if n == 0 {
		return
	}
	m.ring -= n
	m.click.addTo(out[:n])
	for i, x := range out[:n] {
		out[i] = limit(m.master.tick(x))
	}
}
