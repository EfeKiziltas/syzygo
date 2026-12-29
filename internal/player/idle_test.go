package player

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
)

// The first Listen or Play can arrive partway through a fader or EQ
// change, including before the first Play and after the last tail died.
func TestEditsInSilence(t *testing.T) {
	a := plan()
	a.Parts[0].Sound.Accent.Samples = slices.Repeat([]float32{.25, -.25}, 128)
	b := *a
	b.Strips[0] = audio.NewStrip(.25, [3]int{7, -4, 9})
	b.Master = audio.NewStrip(.75, [3]int{-6, 5, -2})
	for _, gap := range []int{0, 48, 239, 240, 512} {
		var want [256]float32
		var m audio.Mixer
		m.Start(a)
		m.Update(&b)
		var silence [512]float32
		m.RenderPreviews(silence[:gap])
		m.Preview(1, false)
		m.RenderPreviews(want[:])
		if gap == 0 && want[0] < .24 || gap >= 240 && want[0] > .1 {
			t.Fatalf("unexpected reference at frame %d: %g", gap, want[0])
		}
		for _, stopped := range []bool{false, true} {
			for _, play := range []bool{false, true} {
				var p Player
				p.Update(a)
				if stopped {
					p.Play(a)
					p.Render(silence[:])
					p.Stop()
				}
				for range 32 {
					p.Render(silence[:])
				}
				p.Update(&b)
				p.Render(silence[:gap])
				if silence != [512]float32{} || p.State().Playing || p.TakePeak() != 0 {
					t.Fatal("idle edit started playback")
				}
				if play {
					p.Play(&b)
				} else {
					p.Preview(&b, 1, false)
				}
				var got [256]float32
				p.Render(got[:])
				if got != want {
					t.Errorf("gap=%d stopped=%t play=%t: first samples %v, want %v", gap, stopped, play, got[:3], want[:3])
				}
			}
		}
	}
}
