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

func (p *partials) next() float32 {
	var sum float32
	// Index both arrays in place. Ranging over the values copies eight
	// coordinates for every sample of every group.
	for i := range p.x {
		x, y := p.x[i], p.y[i]
		// Round each product before rotating. Fusing these operations on
		// ARM64 would change the phase over thousands of samples.
		p.x[i] = float32(x*p.cos[i]) - float32(y*p.sin[i])
		p.y[i] = float32(x*p.sin[i]) + float32(y*p.cos[i])
		sum += p.y[i]
	}
	return sum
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
			for i := start; i < min(start+block, len(out)); i++ {
				out[i] += float32(p.next() * (1 - missing))
				missing *= rise
			}
			if p.quiet() {
				break
			}
		}
	}
}
