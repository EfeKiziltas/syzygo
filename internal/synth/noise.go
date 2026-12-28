package synth

import "math"

// Repeatable excitation makes a given strike identical live and offline.
type noise uint32

func (n *noise) next() float64 {
	v := *n
	v ^= v << 13
	v ^= v >> 17
	v ^= v << 5
	*n = v
	return float64(v)/2147483648 - 1
}

func (r recipe) excite(mix, work []float32, hardness float64, source noise) {
	last := len(r.noise)
	for last > 0 && r.noise[last-1].level <= 0 {
		last--
	}
	for _, b := range r.noise[:last] {
		if b.level <= 0 {
			// Later layers always start at the same place in the sequence.
			for range draws(len(work), r.rate) {
				source.next()
			}
			continue
		}
		b.fill(work, hardness, &source, r.rate)
		mixPart(mix, work, b.level*math.Pow(hardness, b.bite))
	}
	if r.reflections > 0 {
		reflect(mix, work, r.reflections, r.rate)
	}
	normalise(mix, float32(r.drive*hardness))
	for i, x := range mix {
		mix[i] = float32(math.Tanh(float64(x)))
	}
}

// Draw at up to 48 kHz. At a higher rate, generating fresh noise changes
// the balance of a repeated stick contact against the sustained wash.
const noiseRate = 48000

func draws(length int, rate float64) int {
	return int(math.Ceil(float64(length) * min(rate, noiseRate) / rate))
}

// The upper pair of filters softens the stick, the lower pair removes bass.
func (b burst) fill(out []float32, hardness float64, rng *noise, outputRate float64) {
	rate := min(noiseRate, outputRate)
	smooth := func(hz float64) float64 { return 1 - math.Exp(-tau*min(hz, rate*.45)/rate) }
	low, high := smooth(b.low), smooth(b.high*(1+hardness)/2)
	decay := math.Exp(-6.9 / (b.seconds * rate))
	level := 1.0
	var t1, t2, b1, b2 float64
	length := draws(len(out), outputRate)
	active := min(length, frames(b.seconds*16, rate))
	next := func() float64 {
		t1 += high * (rng.next() - t1)
		t2 += high * (t1 - t2)
		b1 += low * (t2 - b1)
		b2 += low * (t2 - b1 - b2)
		x := (t2 - b1 - b2) * level
		level *= decay
		return x
	}
	if outputRate > noiseRate {
		stretch(out, active, outputRate, next)
	} else {
		for i := range active {
			out[i] = float32(next())
		}
		clear(out[active:])
	}
	for range length - active {
		rng.next()
	}
	if b.rise > 0 {
		rise := frames(b.rise, outputRate)
		step := 1 / float64(rise)
		for i := range min(rise, len(out)) {
			out[i] *= float32(float64(i) * step)
		}
	}
}

// Interpolate four neighbouring samples with a Catmull–Rom spline.
// The two neighbours beyond the burst are silence. Keep only the current
// interval, even for long cymbal tails.
func stretch(out []float32, active int, rate float64, next func() float64) {
	draw := func(i int) float64 {
		if i >= active {
			return 0
		}
		return next()
	}
	left, start, end := 0.0, draw(0), draw(1)
	phase, inverse := 0.0, 1/rate
	pos := 0
	for i := range active + 1 {
		right := draw(i + 2)
		a := end - left
		b := 2*left - 5*start + 4*end - right
		c := 3*(start-end) + right - left
		for phase < rate && pos < len(out) {
			t := phase * inverse
			out[pos] = float32(start + .5*t*(a+t*(b+t*c)))
			phase += noiseRate
			pos++
		}
		phase -= rate
		left, start, end = start, end, right
	}
	clear(out[pos:])
}

func reflect(mix, work []float32, level, rate float64) {
	smooth := float32(1 - math.Exp(-tau*5800/rate))
	var last float32
	for i, direct := range mix {
		last += float32(smooth * (direct - last))
		work[i] = last
	}
	for _, echo := range [][2]float64{{.0053, .86}, {.0091, -.93}, {.0123, .78}, {.0206, -.62}, {.0283, .43}} {
		offset := frames(echo[0], rate)
		gain := float32(echo[1] * level)
		for i := offset; i < len(mix); i++ {
			mix[i] += float32(work[i-offset] * gain)
		}
	}
}
