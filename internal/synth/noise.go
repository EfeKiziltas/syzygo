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
	for _, b := range r.noise {
		if b.level <= 0 {
			// Later layers always start at the same place in the sequence.
			for range work {
				source.next()
			}
			continue
		}
		b.fill(work, hardness, &source)
		mixPart(mix, work, b.level*math.Pow(hardness, b.bite))
	}
	if r.reflections > 0 {
		reflect(mix, work, r.reflections)
	}
	normalise(mix, float32(r.drive*hardness))
	for i, x := range mix {
		mix[i] = float32(math.Tanh(float64(x)))
	}
}

// The upper pair of filters softens the stick, the lower pair removes bass.
func (b burst) fill(out []float32, hardness float64, rng *noise) {
	smooth := func(hz float64) float64 { return 1 - math.Exp(-tau*min(hz, Rate*.45)/Rate) }
	low, high := smooth(b.low), smooth(b.high*(1+hardness)/2)
	decay := math.Exp(-6.9 / (b.seconds * Rate))
	level := 1.0
	var t1, t2, b1, b2 float64
	active := min(len(out), frames(b.seconds*16))
	for i := range active {
		t1 += high * (rng.next() - t1)
		t2 += high * (t1 - t2)
		b1 += low * (t2 - b1)
		b2 += low * (t2 - b1 - b2)
		out[i] = float32((t2 - b1 - b2) * level)
		level *= decay
	}
	clear(out[active:])
	for range out[active:] {
		rng.next()
	}
	if b.rise > 0 {
		rise := frames(b.rise)
		for i := range min(rise, len(out)) {
			out[i] *= float32(i) / float32(rise)
		}
	}
}

func reflect(mix, work []float32, level float64) {
	smooth := float32(1 - math.Exp(-tau*5800/Rate))
	var last float32
	for i, direct := range mix {
		last += float32(smooth * (direct - last))
		work[i] = last
	}
	for _, echo := range [][2]float64{{.0053, .86}, {.0091, -.93}, {.0123, .78}, {.0206, -.62}, {.0283, .43}} {
		offset := frames(echo[0])
		gain := float32(echo[1] * level)
		for i := offset; i < len(mix); i++ {
			mix[i] += float32(work[i-offset] * gain)
		}
	}
}
