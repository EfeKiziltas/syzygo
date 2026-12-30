package music

import (
	"math"
	"testing"
)

func TestGridAndRepeat(t *testing.T) {
	if got := DefaultTuplet.Time(4, 100, 0).String(); got != "3⅕" {
		t.Fatal(got)
	}
	if got := DefaultTuplet.Time(5, 100, 0).String(); got != "4" {
		t.Fatal(got)
	}
	if got := Triplet.Time(3, 120, 80); got != Beats(3, 2) {
		t.Fatal(got)
	}
	if got := Beats(1, 2).Frames(120, 44101); got != 11025 {
		t.Fatal(got)
	}
	if got := Beats(1, 2).Frames(120, 44102); got != 11026 {
		t.Fatal(got)
	}
	for _, g := range []Grid{{}, {0, 1, true}, {33, 1, true}, {1, 33, true}, {5, 4, false}} {
		if g.Valid() {
			t.Errorf("accepted %+v", g)
		}
	}
}

func TestPlayheadBoundaries(t *testing.T) {
	for steps := 1; steps <= 32; steps++ {
		for beats := 1; beats <= 32; beats++ {
			g := Grid{steps, beats, true}
			for i := 1; i <= 128; i++ {
				at := g.Time(i, 100, 0).Float64()
				if got := g.StepAt(at); got != i {
					t.Fatalf("%s at %v beats showed step %d, want %d", g, at, got, i)
				}
				if g.NextStep(math.Nextafter(at, 0)) != at || g.NextStep(at) != g.Time(i+1, 100, 0).Float64() {
					t.Fatalf("%s did not advance its next boundary at %v", g, at)
				}
				if g.StepAt(math.Nextafter(at, 0)) != i-1 || g.StepAt(math.Nextafter(at, math.Inf(1))) != i {
					t.Fatalf("%s stepped early or late at %v", g, at)
				}
			}
		}
	}
	for _, at := range []float64{-1, 0, math.NaN(), math.Inf(1)} {
		if Sixteenth.StepAt(at) != 0 {
			t.Fatal("invalid position", at)
		}
	}
}

func TestBarLabels(t *testing.T) {
	for _, tc := range []struct {
		b           Beat
		bar         int
		beats, bars string
	}{
		{Beats(42, 1), 4, "42 beats", "10½ bars"},
		{Beats(42, 1), 7, "42 beats", "6 bars"},
		{Beats(1, 1), 1, "1 beat", "1 bar"},
		{Beats(1, 2), 4, "½ beat", "⅛ bar"},
		{Beats(4, 3), 4, "1⅓ beats", "⅓ bar"},
		{Beats(15, 4), 4, "3¾ beats", "15/16 bar"},
		{Beats(33, 7), 3, "4 5/7 beats", "1 4/7 bars"},
		{Beat{}, 4, "–", "–"},
	} {
		if got := tc.b.Label("beat"); got != tc.beats {
			t.Error(got)
		}
		if got := tc.b.Bars(tc.bar).Label("bar"); got != tc.bars {
			t.Error(got)
		}
	}
	if Beats(1, math.MaxUint64).Bars(16).Den != 0 {
		t.Fatal("overflowing bar count")
	}
}
func TestCycle(t *testing.T) {
	for _, tc := range []struct {
		lengths []Beat
		want    Beat
	}{
		{[]Beat{{7, 4}, {1, 1}, {2, 1}, {3, 4}}, Beats(42, 1)},
		{[]Beat{{2, 3}, {4, 9}}, Beats(4, 3)},
		{[]Beat{{math.MaxUint64, 1}, {2, 1}}, Beat{}},
		{[]Beat{{1, 0}}, Beat{}}, {nil, Beat{}},
	} {
		got, ok := CommonCycle(tc.lengths)
		if got != tc.want || ok != (tc.want.Den > 0) {
			t.Errorf("%v gave %v, %v", tc.lengths, got, ok)
		}
	}
	if !Beats(math.MaxUint64-1, math.MaxUint64).Less(Beats(math.MaxUint64, math.MaxUint64-1)) {
		t.Fatal("overflow comparing beats")
	}
}
func TestNotation(t *testing.T) {
	c := Cell(".")
	for _, s := range []Step{Stroke, Accent, Ghost, Rest} {
		c = c.Set(0, c.At(0).Next())
		if c.At(0) != s {
			t.Fatal(c)
		}
	}
	if NotationKey != "X accent · x stroke · g ghost · . rest" {
		t.Fatal(NotationKey)
	}
	if SpokenNotationKey != "Use capital X for accent, lower-case x for stroke, lower-case g for ghost, full stop for rest." {
		t.Fatal(SpokenNotationKey)
	}
	c, err := ParseCell("gX.x")
	if err != nil || c.Resize(6) != "gX.x.." || c.Resize(2) != "gX" || c.Resize(0) != "g" || len(c.Resize(100)) != 32 {
		t.Fatal(c, err)
	}
	for _, v := range []string{"", "gq", "Ÿ", "🙂", "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"} {
		if _, err := ParseCell(v); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
}

func TestInvisibleStep(t *testing.T) {
	for symbol, name := range map[string]string{
		" ": "Space", "\t": "Tab", "\r": "Line break", "\n": "Line break",
		"\x00": "Null character", "\u00a0": "Non-breaking space", "\u200b": "Zero-width space",
		"\u202e": "Character U+202E", "\u0301": "Character U+0301",
	} {
		want := name + " at position 3 is not a step. Use X accent, x stroke, g ghost or . rest"
		if _, err := ParseCell("Xg" + symbol + "."); err == nil || err.Error() != want {
			t.Errorf("%q: got %v, want %s", symbol, err, want)
		}
	}
}

func FuzzCell(f *testing.F) {
	f.Add("X.gx")
	f.Add("X?")
	f.Fuzz(func(t *testing.T, text string) {
		c, err := ParseCell(text)
		if err != nil {
			return
		}
		if string(c) != text || len(c) < 1 || len(c) > 32 {
			t.Fatal(c)
		}
		for i := range c {
			s := c.At(i)
			if s.Next().Next().Next().Next() != s || s.Name() == "" {
				t.Fatal(s)
			}
		}
	})
}
