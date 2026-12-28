// Package synth prepares immutable percussion sounds away from the output
// callback. The modal models and tuning come from Syzygy v2.1.0, used under
// the MIT licence (docs/syzygy-LICENSE-MIT.txt).
package synth

import (
	"math"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// A mode decays by 60 dB in seconds. Related modes move and scale together.
type mode struct{ hz, level, seconds float64 }
type group struct {
	modes         []mode
	level, rise   float64
	glide, settle float64
}
type burst struct {
	level, low, high, seconds, bite, rise float64
}
type recipe struct {
	rate                                     float64
	seconds, level, edge, reflections, drive float64
	groups                                   []group
	noise                                    []burst
}

func drum(d instrument.Design) recipe {
	k := d.Knobs
	b, s, hz := k.Body, k.Seconds, k.Pitch
	head := []mode{{1, 1, 0}, {1.59, .7, 0}, {2.14, .5, 0}, {2.65, .4, 0}, {2.92, .3, 0}, {3.6, .25, 0}}
	for i, m := range head {
		if i > 0 {
			m.level *= k.Overtones
		}
		head[i] = mode{hz * m.hz, m.level, s * math.Pow(m.hz, -1.3)}
	}
	shell := []mode{
		{1.043, .63, .76}, {1.89, .68, .71}, {2.38, .68, .69}, {2.77, .77, .53},
		{3.08, .71, .71}, {3.78, .82, .65}, {5.50, .21, .29}, {9.57, .18, .32},
	}
	scaleModes(shell, hz, s)
	up := math.Exp2(3 * k.Brightness)
	beater := up * math.Exp2(-(1.9+.5*k.Wires)*b)
	wires := up * math.Exp2(-1.25*b)
	air := up * math.Exp2(-2.8*b)
	length := s * 1.2
	return recipe{
		seconds: length, level: k.Level, edge: 500 * math.Exp2(5*k.Brightness), reflections: .34 * b, drive: 1 + 2*k.Punch,
		groups: []group{
			{modes: head, level: 1, glide: 1.5 * k.Drop, settle: s * .25},
			{modes: shell, level: b * k.Overtones * 1.7, rise: .0025},
		},
		noise: []burst{
			{k.Click, 800 * beater, 3200 * beater, .02 + .029*b, 1, 0},
			{k.Wires, 600 * wires, 3000 * wires, length * (1 - .25*b), .7 + .12*b, .007 * b},
			{b * (.32*k.Wires + .11*k.Click), 370 * air, 1000 * air, s * .7, .9, .005},
			{b * .42 * k.Wires, 310 * wires, 1300 * wires, length * .92, .5, .028},
		},
	}
}

func bell(d instrument.Design) recipe {
	k := d.Knobs
	b, s, hz := k.Body, k.Seconds, k.Pitch
	blend := func(cup, side float64) float64 { return cup + (side-cup)*k.Clank }
	// Pitch ratios interpolate from a round cup to a folded cowbell.
	partials := [][3]float64{
		{1, 1, 1}, {1.71, 1.49, .9}, {2.59, 2.48, .6}, {3.58, 3.33, .55},
		{4.8, 4.47, .45}, {6.32, 5.85, .35}, {8.37, 7.44, .25},
	}
	main := make([]mode, len(partials))
	for i, p := range partials {
		ratio := blend(p[0], p[1])
		level := p[2]
		if i > 0 {
			level *= k.Overtones
		}
		main[i] = mode{hz * ratio, level, s * math.Pow(ratio, -.8)}
	}
	sides := [][2]mode{
		{{2, .38, 1.52}, {1.05, .95, .81}}, {{2.49, .24, 1.11}, {1.54, .56, .47}},
		{{4.38, .49, .61}, {2.42, .24, .35}}, {{4.48, .57, .53}, {3.86, .22, .33}},
		{{5.62, .72, .48}, {4.87, .29, .45}}, {{5.69, .51, .51}, {6.06, .87, .39}},
		{{6.96, .68, .44}, {6.21, .66, .31}}, {{7.13, .53, .42}, {7.54, .57, .26}},
	}
	side := make([]mode, len(sides))
	for i, p := range sides {
		x, y := p[0], p[1]
		side[i] = mode{hz * blend(x.hz, y.hz), blend(x.level, y.level), s * blend(x.seconds, y.seconds)}
	}
	ringing := b * k.Overtones
	bow := ringing * (1 - k.Clank)
	up := math.Exp2(2*(k.Brightness-.5) - .32*b)
	return recipe{
		seconds: s, level: k.Level, edge: 1500 * math.Exp2(3*k.Brightness), reflections: .27 * b, drive: 1,
		groups: []group{
			{modes: main, level: 1 - .29*bow},
			{modes: side, level: ringing * blend(2.1, 1.49), rise: .004},
			wash(bow*1.95, hz/660, s),
		},
		noise: []burst{
			{k.Stick * (1 + 1.6*b), 2000 * up, 9000 * up, .01 + .076*b, .9, 0},
			{ringing * blend(1.26, .22), 1800, 6800, s * .89, .62, .01},
		},
	}
}

func cymbal(d instrument.Design) recipe {
	k := d.Knobs
	b, s := k.Body, k.Seconds
	up := math.Exp2(1.5 * (k.Brightness - .5))
	tip := []mode{
		{242, 1.15, .058}, {637, .52, .064}, {3871, .81, .094}, {3932, .66, .077},
		{4810, .73, .11}, {4862, .65, .13}, {6570, .9, .03}, {6901, .99, .043},
	}
	bow := []mode{
		{353, .19, .51}, {623, .15, .25}, {1221, .08, .51}, {1590, .12, 1.04},
		{1624, .19, 1.12}, {2011, .08, .93}, {2108, .14, .83}, {2651, .15, .98},
		{2694, .21, .92}, {3277, .19, .69}, {3866, .23, .54}, {3912, .25, .49},
		{3965, .26, .44}, {4823, .36, .33}, {4917, .38, .32}, {5913, .29, .26},
	}
	scaleModes(tip, up, 1)
	scaleModes(bow, up, s)
	band := func(v burst, octaves float64) burst {
		shift := up * math.Exp2(-octaves*b)
		v.low *= shift
		v.high = min(v.high*shift, 14000)
		return v
	}
	return recipe{
		seconds: s, level: k.Level, edge: 14000 * up, reflections: .13 * b, drive: 1.2,
		groups: []group{
			{modes: tip, level: .98 * b * k.Stick, rise: .009},
			{modes: bow, level: .33 * b, rise: .0011, glide: .007, settle: 3.45},
			{modes: shimmer(300, 3200*up, 9000*up, .35, .25), level: k.Ping, rise: .001},
			{modes: shimmer(500, 900*up, 10000*up, s, s*.6), level: k.Ring, rise: .003},
			wash(b*.23, up, s),
		},
		noise: []burst{
			band(burst{k.Stick, 4000, 13000, .05 - .037*b, .8 - .3*b, 0}, 1.24),
			band(burst{k.Stick * (.4 - .15*b), 3500, 11000, .3 - .23*b, -.3 + .82*b, 0}, .87),
			band(burst{k.Wash, 5000, 14000, s * (.7 + .04*b), .3, .009 * b}, 1.71),
			band(burst{k.Wash * (.3 + .45*b), 2000, 6000, s * (.5 + .54*b), -.6 * (1 - b), .019 * b}, 1.4),
		},
	}
}

func scaleModes(modes []mode, hz, seconds float64) {
	for i := range modes {
		modes[i].hz *= hz
		modes[i].seconds *= seconds
	}
}

func wash(level, up, seconds float64) group {
	return group{modes: shimmer(32, 1240*up, 6700*up, seconds*1.72, seconds*.52), level: level, rise: .013, glide: .007, settle: 3.45}
}

// Distribute dense inharmonic modes once, identically for each strength.
func shimmer(count int, low, high, lowTime, highTime float64) []mode {
	seed := noise(0xc2b2ae35)
	random := func() float64 { return .5 * (seed.next() + 1) }
	out := make([]mode, count)
	for i := range out {
		pos := (float64(i) + random()) / float64(count)
		hz := low + (high-low)*pos
		height := math.Log(hz/low) / math.Log(high/low)
		out[i] = mode{hz, .2 + random(), lowTime * math.Pow(highTime/lowTime, height)}
	}
	return out
}
