package audio

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// A short synthetic contact makes the choice of variant visible directly
// in the output, independently of any changes to the kit.
func marked(id uint64) Part {
	h := synth.Hit{Samples: []float32{.1, .2, .3, .2}, Attacks: [2][]float32{{.2, .2}, {.3, .2}}}
	p := testPart(id, nil)
	p.Sound = &synth.Sound{Ghost: h, Stroke: h, Accent: h}
	return p
}

func TestStrengthsAndContacts(t *testing.T) {
	p := marked(1)
	p.Cell = "g.xX"
	a := testPlan(p)
	var m Mixer
	m.Start(&a)
	block := make([]float32, Rate*60/100/4)
	for i, first := range []float32{.1, .2, .3, .1} {
		for j, gain := range []float32{.2, 0, .55, 1} {
			m.Render(block[:1])
			m.Render(block[1:3])
			m.Render(block[3:])
			want := []float32{first * gain, .2 * gain, .3 * gain, .2 * gain}
			if !slices.Equal(block[:4], want) || slices.Max(block[4:]) != 0 || m.voices.live != 0 {
				t.Fatalf("cycle %d, step %d: %v, want %v", i, j, block[:4], want)
			}
		}
	}
}

func TestContactAfterMoveAndListen(t *testing.T) {
	a := marked(1)
	b := marked(2)
	b.Cell = ".X"
	p := testPlan(a, b)
	var m Mixer
	m.Start(&p)
	buf := make([]float32, Rate*60/100/4)
	m.Render(buf)
	q := testPlan(b, a)
	q.BPM = 200
	m.Update(&q)
	m.Render(buf[:4])
	if buf[0] != float32(.2)+float32(.1) {
		t.Fatalf("attack rotation followed the row, got %v", buf[:4])
	}
	m.Preview(2, false)
	m.Render(buf[4 : len(buf)/2])
	if buf[4] != .1 {
		t.Fatal("Listen used a later contact", buf[4])
	}
	m.Render(buf[:4])
	if buf[0] != .3 {
		t.Fatal("Listen advanced the next scheduled contact", buf[0])
	}
	m.Start(&q)
	m.Render(buf[:4])
	if buf[0] != .1 {
		t.Fatal("fresh Play inherited a previous contact", buf[0])
	}
}

func TestListenOnWrittenHit(t *testing.T) {
	for _, step := range []music.Step{music.Accent, music.Stroke, music.Ghost} {
		row := marked(1)
		row.Cell = music.Cell(step)
		p := testPlan(row)
		var m Mixer
		m.Start(&p)
		block := make([]float32, Rate*60/100/4)
		m.Render(block)
		m.Preview(1, false)
		m.Render(block)
		// Listen adds the first accent. Only the written stroke advances
		// the rotation, even when both hits use the same strength.
		if want := .1 + float32(.2)*step.Gain(); block[0] != want {
			t.Errorf("Listen on %c gave %g, want %g", step, block[0], want)
		}
		m.Render(block[:1])
		if want := float32(.3) * step.Gain(); block[0] != want {
			t.Errorf("next %c gave %g, want %g", step, block[0], want)
		}
	}
}

func TestContactAndFadeSplits(t *testing.T) {
	part := marked(1)
	h := part.Sound.Hit(music.Accent)
	h.Samples = slices.Repeat([]float32{.12, .15, .13, .22}, 400)
	h.Attacks[0] = slices.Repeat([]float32{.23, .14, .07}, 320)
	p := testPlan(part)
	q := testPlan(marked(1))
	render := func(block int) []float32 {
		var m Mixer
		m.Start(&p)
		n := Rate * 60 / 100 / 4
		buf := make([]float32, n+964+fadeFrames)
		for start := 0; start < len(buf); {
			end := min(start+block, len(buf))
			if start < n+964 {
				end = min(end, n+964)
			} else if start == n+964 {
				m.Update(&q)
			}
			m.Render(buf[start:end])
			start = end
		}
		return buf[n:]
	}
	whole := render(8192)
	if whole[959] != .07 || whole[960] != .12 || whole[965] == 0 || whole[len(whole)-1] >= whole[965] {
		t.Fatal("did not cross attack, shared tail and fade")
	}
	for _, block := range []int{1, 2, 7, 127, 255, 383, 953} {
		if !slices.Equal(render(block), whole) {
			t.Errorf("block size %d changed the result", block)
		}
	}
}
