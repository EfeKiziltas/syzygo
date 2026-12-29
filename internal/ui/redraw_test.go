package ui

import (
	"image"
	"testing"
	"testing/synctest"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Give Gio time to consume layout and focus changes, then read the next
// wake-up just as the real window does. Leave the audio clock still.
func (w *testWindow) expectWake(t *testing.T, want time.Duration) {
	t.Helper()
	for range 3 {
		w.router.WakeupTime()
		w.frame()
	}
	at, scheduled := w.router.WakeupTime()
	if want == 0 {
		if scheduled {
			t.Errorf("idle redraw at %v", at)
		}
		return
	}
	if !scheduled || at.Sub(w.now) != want {
		t.Errorf("redraw in %v, scheduled %v, want %v", at.Sub(w.now), scheduled, want)
	}
}

func TestPlaybackRedraw(t *testing.T) {
	w := window(t, 1000, 736)
	s := w.session
	s.Attach(new(app.Library))
	w.folded = true
	w.expectWake(t, 0)
	w.menu("play")
	const frame = time.Second / 60
	w.expectWake(t, frame)
	w.now = w.now.Add(time.Second)
	w.expectWake(t, 250*time.Millisecond)
	// The audible position is the start of the first sixteenth. At
	// 100 BPM the next square is due in 150 ms, plus one report.
	p := s.Player
	buf := make([]float32, 240)
	p.Render(buf)
	p.ReportOutput(240, 240)
	w.expectWake(t, 155*time.Millisecond)
	w.folded = false
	w.expectWake(t, frame) // moving overview cursor
	w.size = image.Pt(820, 480)
	w.expectWake(t, 155*time.Millisecond) // cursor below the window
	w.size = image.Pt(1200, 820)
	w.folded = true
	w.expectWake(t, frame) // master meter
	w.size = image.Pt(1000, 736)
	w.expectWake(t, 155*time.Millisecond)
	// The new tempo has not yet reached the renderer. It can arrive
	// before the next sixteenth.
	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 200 })
	w.expectWake(t, frame)
	p.Render(buf)
	// The first 5 ms at 100 BPM covered 2.5 ms at the new 200 BPM.
	// The remaining 72.5 ms plus the next report give 77.5 ms.
	w.expectWake(t, 77500*time.Microsecond)
	if !s.Editor.Move(1, 2) {
		t.Fatal("move refused")
	}
	w.expectWake(t, frame)
	if w.state.Plan.Parts[0].ID != 1 {
		t.Fatal("showed new order before the report")
	}
	p.Render(buf)
	w.expectWake(t, 72500*time.Microsecond)
	if w.state.Plan.Parts[2].ID != 1 {
		t.Fatal("missed the new order")
	}
	w.menu("play")
	w.expectWake(t, frame)
	p.Render(buf)
	w.expectWake(t, 0)
}

func TestQueuedRejoinRedraw(t *testing.T) {
	w := window(t, 1000, 736)
	s := w.session
	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 200 })
	s.Attach(new(app.Library))
	w.folded = true
	w.menu("play")
	p := s.Player
	p.Render(make([]float32, 44160))
	p.ReportOutput(256, 600)
	w.frame()
	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 0 })
	w.frame()
	var buf [256]float32
	p.PrepareChannels(buf[:], 1).Submit(600)
	w.expectWake(t, frameInterval)
	if pos := w.state.Position; pos.Lanes[0] != 2*pos.Beat {
		t.Fatal("ride rejoined before its sound", pos)
	}
	for range 2 {
		p.PrepareChannels(buf[:], 1).Submit(600)
	}
	w.frame()
	if pos := w.state.Position; pos.Lanes[0] != pos.Beat || nextMove(w.state) <= frameInterval {
		t.Fatal("expected the master clock and normal redraws", pos)
	}
}

// Follow the router's own deadlines with the real mixer and starter.
// The folded view has no continuous cursor or meter. No extra input,
// animation or clock drives the window during these six seconds.
func TestFoldedPlaybackFrames(t *testing.T) {
	w := window(t, 1000, 736)
	w.folded = true
	s := w.session
	s.Attach(new(app.Library))
	w.EnableAccess(true)
	w.menu("play")
	p := s.Player
	var buffer [256]float32
	p.Render(buffer[:])
	p.ReportOutput(len(buffer), 576)
	w.expectWake(t, 150*time.Millisecond+p.Timing().Buffer())
	start := w.now
	at := start
	sent, frames, step := 0, 0, -1
	for at.Sub(start) < 6*time.Second {
		n := int(at.Sub(start)*time.Duration(p.Rate())/time.Second) / len(buffer)
		for sent < n {
			p.Render(buffer[:])
			sent++
		}
		w.now = at.Add(-time.Second / 60)
		w.frame()
		frames++
		now := music.Sixteenth.StepAt(w.state.Position.Lanes[0])
		if now > step+1 || now < step {
			t.Fatalf("skipped a step from %d to %d", step, now)
		}
		step = now
		var ok bool
		at, ok = w.router.WakeupTime()
		if !ok || !at.After(w.now) {
			t.Fatalf("lost or unbounded wake-up at %v", w.now)
		}
	}
	t.Logf("%d Gio frames for %d playhead moves", frames, step)
	if step != 39 || frames > step+2 {
		t.Fatal("missed moves or redundant work")
	}
}

func TestLabPlayheadRedraw(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := labWindow(t)
		w.menu("play")
		synctest.Wait()
		w.frame()
		p := w.session.Player
		p.Render(make([]float32, 240))
		p.ReportOutput(240, 240)
		w.expectWake(t, 155*time.Millisecond)
		w.menu("play")
		p.Render(make([]float32, 240))
		w.expectWake(t, 0)
	})
}

func TestOneFramePerStep(t *testing.T) {
	grid := music.Sixteenth
	for _, clock := range []player.Timing{
		{Frames: 256, Rate: 48000}, {Frames: 512, Rate: 44100}, {Frames: 1024, Rate: 48000},
	} {
		p := &audio.Plan{Rate: clock.Rate, BPM: 100, Parts: []audio.Part{{Grid: grid}}}
		for _, delay := range []int{0, 12300, 50000} {
			queued := (delay*clock.Rate + 500000) / 1000000
			var now time.Duration
			frames, step := 0, 0
			for now < 30*time.Second {
				// Last published clock on an output with this period.
				n := int(now/clock.Buffer()) * clock.Frames
				c := audio.Clock{Ticks: uint64(n * p.BPM)}
				c.Lanes[0] = c.Ticks
				pos := c.Position(p, queued)
				shown := grid.StepAt(pos.Lanes[0])
				if shown < step || shown > step+1 {
					t.Fatalf("%+v, %d µs: jumped from %d to %d", clock, delay, step, shown)
				}
				step = shown
				frames++
				now += nextMove(player.State{Plan: p, Position: pos, Timing: clock})
			}
			t.Logf("%d Hz, %d frames, %d µs: %d redraws for %d moves", clock.Rate, clock.Frames, delay, frames, step)
			if step < 190 || frames > step+2 {
				t.Fatal("missed steps or redundant frames")
			}
		}
	}
}

func TestPlaybackWaitBounds(t *testing.T) {
	s := player.State{Plan: &audio.Plan{BPM: 100}}
	if nextMove(s) != maximumWait {
		t.Fatal("waited more than a quarter of a second")
	}
	s.Position.Beat = .9999
	if nextMove(s) != frameInterval {
		t.Fatal("asked for another frame too soon")
	}
}
