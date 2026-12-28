package audio

import (
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

const (
	maxVoices  = 64
	fadeFrames = 3 * Rate / 1000
)

// Every voice borrows its samples. Only the short attack can vary.
type voice struct {
	samples, contact []float32
	pos, lane        int
	gain             float32
	hat              instrument.Hat
}

func hitVoice(h *synth.Hit, contact uint8, gain float32, hat instrument.Hat, lane int) voice {
	v := voice{samples: h.Samples, gain: gain, hat: hat.Ringing(), lane: lane}
	if contact != 0 {
		v.contact = h.Attacks[contact-1]
	}
	return v
}

func (v *voice) sample() float32 {
	x := v.samples[v.pos]
	if v.pos < len(v.contact) {
		x = v.contact[v.pos]
	}
	v.pos++
	return x * v.gain
}

// Pre-mix a short tail so an old sound can be released without a click.
// One extra slot handles the last samples of tracks removed from the mix.
type tails struct {
	samples   [music.MaxTracks + 1][fadeFrames]float32
	pos, left int
}

func (t *tails) add(v voice, slot int, gain float32) {
	n := min(fadeFrames, len(v.samples)-v.pos)
	for i := range n {
		x := v.sample() * gain * (float32(fadeFrames-i) / fadeFrames)
		t.samples[slot][(t.pos+i)%fadeFrames] += x
	}
	t.left = max(t.left, n)
}

func (t *tails) take(lane int) float32 {
	v := t.samples[lane][t.pos]
	t.samples[lane][t.pos] = 0
	return v
}

type voices struct {
	active [maxVoices]voice
	count  int
	tails  tails
}

func (v *voices) remove(i int) {
	v.count--
	v.active[i] = v.active[v.count]
	v.active[v.count] = voice{}
}

func (v *voices) start(next voice) {
	if v.count < maxVoices {
		v.active[v.count] = next
		v.count++
		return
	}
	// Make the busiest track pay for a new hit. On ties prefer the oldest.
	var counts [music.MaxTracks]int
	for i := range v.active {
		counts[v.active[i].lane]++
	}
	oldest := 0
	for i, x := range v.active {
		best := v.active[oldest]
		if counts[x.lane] > counts[best.lane] || counts[x.lane] == counts[best.lane] && x.pos > best.pos {
			oldest = i
		}
	}
	stolen := v.active[oldest]
	v.tails.add(stolen, stolen.lane, 1)
	v.active[oldest] = next
}

func (v *voices) closeHats(tight instrument.Hat) {
	if tight == instrument.NoHat || tight == instrument.Open {
		return
	}
	for i := v.count - 1; i >= 0; i-- {
		x := v.active[i]
		if x.hat > tight {
			v.tails.add(x, x.lane, 1)
			v.remove(i)
		}
	}
}
