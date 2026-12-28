package synth

import (
	"math"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestKitQuality(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range instrument.Families {
		for _, patch := range k[family] {
			if testing.Short() && patch.Slot != 0 {
				continue
			}
			t.Run(family.Name()+"/"+patch.Name, func(t *testing.T) {
				for _, rate := range ReferenceRates() {
					if testing.Short() && rate != 44100 && rate != 96000 {
						continue
					}
					s := RenderAt(patch.Design, rate)
					if err := checkSound(s, rate); err != nil {
						t.Fatalf("%d Hz: %v", rate, err)
					}
					for _, h := range []Hit{s.Ghost, s.Stroke, s.Accent} {
						a, b := h.Attacks[0], h.Attacks[1]
						n := rate / 50
						if len(a) == 0 && len(b) == 0 {
							continue
						}
						if len(a) != n || len(b) != n || a[n-1] != h.Samples[n-1] || b[n-1] != a[n-1] ||
							slices.Equal(a, b) || slices.Equal(a, h.Samples[:n]) || slices.Equal(b, h.Samples[:n]) {
							t.Fatalf("%d Hz: contacts failed to vary or rejoin at 20 ms", rate)
						}
					}
				}
			})
		}
	}
}

func TestQualityFailures(t *testing.T) {
	stroke := func(n int) Hit {
		data := make([]float32, 22)
		for i := range n {
			data[i] = .4
			if i%2 != 0 {
				data[i] = -.4
			}
		}
		data[19] = .05
		return Hit{Samples: data, Attacks: [2][]float32{slices.Clone(data[:20]), slices.Clone(data[:20])}}
	}
	for _, tc := range []struct {
		change func(*Sound)
		want   error
	}{
		{func(*Sound) {}, nil},
		{func(s *Sound) { s.Ghost.Samples[20] = float32(math.Inf(1)) }, errBroken},
		{func(s *Sound) { s.Stroke.Attacks[1][12] = float32(math.NaN()) }, errBroken},
		{func(s *Sound) { s.Stroke.Attacks[1] = nil }, errBroken},
		{func(s *Sound) { s.Accent = Hit{} }, errQuiet},
		{func(s *Sound) { s.Accent.Samples[0] = .2; clear(s.Accent.Samples[1:]) }, errQuiet},
		{func(s *Sound) { s.Accent.Samples[1] = -.451 }, errLoud},
		{func(s *Sound) { s.Stroke.Attacks[0][1] = -.4002 }, errUneven},
		{func(s *Sound) { s.Ghost.Samples[21] = -.0001 }, errCutOff},
		{func(s *Sound) { clear(s.Ghost.Attacks[1]); s.Ghost.Attacks[1][10] = .4 }, errLate},
		{func(s *Sound) { s.Stroke.Attacks[1] = stroke(2).Attacks[0] }, errDull},
		{func(s *Sound) { s.Ghost.Attacks[0] = stroke(8).Attacks[0] }, errDull},
	} {
		s := &Sound{Ghost: stroke(2), Stroke: stroke(4), Accent: stroke(8)}
		tc.change(s)
		if got := checkSound(s, 1000); got != tc.want {
			t.Errorf("want %v, got %v", tc.want, got)
		}
	}
}

func TestDesignControls(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		p     *instrument.Preset
		count int
	}{{k[instrument.Snare][0], 10}, {k[instrument.Ride][3], 8}, {k[instrument.HiHat][0], 8}} {
		d := tc.p.Design
		if len(d.Controls()) != tc.count {
			t.Fatal(d.Kind, len(d.Controls()))
		}
		for _, knob := range d.Controls() {
			v := (knob.Max + knob.Min) * .5
			if knob.ID == "seconds" {
				v = .12
			}
			if err := d.Set(knob.ID, v); err != nil {
				t.Fatal(err)
			}
		}
		original := Render(d)
		again := RenderAt(d, Rate)
		for i, h := range []Hit{original.Ghost, original.Stroke, original.Accent} {
			repeat := []Hit{again.Ghost, again.Stroke, again.Accent}[i]
			if !slices.Equal(h.Samples, repeat.Samples) || !slices.Equal(h.Attacks[0], repeat.Attacks[0]) || !slices.Equal(h.Attacks[1], repeat.Attacks[1]) {
				t.Fatalf("unrepeatable %s strength %d", d.Kind, i)
			}
		}
		for _, knob := range d.Controls() {
			changed := d
			if err := changed.Set(knob.ID, knob.Min); err != nil {
				t.Fatal(err)
			}
			first := Render(changed).Accent.Samples
			if slices.Equal(original.Accent.Samples, first) ||
				len(first) == len(original.Accent.Samples) && slices.Equal(original.Accent.Samples[:len(first)/2], first[:len(first)/2]) {
				t.Errorf("%s %s has no effect on the attack", d.Kind, knob.Label)
			}
		}
	}
	cup, cow := k[instrument.Ride][3], k[instrument.Cowbell][0]
	if cup.Kind != "bell" || cow.Kind != "bell" || cup.Knobs.Clank >= cow.Knobs.Clank ||
		slices.Equal(Render(cup.Design).Accent.Samples[:Rate/50], Render(cow.Design).Accent.Samples[:Rate/50]) {
		t.Fatal("ride bell lost its distinction from the cowbell")
	}
}

func TestTinyLayers(t *testing.T) {
	samples := []float32{math.SmallestNonzeroFloat32, -math.SmallestNonzeroFloat32, 0}
	normalise(samples, .45)
	if !slices.Equal(samples, []float32{.45, -.45, 0}) {
		t.Fatal(samples)
	}
}
