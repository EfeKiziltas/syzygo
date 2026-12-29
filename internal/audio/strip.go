package audio

import "math"

// Strip contains only control values and precomputed coefficients. Filter
// memory belongs to the mixer so a control edit cannot reset a ringing note.
type Strip struct {
	gain, step float32
	smooth     int
	filters    [3]biquad
}

// WithGain keeps this strip's EQ and ramp speed at the same output rate.
func (s Strip) WithGain(gain float32) Strip {
	if gain != gain {
		gain = 1
	}
	s.gain = min(1, max(0, gain))
	return s
}

type biquad struct{ b0, b1, b2, a1, a2 float32 }

func NewStrip(gain float32, db [3]int) Strip { return NewStripAt(gain, db, Rate) }

// NewStripAt designs two shelves and a peaking filter from the RBJ audio EQ
// cookbook. Expensive operations happen only when preparing the plan.
func NewStripAt(gain float32, db [3]int, rate int) Strip {
	frames := max(1, rate/200)
	s := Strip{step: 1 / float32(frames), smooth: frames}.WithGain(gain)
	for i, level := range db {
		if level == 0 {
			continue
		}
		hz := [3]float64{200, 1000, 5000}[i]
		a := math.Pow(10, float64(level)/40)
		si, co := math.Sincos(2 * math.Pi * min(hz, .45*float64(rate)) / float64(rate))
		q := 1 / math.Sqrt2
		if i == 1 {
			q = .7
		}
		alpha := si / (2 * q)
		root := 2 * math.Sqrt(a) * alpha
		var b0, b1, b2, a0, a1, a2 float64
		switch i {
		case 0:
			b0 = a * ((a + 1) - (a-1)*co + root)
			b1 = 2 * a * ((a - 1) - (a+1)*co)
			b2 = a * ((a + 1) - (a-1)*co - root)
			a0 = (a + 1) + (a-1)*co + root
			a1 = -2 * ((a - 1) + (a+1)*co)
			a2 = (a + 1) + (a-1)*co - root
		case 1:
			b0, b1, b2 = 1+alpha*a, -2*co, 1-alpha*a
			a0, a1, a2 = 1+alpha/a, -2*co, 1-alpha/a
		case 2:
			b0 = a * ((a + 1) + (a-1)*co + root)
			b1 = -2 * a * ((a - 1) + (a+1)*co)
			b2 = a * ((a + 1) + (a-1)*co - root)
			a0 = (a + 1) - (a-1)*co + root
			a1 = 2 * ((a - 1) - (a+1)*co)
			a2 = (a + 1) - (a-1)*co - root
		}
		s.filters[i] = biquad{float32(b0 / a0), float32(b1 / a0), float32(b2 / a0), float32(a1 / a0), float32(a2 / a0)}
	}
	return s
}

type bands struct {
	coeff  [3]biquad
	z1, z2 [3]float32
	n      uint8
}

// The product of two 24-bit significands fits exactly in float64. Retain
// it until after addition, as in the reference's single-precision EQ.
func mulAdd(a, b, c float32) float32 {
	return float32(float64(a)*float64(b) + float64(c))
}

func (b *bands) filter(x float32) float32 {
	b.n++
	for i := range b.coeff {
		c := &b.coeff[i]
		if c.b0 == 0 {
			continue
		}
		y := mulAdd(c.b0, x, b.z1[i])
		b.z1[i] = mulAdd(c.b1, x, b.z2[i]) - float32(c.a1*y)
		b.z2[i] = float32(c.b2*x) - float32(c.a2*y)
		if !finite(y) || !finite(b.z1[i]) || !finite(b.z2[i]) {
			y, b.z1[i], b.z2[i] = 0, 0, 0
		}
		x = y
	}
	if b.n%64 == 0 {
		for i := range b.coeff {
			if abs(b.z1[i]) < 1e-20 {
				b.z1[i] = 0
			}
			if abs(b.z2[i]) < 1e-20 {
				b.z2[i] = 0
			}
		}
	}
	return x
}

type channel struct {
	active, coming bands
	target         Strip
	gain           float32
	blend          int
	flat, pending  bool
}

func (c *channel) snap(s Strip) {
	*c = channel{target: s, gain: s.gain, active: bands{coeff: s.filters}, flat: s.filters == [3]biquad{}}
}

func (c *channel) set(s Strip) {
	if s.smooth == 0 {
		// An unset strip means silence. Keep the current ramp speed
		// and give any pending EQ change at least one frame to run.
		s.smooth = max(1, c.target.smooth)
		s.step = 1 / float32(s.smooth)
	}
	c.target = s
	c.pending = s.filters != c.active.coeff
	if c.blend == 0 {
		c.flat = !c.pending && c.active.coeff == [3]biquad{}
	}
}

func (c *channel) bypass() bool { return c.flat && c.gain == 1 && c.target.gain == 1 }

// Skip only settled strips with no filter tail. Keep the 64-frame
// flush aligned with the next hit, as if we had processed each zero.
func (c *channel) skipSilence(frames int) bool {
	if c.gain != c.target.gain || c.pending || c.blend > 0 {
		return false
	}
	if !c.flat {
		if c.active.z1 != [3]float32{} || c.active.z2 != [3]float32{} {
			return false
		}
		c.active.n += uint8(frames)
	}
	return true
}

func (c *channel) tick(x float32) float32 {
	// Five milliseconds is the time for a full-scale change. Smaller
	// moves and reversals approach their target at the same speed.
	if c.gain != c.target.gain {
		distance := c.target.gain - c.gain
		if abs(distance) <= c.target.step {
			c.gain = c.target.gain
		} else if distance > 0 {
			c.gain += c.target.step
		} else {
			c.gain -= c.target.step
		}
	}
	if c.flat {
		return x * c.gain
	}
	if c.blend == 0 && c.pending {
		c.coming = bands{coeff: c.target.filters}
		c.blend = c.target.smooth
	}
	y := c.active.filter(x)
	if c.blend > 0 {
		z := c.coming.filter(x)
		y = z + float32((y-z)*(float32(c.blend)/float32(c.target.smooth)))
		c.blend--
		if c.blend == 0 {
			c.active = c.coming
			c.pending = c.target.filters != c.active.coeff
			c.flat = !c.pending && c.active.coeff == [3]biquad{}
		}
	}
	return y * c.gain
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func finite(x float32) bool { return math.Float32bits(x)&0x7f800000 != 0x7f800000 }

func limit(x float32) float32 {
	if x != x {
		return 0
	}
	const threshold = float32(.9)
	const room = 1 - threshold
	if abs(x) <= threshold {
		return x
	}
	y := min(float32(1), mulAdd(room, float32(math.Tanh(float64((abs(x)-threshold)/room))), threshold))
	if x < 0 {
		return -y
	}
	return y
}
