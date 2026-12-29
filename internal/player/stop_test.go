package player

import (
	"slices"
	"testing"
)

func TestRingAcrossTransport(t *testing.T) {
	for _, preview := range []bool{true, false} {
		for _, betweenBuffers := range []bool{false, true} {
			a := plan()
			a.Parts[0].Sound.Accent.Samples = []float32{.25, .375, .5, .5, .375, .25}
			var p Player
			var buf [8]float32
			if preview {
				p.Preview(a, 1, false)
			} else {
				p.Play(a)
			}
			p.Render(buf[:2])
			p.Stop()
			if !betweenBuffers {
				p.Render(buf[:1])
				if p.State().Playing || p.Requested() || p.TakePeak() != 0 || buf[0] != .5 {
					t.Fatal("Stop", preview, buf[0], p.State())
				}
			}
			p.Play(a)
			p.Render(buf[:])
			want := [8]float32{.75, .75, .75, .5, .375, .25}
			if betweenBuffers {
				want = [8]float32{.75, .875, .875, .75, .375, .25}
			}
			if !p.State().Playing || buf != want {
				t.Fatalf("preview %t, Stop and Play between buffers %t, got %v want %v", preview, betweenBuffers, buf, want)
			}
		}
	}
}

func TestEditAfterStop(t *testing.T) {
	a, b := plan(), plan()
	a.Parts[0].Sound.Accent.Samples = slices.Repeat([]float32{.5}, 20000)
	var p Player
	p.Play(a)
	var buf [257]float32
	p.Render(buf[:])
	p.Stop()
	p.Render(buf[:])
	if buf[0] != .5 || p.State().Playing {
		t.Fatal("Stop", buf[0])
	}
	p.Update(b)
	p.Render(buf[:])
	for i, x := range buf {
		if want := .5 * float32(max(0, 144-i)) / 144; x != want {
			t.Fatalf("replaced after Stop, frame %d got %v want %v", i, x, want)
		}
	}
	if n, expected := p.TransportReports(); expected || n != 2 {
		t.Fatal(n, expected)
	}
}
