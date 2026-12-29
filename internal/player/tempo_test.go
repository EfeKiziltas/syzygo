package player

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// Keep the exact position at the output end of the queue, then change
// both tempos. Only the new buffer should use the new speeds.
func TestQueuedTempoEdit(t *testing.T) {
	for _, rate := range synth.ReferenceRates() {
		a := plan()
		a.Rate = rate
		own := a.Parts[0]
		own.ID, own.OwnBPM = 8, 40
		a.Parts = append(a.Parts, own)
		var p Player
		if err := p.Configure(rate); err != nil {
			t.Fatal(err)
		}
		p.Play(a)
		const frames = 256
		delay := rate / 80
		buf := make([]float32, rate*3)
		p.Render(buf)
		earlier := p.State().Position
		p.PrepareChannels(buf[:delay-frames], 1).Submit(delay)
		b := *a
		b.BPM = 260
		b.Parts = slices.Clone(a.Parts)
		b.Parts[1].OwnBPM = 260
		p.Update(&b)
		p.PrepareChannels(buf[:frames], 1).Submit(delay)
		got := p.AudibleState()
		if got.Position != earlier || !got.ClockPending || got.Plan != &b || p.Awaiting(got) || p.State().Position.Beat <= earlier.Beat {
			t.Errorf("%d Hz: %d queued frames, got %+v, want %+v", rate, delay, got.Position, earlier)
		}
	}
}

func TestQueuedTempoHistory(t *testing.T) {
	a := plan()
	own := a.Parts[0]
	own.ID, own.OwnBPM = 8, 181
	a.Parts = append(a.Parts, own)
	a.Click = audio.Click{On: true, CountBars: 1, BeatsPerBar: 2, Sounds: &[2]synth.Hit{}}
	var p Player
	p.Play(a)
	var buf [256]float32
	var history []audio.Position
	// Change tempo for each buffer from the count-in into the groove.
	// Reverse the row order to check that the clocks follow their track.
	for i := range 325 {
		b := *a
		b.BPM = 100 + i%126
		b.Parts = slices.Clone(a.Parts)
		if i%2 != 0 {
			slices.Reverse(b.Parts)
		}
		p.Update(&b)
		p.Render(buf[:])
		now := p.State().Position
		if i%2 != 0 {
			now.Lanes[0], now.Lanes[1] = now.Lanes[1], now.Lanes[0]
		}
		history = append(history, now)
		for lag := 1; lag <= min(i, 15); lag++ {
			p.ReportOutput(len(buf), lag*len(buf))
			got := p.AudibleState().Position
			want := history[i-lag]
			if i%2 != 0 {
				want.Lanes[0], want.Lanes[1] = want.Lanes[1], want.Lanes[0]
			}
			if got != want {
				t.Fatalf("buffer %d lag %d: %+v, want %+v", i, lag, got, want)
			}
		}
	}
	if history[len(history)-1].Lanes[0] == 0 {
		t.Fatal("did not reach the groove")
	}
	p.Play(a)
	p.Render(buf[:1])
	if heard := p.AudibleState(); heard.ClockPending || heard.Position != (audio.Position{CountLeft: 2}) {
		t.Fatal("previous tempo reached the restart", heard)
	}
}

func TestQueuedTempoAllocations(t *testing.T) {
	a := plan()
	for i := 1; i < music.MaxTracks; i++ {
		part := a.Parts[0]
		part.ID += uint64(i)
		a.Parts = append(a.Parts, part)
	}
	b := *a
	b.BPM = 260
	b.Parts = slices.Clone(a.Parts)
	slices.Reverse(b.Parts)
	// Prepare both requests outside the callback.
	var p Player
	p.Play(a)
	first := p.desired.Load()
	second := first.withPlan(&b)
	var out [512]float32
	if n := testing.AllocsPerRun(100, func() {
		p.desired.Store(first)
		p.PrepareChannels(out[:], 2).Submit(600)
		p.desired.Store(second)
		p.PrepareChannels(out[:], 2).Submit(600)
		_ = p.AudibleState()
	}); n != 0 {
		t.Fatal("allocations on tempo changes", n)
	}
	if !p.AudibleState().ClockPending {
		t.Fatal("did not read a queued change")
	}
}
