package audio

import (
	"slices"
	"testing"
)

// Stop takes effect before the next sample. An existing hit keeps its
// voice and both strips, even past the time of the next written stroke.
func TestStopRingsThroughStrips(t *testing.T) {
	a := testPart(1, slices.Repeat([]float32{.25}, 10000))
	a.Cell = "XX"
	p := testPlan(a)
	p.Strips[0] = NewStrip(.75, [3]int{3, -7, 4})
	p.Master = NewStrip(.9, [3]int{6, 0, -1})
	quiet := p
	quiet.Parts = slices.Clone(p.Parts)
	quiet.Parts[0].Cell = "X."
	var ref, live Mixer
	ref.Start(&quiet)
	live.Start(&p)
	var first [227]float32
	ref.Render(first[:])
	live.Render(first[:])
	live.Preview(1, false)
	live.Stop()
	live.Stop()
	got, want := make([]float32, 13000), make([]float32, 13000)
	ref.Render(want)
	for i := 0; i < len(got); i += 257 {
		live.Render(got[i:min(len(got), i+257)])
	}
	if live.Clock() != (Clock{}) || got[0] == 0 || !slices.Equal(got, want) {
		t.Fatal("Stop cut a ringing hit, started a preview or triggered another stroke", live.Clock(), got[0], want[0])
	}
	live.Render(got)
	if slices.ContainsFunc(got, func(v float32) bool { return v != 0 }) {
		t.Fatal("audio after the tail settled")
	}
}

func TestStopDuringSwap(t *testing.T) {
	p := testPlan(testPart(1, slices.Repeat([]float32{.5}, 10000)))
	for _, next := range []Plan{testPlan(), testPlan(testPart(1, []float32{.75}))} {
		for _, before := range []bool{false, true} {
			var m Mixer
			m.Start(&p)
			var buf [fadeFrames + 2]float32
			m.Render(buf[:23])
			if before {
				m.Stop()
			}
			m.Update(&next)
			m.Render(buf[:17])
			m.Stop()
			m.Render(buf[17:])
			for i, x := range buf {
				if want := .5 * float32(max(0, fadeFrames-i)) / fadeFrames; x != want {
					t.Fatalf("Stop before swap %t, %d tracks, frame %d got %v want %v", before, len(next.Parts), i, x, want)
				}
			}
		}
	}
}
