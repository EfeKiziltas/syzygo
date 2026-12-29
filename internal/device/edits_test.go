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

// Use a steady track to tell which tempo should be reaching the output.
// While the change is queued both clocks agree. From the first new frame
// onwards the master advances half as fast as the track.
func playSilentTempo(t *testing.T, p *player.Player, wait func(string, func(player.State) bool) player.State) (player.State, int) {
	t.Helper()
	start := &audio.Plan{
		Rate: p.Rate(), BPM: 300, Master: audio.NewStripAt(1, [3]int{}, p.Rate()),
		Parts: []audio.Part{{ID: 1, Cell: ".", Grid: music.Sixteenth, OwnBPM: 300}},
	}
	p.Play(start)
	wait("steady clock", func(s player.State) bool { return s.Plan == start && s.Position.Beat >= 1 })
	slow := *start
	slow.BPM = 150
	p.Update(&slow)
	var queued, readings int
	s := wait("slower clock", func(s player.State) bool {
		if s.Plan != &slow {
			return false
		}
		// If L is the elapsed track time and B the master time,
		// B = switch + (L-switch)/2 after the change.
		change := 2*s.Position.Beat - s.Position.Lanes[0]
		heard := p.AudibleState().Position
		track := heard.Lanes[0]
		want := min(track, (track+change)/2)
		if math.Abs(heard.Beat-want) > 1e-9 {
			t.Fatalf("master %.9f, want %.9f at track beat %.9f, tempo changed at %.9f", heard.Beat, want, track, change)
		}
		readings++
		if track < change-1e-9 {
			queued++
		}
		return s.Position.Lanes[0] >= change+.5
	})
	t.Logf("300 to 150 BPM, %d of %d readings before the new tempo reached the output", queued, readings)
	return s, queued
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
		if _, queued := playSilentTempo(t, p, wait); queued == 0 {
			t.Fatal("missed the buffer at the old tempo")
		}
		p.Stop()
		wait("stop", func(s player.State) bool { return !s.Playing && !s.Requested })
		if stats := p.Measurements(); stats.Buffers < 4*music.MaxTracks || stats.Signal {
			t.Fatal(stats)
		}
	}
}
