package audio

import (
	"math/bits"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

const (
	maxVoices = 64
	maxFade   = 3 * MaxRate / 1000
)

// Every voice borrows its samples. Only the short attack can vary.
type voice struct {
	samples, contact []float32
	pos, lane        int
	gain             float32
	hat              instrument.Hat
	preview          bool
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
	// Round each voice before adding it to a bus. Otherwise an ARM64
	// compiler can fuse these operations and change the released mix.
	return float32(x * v.gain)
}

// addTo can cross from a short alternative attack into its shared tail.
// The two spans avoid a contact check in the innermost mix loop.
func (v *voice) addTo(out []float32) {
	if v.pos < len(v.contact) {
		n := min(len(out), len(v.contact)-v.pos)
		addScaled(out[:n], v.contact[v.pos:v.pos+n], v.gain)
		v.pos += n
		out = out[n:]
	}
	n := min(len(out), len(v.samples)-v.pos)
	addScaled(out[:n], v.samples[v.pos:v.pos+n], v.gain)
	v.pos += n
}

func addScaled(out, samples []float32, gain float32) {
	for i, sample := range samples {
		out[i] += float32(sample * gain)
	}
}

// Pre-mix a short tail so an old sound can be released without a click.
// One extra slot handles the last samples of tracks removed from the mix.
type tails struct {
	samples           [music.MaxTracks + 1][maxFade]float32
	pos, left, length int
}

func (t *tails) add(v voice, left int) {
	n := min(left, len(v.samples)-v.pos)
	for i := range n {
		x := float32(v.sample() * (float32(left-i) / float32(t.length)))
		t.samples[v.lane][(t.pos+i)%t.length] += x
	}
	t.left = max(t.left, n)
}

func (t *tails) addTo(out []float32, lane int) {
	for i := range out {
		pos := (t.pos + i) % t.length
		out[i] += t.samples[lane][pos]
		t.samples[lane][pos] = 0
	}
}

// Preserve the order in which voices are summed. A bit per slot lets us
// skip silent voices without shuffling the remaining ones as they finish.
type voices struct {
	active [maxVoices]voice
	live   uint64
	fading [8]fade
	tails  tails
}

type fade struct {
	voice
	left int
}

func (v *voices) remove(i int) {
	v.live &^= 1 << i
	v.active[i] = voice{}
}

// A written attack must survive its first sample. A Listen request may
// give up its slot even before it sounds.
func (v *voice) replaceable() bool {
	return v.pos > 0 || v.preview
}

func (v *voices) start(next voice) {
	if i := bits.TrailingZeros64(^v.live); i < maxVoices {
		v.active[i] = next
		v.live |= 1 << i
		return
	}

	var counts [music.MaxTracks]int
	for i := range v.active {
		x := &v.active[i]
		if x.replaceable() {
			counts[x.lane]++
		}
	}
	oldest := -1
	most, age := 0, 0
	for i := range v.active {
		x := &v.active[i]
		count := counts[x.lane]
		if x.replaceable() && (count > most || count == most && x.pos >= age) {
			oldest, most, age = i, count, x.pos
		}
	}
	if oldest < 0 {
		return
	}
	if old := v.active[oldest]; old.pos > 0 {
		for i := range v.fading {
			if v.fading[i].left == 0 {
				v.fading[i] = fade{old, v.tails.length}
				break
			}
		}
	}
	v.active[oldest] = next
}

func (v *voices) closeHats(tight instrument.Hat) {
	if tight == instrument.NoHat || tight == instrument.Open {
		return
	}
	for live := v.live; live != 0; live &= live - 1 {
		i := bits.TrailingZeros64(live)
		if x := &v.active[i]; x.hat > tight {
			v.tails.add(*x, v.tails.length)
			v.remove(i)
		}
	}
}
