package synth

import (
	"math"
	"math/bits"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Rate is the exported WAV rate and the default for devices without a preference.
const Rate = 48000

// Hit shares its tail between three variations of the initial contact.
type Hit struct {
	Samples []float32
	Attacks [2][]float32
}

type Sound struct {
	Ghost, Stroke, Accent Hit
}

func (s *Sound) Hit(step music.Step) *Hit {
	switch step {
	case music.Accent:
		return &s.Accent
	case music.Stroke:
		return &s.Stroke
	default:
		return &s.Ghost
	}
}

func Render(d instrument.Design) *Sound { return RenderAt(d, Rate) }

// RenderAt prepares a sound at the validated output rate. Generate the
// resonances and noise on that clock, including both alternate contacts.
func RenderAt(d instrument.Design, rate int) *Sound {
	var r recipe
	switch d.Kind {
	case "drum":
		r = drum(d)
	case "bell":
		r = bell(d)
	case "cymbal":
		r = cymbal(d)
	default:
		panic("unknown embedded sound design: " + d.Kind)
	}
	r.rate = float64(rate)
	work := make([]float32, frames(r.seconds, r.rate))
	return &Sound{
		Ghost:  r.strike(.4, 0x9e3779b9, work, true),
		Stroke: r.strike(.7, 0x85ebca6b, work, true),
		Accent: r.strike(1, 0x27d4eb2f, work, true),
	}
}

func frames(seconds, rate float64) int { return max(1, int(math.Ceil(seconds*rate))) }

func (r recipe) strike(hardness float64, seed uint32, work []float32, variations bool) Hit {
	h := Hit{Samples: make([]float32, len(work))}
	if r.level <= 0 {
		return h
	}
	for _, g := range r.groups {
		if g.level <= 0 {
			continue
		}
		clear(work)
		ring(work, g, hardness, r.edge*hardness, r.rate)
		mixPart(h.Samples, work, g.level)
	}
	// Preserve the resonances before adding the noise of the stick.
	contact := frames(.02, r.rate)
	if variations && len(work) >= contact {
		for _, n := range r.noise {
			if n.level > 0 {
				for i := range h.Attacks {
					h.Attacks[i] = append([]float32(nil), h.Samples[:contact]...)
				}
				break
			}
		}
	}
	peak := float32(.45) * float32(r.level)
	r.excite(h.Samples, work, hardness, noise(seed))
	length := min(frames(.01, r.rate), len(work))
	fade, step := float32(0), 1/float32(length)
	for i := range length {
		h.Samples[len(work)-1-i] *= fade
		fade += step
	}
	normalise(h.Samples, peak)
	for i, attack := range h.Attacks {
		if len(attack) == 0 {
			continue
		}
		different := bits.RotateLeft32(seed, 11+5*i)
		r.excite(attack, work[:contact], hardness, noise(different))
		join(attack, h.Samples[:contact], peak)
	}
	return h
}

func mixPart(out, part []float32, level float64) {
	normalise(part, float32(level))
	for i, s := range part {
		out[i] += s
	}
}

// Clearing the sign bit puts IEEE 754 magnitudes in unsigned order.
// Compare them directly and convert just the peak back to a sample.
func magnitudeBits(x float32) uint32 { return math.Float32bits(x) & 0x7fff_ffff }

func normalise(v []float32, peak float32) {
	var largest uint32
	for _, x := range v {
		largest = max(largest, magnitudeBits(x))
	}
	loud := math.Float32frombits(largest)
	if loud == 0 {
		return
	}
	gain := peak / loud
	if math.IsInf(float64(gain), 0) {
		// A user's barely audible layer can need a gain above MaxFloat32.
		for i := range v {
			v[i] = (v[i] / loud) * peak
		}
		return
	}
	for i := range v {
		v[i] *= gain
	}
}

// Crossfade into the common tail over 5 ms, matching the peak and bringing
// the energy of the contacts closer without flattening the loudest hits.
func join(a, main []float32, peak float32) {
	weight := func(i int) float32 { return min(1, float32(len(a)-1-i)/float32(max(1, len(a)/4))) }
	gain := float32(math.MaxFloat32)
	for i := range a {
		w := weight(i)
		a[i] *= w
		if a[i] == 0 {
			continue
		}
		room := peak
		if a[i] < 0 {
			room = -peak
		}
		gain = min(gain, (room-float32((1-w)*main[i]))/a[i])
	}
	var target, energy float32
	for i := range a {
		a[i] = float32(a[i]*gain) + float32(main[i]*(1-weight(i)))
		target += float32(main[i] * main[i])
		energy += float32(a[i] * a[i])
	}
	if energy == 0 {
		return
	}
	ratio := float32(math.Sqrt(float64(target / energy)))
	change := min(.5, max(-.5, (ratio-1)*1.5))
	for i, v := range a {
		height := v / peak
		a[i] *= 1 + float32(weight(i)*change*(1-float32(height*height)))
	}
}

// Clicks prepares the downbeat and the remaining quarter notes, in order.
func Clicks(kind int) [2]Hit { return ClicksAt(kind, Rate) }

func ClicksAt(kind, rate int) [2]Hit {
	var d instrument.Design
	k := &d.Knobs
	k.Seconds, k.Level = .07, 1
	var pitch [2]float64
	switch kind {
	case 1:
		pitch = [2]float64{1150, 860}
		k.Clank, k.Overtones, k.Stick, k.Brightness = 1, .4, .25, .4
	case 2:
		pitch = [2]float64{1500, 1000}
		k.Seconds, k.Brightness = .1, .5
	default:
		pitch = [2]float64{2000, 1500}
		k.Clank, k.Overtones, k.Stick, k.Brightness = .3, .2, .4, .7
	}
	var hits [2]Hit
	for i, hz := range pitch {
		k.Pitch = hz
		r := bell(d)
		r.rate = float64(rate)
		hits[i] = r.strike(1, 0x27d4eb2f, make([]float32, frames(k.Seconds, r.rate)), false)
	}
	return hits
}
