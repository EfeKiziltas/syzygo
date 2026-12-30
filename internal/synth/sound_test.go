package synth

import (
	"math"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestHits(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range instrument.Families {
		for _, p := range kit[f] {
			if testing.Short() && p.Slot != 0 {
				continue
			}
			t.Run(f.Name()+"/"+p.Name, func(t *testing.T) {
				s := Render(p.Design)
				for _, h := range []*Hit{&s.Ghost, &s.Stroke, &s.Accent} {
					main := h.Samples
					if main[len(main)-1] != 0 {
						t.Fatal("tail did not fade to zero")
					}
					peak := max(slices.Max(main), -slices.Min(main))
					if math.IsNaN(float64(peak)) || math.Abs(float64(peak)-.45*p.Knobs.Level) > .00001 {
						t.Fatal(peak)
					}
					for _, a := range h.Attacks {
						if a == nil {
							continue
						}
						if len(a) != 960 || a[959] != main[959] || slices.Equal(a, main[:960]) {
							t.Fatal("contact join")
						}
					}
				}
			})
		}
	}
}

func TestClick(t *testing.T) {
	for i := range 3 {
		hits := Clicks(i)
		if slices.Equal(hits[0].Samples, hits[1].Samples) {
			t.Fatal("no downbeat", i)
		}
	}
}

func TestNormalisePeak(t *testing.T) {
	silence := math.Float32frombits(1 << 31)
	for _, sign := range []float32{-1, 1} {
		samples := []float32{silence, -sign * 2, sign * 4, sign}
		normalise(samples, .5)
		if !slices.Equal(samples, []float32{0, -sign * .25, sign * .5, sign * .125}) ||
			math.Float32bits(samples[0]) != math.Float32bits(silence) {
			t.Fatal("wrong peak or sign", samples)
		}
	}
}

func TestQuietPartials(t *testing.T) {
	// A negative coordinate exactly at either boundary still counts.
	var p partials
	p.x[1], p.y[2] = -1e-5, -1e-30
	p.x[4], p.y[4] = -1e-31, 1e-31
	if p.quiet() || p.y[2] != -1e-30 || p.x[4] != 0 || p.y[4] != 0 {
		t.Fatal("lost a ringing partial or retained a tiny one", p)
	}
	p.x[1] = -1e-6
	if !p.quiet() {
		t.Fatal("continued after the last partial faded", p)
	}
}

func BenchmarkRide(b *testing.B) {
	k, err := instrument.Load()
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		Render(k[instrument.Ride][0].Design)
	}
}
