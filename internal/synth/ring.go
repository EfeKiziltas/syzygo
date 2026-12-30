package synth

import "math"

const tau = 2 * math.Pi

// Rotate a decaying point per mode. Eight together keeps the summation
// order of the reference. Only pitch changes need new trigonometry.
type partials struct {
	x, y, cos, sin [8]float32
}

func (p *partials) tune(tones []mode, pitch, rate float64) {
	for i, t := range tones {
		sine, cosine := math.Sincos(tau * t.hz * pitch / rate)
		decay := math.Exp(-6.9 / (t.seconds * rate))
		p.cos[i], p.sin[i] = float32(cosine*decay), float32(sine*decay)
	}
}

// Round each product before combining them. Fusing these operations on
// ARM64 would change the phase over thousands of samples.
func rotate(x, y, cos, sin float32) (float32, float32) {
	return float32(x*cos) - float32(y*sin), float32(x*sin) + float32(y*cos)
}

// Advance four samples per visit to the coordinates. Each sample still
// adds the eight modes in order. Both tuning intervals divide into fours.
func (p *partials) nextFour() (a, b, c, d float32) {
	for i := range p.x {
		x, y, cos, sin := p.x[i], p.y[i], p.cos[i], p.sin[i]
		x, y = rotate(x, y, cos, sin)
		a += y
		x, y = rotate(x, y, cos, sin)
		b += y
		x, y = rotate(x, y, cos, sin)
		c += y
		x, y = rotate(x, y, cos, sin)
		d += y
		p.x[i], p.y[i] = x, y
	}
	return a, b, c, d
}

func (p *partials) quiet() bool {
	done := true
	for i := range p.x {
		v := math.Float32frombits(max(magnitudeBits(p.x[i]), magnitudeBits(p.y[i])))
		if v >= 1e-5 {
			done = false
		}
		if v < 1e-30 {
			p.x[i], p.y[i] = 0, 0
		}
	}
	return done
}

func ring(out []float32, g group, hardness, edge, rate float64) {
	glide := g.glide * hardness
	block := 32
	if g.settle > 1 {
		block = 256
	}
	settle := math.Exp(-6.9 * float64(block) / (g.settle * rate))
	rise := float32(math.Exp(-1 / (max(g.rise, 1e-9) * rate)))
	highest := rate * .45 / (1 + glide)
	modes := g.modes
	for len(modes) > 0 {
		var group [8]mode
		var p partials
		n := 0
		for n < 8 && len(modes) > 0 {
			m := modes[0]
			modes = modes[1:]
			if m.hz >= highest {
				continue
			}
			group[n] = m
			ratio := m.hz / edge
			p.x[n] = float32(m.level * (1 / (1 + ratio*ratio)))
			n++
		}
		if n == 0 {
			return
		}
		p.tune(group[:n], 1, rate)
		missing := float32(0)
		if g.rise > 0 {
			missing = 1
		}
		above := glide
		for start := 0; start < len(out); start += block {
			if above > 1e-4 {
				p.tune(group[:n], 1+above, rate)
				above *= settle
			}
			if missing < 1e-30 {
				missing = 0
			}
			limit := min(start+block, len(out))
			add := func(i int, sample float32) {
				if i < limit {
					out[i] += float32(sample * (1 - missing))
					// Round before the next 1 - missing, including on ARM64.
					missing = float32(missing * rise)
				}
			}
			for i := start; i < limit; i += 4 {
				a, b, c, d := p.nextFour()
				add(i, a)
				add(i+1, b)
				add(i+2, c)
				add(i+3, d)
			}
			if p.quiet() {
				break
			}
		}
	}
}
