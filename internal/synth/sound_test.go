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

func BenchmarkRide(b *testing.B) {
	k, err := instrument.Load()
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		Render(k[instrument.Ride][0].Design)
	}
}
