package device

import (
	"math"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// Use one-second samples of silence. Muting or setting gain to zero
// would bypass the work of playing overlapping strokes and their EQ.
func playSilentEdits(t *testing.T, p *player.Player, wait func(string, func(player.State) bool) player.State) player.State {
	t.Helper()
	rate := p.Rate()
	plan := &audio.Plan{Rate: rate, BPM: 300, Master: audio.NewStripAt(.8, [3]int{6, -4, 8}, rate)}
	for i := range music.MaxTracks {
		hit := synth.Hit{Samples: make([]float32, rate)}
		part := audio.Part{
			ID: uint64(i + 1), Cell: "XxXxXxXx", Grid: music.Sixteenth, Audible: true,
			Sound: &synth.Sound{Accent: hit, Stroke: hit},
		}
		if i%2 == 0 {
			part.OwnBPM = 290
		}
		plan.Parts = append(plan.Parts, part)
		plan.Strips[i] = audio.NewStripAt(.9, [3]int{3, i - 8, -4}, rate)
	}
	p.Play(plan)
	s := wait("fill voices", func(s player.State) bool { return s.Playing && s.Position.Beat >= 1 })
	const edits = 4 * music.MaxTracks
	for i := range edits {
		lane := i % music.MaxTracks
		next := *plan
		next.Strips[lane] = next.Strips[lane].WithGain(float32(60+i%29) / 100)
		plan = &next
		p.Update(plan)
		before := s.Position.Beat
		s = wait("apply fader", func(s player.State) bool { return s.Plan == plan })
		if !s.Playing || s.Position.Beat <= before {
			t.Fatal("clock stalled during edit", i, before, s.Position)
		}
		for j, beat := range s.Position.Lanes {
			want := s.Position.Beat
			if j%2 == 0 {
				want *= 290.0 / 300
			}
			if math.Abs(beat-want) > 1e-9 {
				t.Fatal("lost track position", i, j, beat, want)
			}
		}
	}
	t.Logf("%d silent tracks, %d fader edits, %.3f beats", music.MaxTracks, edits, s.Position.Beat)
	return s
}

func TestSilentEdits(t *testing.T) {
	for _, rate := range []int{44100, 48000, 192000} {
		p := player.NewMeasured()
		if err := p.Configure(rate); err != nil {
			t.Fatal(err)
		}
		var out [frames * 2]float32
		wait := func(stage string, done func(player.State) bool) player.State {
			t.Helper()
			for range rate/frames + 1 {
				p.RenderChannels(out[:], 2)
				p.ReportOutput(frames, frames*2)
				if out != [frames * 2]float32{} {
					t.Fatal(stage, "non-silent output")
				}
				if s := p.State(); done(s) {
					return s
				}
			}
			t.Fatal(stage, "stalled")
			return player.State{}
		}
		playSilentEdits(t, p, wait)
		p.Stop()
		wait("stop", func(s player.State) bool { return !s.Playing && !s.Requested })
		if stats := p.Measurements(); stats.Buffers < 4*music.MaxTracks || stats.Signal {
			t.Fatal(stats)
		}
	}
}
