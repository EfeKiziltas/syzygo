package audio

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func clicks(bar, count int) Click {
	return Click{On: true, CountBars: count, BeatsPerBar: bar, Gain: 1, Sounds: &[2]synth.Hit{
		{Samples: []float32{.25}}, {Samples: []float32{.1}},
	}}
}

func TestAllBarLengths(t *testing.T) {
	p := testPlan()
	p.BPM = 400
	frames := ticksPerBeat / p.BPM
	var m Mixer
	for bar := 1; bar <= 16; bar++ {
		p.Click = clicks(bar, 0)
		m.Start(&p)
		buf := make([]float32, (bar*2+1)*frames)
		m.Render(buf)
		for i, sample := range buf {
			var want float32
			switch {
			case i%(frames*bar) == 0:
				want = .25
			case i%frames == 0:
				want = .1 * music.Stroke.Gain()
			}
			if sample != want {
				t.Fatalf("bar %d frame %d got %v want %v", bar, i, sample, want)
			}
		}
	}
}

func TestCountInMasterClock(t *testing.T) {
	a, b := testPart(1, []float32{.125}), testPart(2, []float32{.5})
	b.OwnBPM = 221
	a.Cell = "."
	p := testPlan(a, b)
	p.Click = clicks(3, 2)
	const beat = ticksPerBeat / 100
	var m Mixer
	m.Start(&p)
	buf := make([]float32, beat*2)
	m.Render(buf[:beat/2])
	if buf[0] != .25 || m.Position().CountLeft != 6 || m.Position().Beat != .5 {
		t.Fatal(m.Position())
	}
	q := p
	q.BPM = 200
	q.Click.CountBars = 1
	q.Parts = slices.Clone(p.Parts)
	q.Parts[0].Cell = "X"
	m.Update(&q)
	m.Render(buf[:beat/4])
	m.Render(buf[:beat*2])
	m.Render(buf[:beat/2])
	if m.Position().Lanes != [music.MaxTracks]float64{} || m.Position().CountLeft != 1 {
		t.Fatal("heads moved during count", m.Position())
	}
	m.Render(buf[:1])
	if buf[0] != .625 || m.Position().CountLeft != 0 {
		t.Fatal("wrong first hit or extra click", buf[0], m.Position())
	}
	m.Stop()
	m.Start(&q)
	if m.Position().CountLeft != 3 {
		t.Fatal("new length did not apply on restart")
	}
	m.Render(buf[:beat/2+1])
	m.Stop()
	m.Start(&q)
	if m.Position().CountLeft != 3 {
		t.Fatal("cancelled count carried over")
	}
	m.Render(buf[:2])
	q2 := q
	q2.Click = Click{}
	m.Update(&q2)
	m.Render(buf[:1])
	if buf[0] != .625 || m.Position().CountLeft != 0 {
		t.Fatal("kit did not start on disabling the count")
	}
}

func TestChangeBarDuringCount(t *testing.T) {
	p := testPlan()
	p.Click = clicks(4, 1)
	p.Click.WhilePlaying = true
	var m Mixer
	m.Start(&p)
	const beat = ticksPerBeat / 100
	out := make([]float32, 4*beat+1)
	m.Render(out[:beat/2])
	q := p
	q.Click.BeatsPerBar = 3
	m.Update(&q)
	m.Render(out[beat/2:])
	// Count four beats as originally requested. Align the new accents
	// with the first downbeat, three beats after the second click.
	quiet := float32(.1) * music.Stroke.Gain()
	for i, want := range []float32{.25, .25, quiet, quiet, .25} {
		if got := out[i*beat]; got != want {
			t.Errorf("click %d was %v, want %v", i, got, want)
		}
	}
}

func TestJoinAtNextBeatAndChangeTone(t *testing.T) {
	p := testPlan()
	var m Mixer
	m.Start(&p)
	const beat = ticksPerBeat / 100
	buf := make([]float32, beat)
	m.Render(buf[:100])
	q := p
	q.Click = clicks(2, 1)
	q.Click.WhilePlaying = true
	m.Update(&q)
	m.Render(buf)
	if buf[beat-100] != .1*music.Stroke.Gain() || m.Position().CountLeft != 0 || slices.Max(buf[:beat-100]) != 0 {
		t.Fatal("wrong first click")
	}
	r := q
	r.Click = clicks(2, 2)
	r.Click.WhilePlaying = true
	r.Click.Sounds[0].Samples[0] = .6
	m.Update(&r)
	m.Render(buf)
	if slices.Max(buf[:beat-100]) != 0 || buf[beat-100] != .6 || m.Position().Beat < 2 {
		t.Fatal("tempo or click reset")
	}
}

func TestClickRingAndFade(t *testing.T) {
	p := testPlan()
	p.Click = clicks(1, 0)
	p.Click.Sounds[0].Samples = slices.Repeat([]float32{.5}, 2*fadeFrames)
	p.Master = NewStrip(.5, [3]int{})
	var m Mixer
	var buf [fadeFrames * 2]float32
	m.Start(&p)
	m.Render(buf[:2])
	q := p
	q.Click.Gain = .25
	m.Update(&q)
	m.Render(buf[:1])
	if buf[0] != .25 {
		t.Fatal("volume edit cut off ringing sound")
	}
	m.Stop()
	m.Render(buf[:])
	for i, x := range buf {
		var want float32
		if i < len(buf)-3 {
			want = .25
		}
		if x != want {
			t.Fatalf("ring after Stop at %d got %v want %v", i, x, want)
		}
	}
	m.Start(&q)
	m.Render(buf[:1])
	if buf[0] != .0625 {
		t.Fatal("wrong new gain")
	}
	q2 := q
	q2.Click = Click{}
	m.Update(&q2)
	m.Render(buf[:])
	for i, x := range buf {
		want := .0625 * float32(max(fadeFrames-i, 0)) / fadeFrames
		if x != want {
			t.Fatalf("click fade at %d got %v want %v", i, x, want)
		}
	}
	m.Start(&q)
	m.Preview(0, true)
	m.Stop()
	m.Render(buf[:])
	if slices.Max(buf[:]) != 0 {
		t.Fatal("unheard click escaped stop")
	}
}

func TestClickEditsAndRouting(t *testing.T) {
	part := testPart(1, []float32{.5})
	part.Cell = "."
	p := testPlan(part)
	p.Strips[0] = NewStrip(0, [3]int{-12, 11, 8})
	p.Click = clicks(1, 0)
	p.Master = NewStrip(.25, [3]int{4, 5, 0})
	reference := testPlan()
	reference.Click = p.Click
	reference.Master = p.Master
	var withTrack, alone Mixer
	withTrack.Start(&p)
	alone.Start(&reference)
	out, want := make([]float32, 28801), make([]float32, 28801)
	withTrack.Render(out[:1])
	alone.Render(want[:1])
	q, r := p, reference
	q.Click.Gain = .5
	r.Click.Gain = .5
	withTrack.Update(&q)
	alone.Update(&r)
	withTrack.Render(out[1:])
	alone.Render(want[1:])
	if !slices.Equal(out, want) || out[0] == 0 || out[0] == .25*.25 || out[28800] != out[0]/2 {
		t.Fatal("click did not follow only master and updated gain", out[0], out[28800])
	}
}
