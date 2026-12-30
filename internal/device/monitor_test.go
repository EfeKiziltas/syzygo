package device

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

type testStream struct {
	failed atomic.Bool
	closes int
}

func (d *testStream) Err() error {
	if d.failed.Load() {
		return errors.New("device unplugged")
	}
	return nil
}
func (d *testStream) Close() { d.closes++ }

type slowCheck struct {
	testStream
	calls int
}

func (s *slowCheck) Err() error {
	s.calls++
	time.Sleep(25 * time.Millisecond)
	return s.testStream.Err()
}

func TestWatchDuringSlowCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := new(slowCheck)
		p := new(player.Player)
		stop := make(chan struct{})
		done := make(chan error, 1)
		go func() { done <- Watch(s, p, stop, nil) }()
		synctest.Wait()
		p.ReportOutput(256, 512)
		time.Sleep(time.Second + time.Millisecond)
		synctest.Wait()
		if s.calls != 8 {
			t.Fatal("expected one check every 125 ms", s.calls)
		}
		// Stop during check eight. The caller can close the device
		// only when the last query has finished.
		close(stop)
		start := time.Now()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if waited := time.Since(start); waited != 24*time.Millisecond || s.closes != 0 {
			t.Fatal("wrong time or owner for Close", waited, s.closes)
		}
		s.Close()
	})
}

func TestMonitor(t *testing.T) {
	wake := make(chan struct{}, 1)
	a, b := new(testStream), new(testStream)
	attempt := 0
	m := NewMonitor(func(p *player.Player) (Stream, error) {
		attempt++
		switch attempt {
		case 1:
			return nil, errors.New("output unavailable")
		case 2:
			return a, nil
		default:
			return b, nil
		}
	}, func() { wake <- struct{}{} })
	now := time.Unix(100, 0)
	wait := func() Connection {
		t.Helper()
		select {
		case <-wake:
		case <-time.After(4 * time.Second):
			t.Fatal("monitor asleep")
		}
		c, _ := m.Poll(now, false)
		return c
	}
	if c, next := m.Poll(now, false); c.Player != nil || !next.IsZero() {
		t.Fatal("first attempt")
	}
	if c := wait(); c.Err == nil || c.Player != nil {
		t.Fatal("lost startup error")
	}
	if _, next := m.Poll(now.Add(999*time.Millisecond), false); !next.Equal(now.Add(time.Second)) || attempt != 1 {
		t.Fatal("early retry")
	}
	now = now.Add(time.Second)
	m.Poll(now, false)
	c := wait()
	if c.Player == nil || c.Player.State().Requested || c.Err != nil {
		t.Fatal("output did not start silent")
	}
	c.Player.Play(&audio.Plan{Rate: audio.Rate, BPM: 121})
	if _, next := m.Poll(now, false); !next.IsZero() {
		t.Fatal("idle device triggered a repaint")
	}
	a.failed.Store(true)
	if status := wait(); status.Err == nil || status.Player != nil {
		t.Fatal("loss not reported")
	}
	other := wait()
	if a.closes != 1 || other.Player == nil || other.Player == c.Player || other.Player.State().Requested {
		t.Fatal("obsolete device not retired or playback resumed")
	}
	m.Close()
	m.Close()
	if b.closes != 1 || attempt != 3 {
		t.Fatal("wrong number of attempts", attempt, b.closes)
	}
}

func TestCloseDuringOpen(t *testing.T) {
	d := new(testStream)
	gate := make(chan struct{})
	m := NewMonitor(func(*player.Player) (Stream, error) { <-gate; return d, nil }, func() {})
	now := time.Now()
	for range 20 {
		m.Poll(now, true)
	}
	close(gate)
	m.Close()
	if d.closes != 1 {
		t.Fatal("leaked or repeated open")
	}
}

func TestLossBeforeFirstFrame(t *testing.T) {
	for _, stage := range []string{"during opening", "waiting for window"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old, replacement := new(testStream), new(testStream)
				var first *player.Player
				m := NewMonitor(func(p *player.Player) (Stream, error) {
					if first == nil {
						first = p
						old.failed.Store(stage == "during opening")
						return old, nil
					}
					return replacement, nil
				}, func() {})
				defer m.Close()
				m.Poll(time.Now(), false)
				synctest.Wait()
				if stage == "waiting for window" {
					old.failed.Store(true)
					time.Sleep(2 * checkInterval)
					synctest.Wait()
				}
				if old.closes != 1 {
					t.Fatal("waiting for a window frame to release the lost stream")
				}
				c, retry := m.Poll(time.Now(), false)
				if c.Player != nil || c.Err == nil {
					t.Fatal("offered a failed player for autoplay", c)
				}
				if stage == "during opening" {
					if !retry.Equal(time.Now().Add(time.Second)) {
						t.Fatal("missing delay after failed opening", retry)
					}
					time.Sleep(time.Second)
					m.Poll(time.Now(), false)
				}
				synctest.Wait()
				c, _ = m.Poll(time.Now(), false)
				if c.Player == nil || c.Player == first || c.Player.Requested() || c.Err != nil {
					t.Fatal("expected a fresh silent player", c)
				}
			})
		})
	}
}

type slowStream struct {
	testStream
	release chan struct{}
}

func (s *slowStream) Close() {
	s.closes++
	<-s.release
}

func TestLossBetweenWindowFrames(t *testing.T) {
	for _, stage := range []string{"resume", "quit whilst hidden", "quit during release", "quit after reopening"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				old := &slowStream{release: make(chan struct{})}
				next := new(testStream)
				opens, wakes := 0, 0
				m := NewMonitor(func(*player.Player) (Stream, error) {
					opens++
					if opens == 1 {
						return old, nil
					}
					return next, nil
				}, func() { wakes++ })
				m.Poll(time.Now(), false)
				synctest.Wait()
				first, _ := m.Poll(time.Now(), false)
				synctest.Wait()
				old.failed.Store(true)
				// No more frames whilst minimised. Closing the old output
				// must start even though the window cannot collect the error.
				time.Sleep(2 * checkInterval)
				synctest.Wait()
				if wakes != 2 || old.closes != 1 {
					t.Error("waiting for a window frame", wakes, old.closes)
				}
				if stage != "quit whilst hidden" {
					if c, _ := m.Poll(time.Now(), false); c.Err == nil {
						t.Error("no failure reported during release")
					}
				}
				quit := stage == "quit whilst hidden" || stage == "quit during release"
				done := make(chan struct{})
				if quit {
					go func() {
						m.Close()
						close(done)
					}()
				}
				synctest.Wait()
				select {
				case <-done:
					t.Error("Quit finished with an open device")
				default:
				}
				if opens != 1 {
					t.Error("overlapping streams")
				}
				close(old.release)
				synctest.Wait()
				if quit {
					<-done
					if opens != 1 || next.closes != 0 {
						t.Error("opened a replacement after Quit")
					}
					return
				}
				if stage == "resume" {
					c, _ := m.Poll(time.Now(), false)
					if c.Player == nil || c.Player == first.Player || c.Player.Requested() {
						t.Error("expected a fresh silent player")
					}
				}
				m.Close()
				if opens != 2 || next.closes != 1 || old.closes != 1 {
					t.Error("wrong number of opens or closes", opens, old.closes, next.closes)
				}
			})
		})
	}
}

func TestFirstLatencyWakesIdleWindowOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var wakes atomic.Int32
		m := NewMonitor(func(*player.Player) (Stream, error) { return new(testStream), nil }, func() { wakes.Add(1) })
		defer m.Close()
		m.Poll(time.Now(), false)
		synctest.Wait()
		c, _ := m.Poll(time.Now(), false)
		if c.Player == nil {
			t.Fatal("no output")
		}
		c.Player.ReportOutput(256, -1)
		time.Sleep(time.Second)
		synctest.Wait()
		if wakes.Load() != 1 {
			t.Fatal("invented a measurement")
		}
		c.Player.ReportOutput(256, 512)
		time.Sleep(2 * checkInterval)
		synctest.Wait()
		if wakes.Load() != 2 {
			t.Fatal("first delay never reached the window")
		}
		for i := range 10 {
			c.Player.ReportOutput(256, 500+i)
			time.Sleep(2 * checkInterval)
		}
		synctest.Wait()
		if wakes.Load() != 2 {
			t.Fatal("idle output keeps repainting")
		}
	})
}

func TestMissingPreview(t *testing.T) {
	for _, stage := range []string{"Listen", "test click", "waiting for queue"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := NewMonitor(func(*player.Player) (Stream, error) { return new(testStream), nil }, func() {})
				defer m.Close()
				poll := func() Connection {
					synctest.Wait()
					c, _ := m.Poll(time.Now(), false)
					return c
				}
				poll()
				p := poll().Player
				synctest.Wait()
				hit := synth.Hit{Samples: []float32{.25}}
				strip := audio.NewStrip(1, [3]int{})
				plan := &audio.Plan{
					Rate: audio.Rate, BPM: 100, Master: strip,
					Click: audio.Click{On: true, BeatsPerBar: 4, Sounds: &[2]synth.Hit{hit, hit}},
					Parts: []audio.Part{{
						ID: 1, Cell: "X", Grid: music.Sixteenth, Audible: true, Sound: &synth.Sound{Accent: hit},
					}},
				}
				plan.Strips[0] = strip
				var out [256]float32
				p.Preview(plan, 1, true)
				p.CancelPreviews(1, true)
				time.Sleep(3 * time.Second)
				// A new preview can be pending at every poll. Keep watching
				// the output as long as it delivers the previous ones.
				for range 12 {
					p.Preview(plan, 1, false)
					time.Sleep(250 * time.Millisecond)
					p.Render(out[:])
				}
				time.Sleep(3 * time.Second)
				if c := poll(); c != (Connection{}) || p.State().Playing || out[0] != .25 {
					t.Fatal("cancelled or delivered preview caused a loss", c)
				}
				if stage == "test click" {
					p.Preview(plan, 0, true)
				} else {
					p.Preview(plan, 1, false)
				}
				if stage == "waiting for queue" {
					p.PrepareChannels(out[:], 1)
				}
				time.Sleep(2 * time.Second)
				if c := poll(); c.Err == nil {
					t.Fatal("no warning after a stalled preview")
				}
				if next := poll().Player; next == nil || next == p || next.Requested() {
					t.Fatal("expected a fresh silent stream")
				} else {
					next.Render(out[:])
					if out != [256]float32{} {
						t.Fatal("preview leaked into replacement stream")
					}
				}
			})
		})
	}
}

func TestMissingOutputCallbacks(t *testing.T) {
	for _, stage := range []string{"before first report", "playing", "stopping", "large period"} {
		t.Run(stage, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// The driver keeps claiming it is running. Nothing after
				// the last Render will advance the transport.
				var streams []*testStream
				var wakes atomic.Int32
				m := NewMonitor(func(*player.Player) (Stream, error) {
					d := new(testStream)
					streams = append(streams, d)
					return d, nil
				}, func() { wakes.Add(1) })
				defer m.Close()
				poll := func() Connection {
					synctest.Wait()
					c, _ := m.Poll(time.Now(), false)
					return c
				}
				poll()
				p := poll().Player
				if p == nil {
					t.Fatal("output did not open")
				}
				synctest.Wait()
				time.Sleep(time.Minute)
				plan := &audio.Plan{Rate: audio.Rate, BPM: 100}
				p.Play(plan)
				p.Stop()
				time.Sleep(3 * time.Second)
				p.Play(plan)
				if stage != "before first report" {
					// Even an underrun isn't fatal if rendering continues.
					p.Underrun()
					var buf [256]float32
					for range 10 {
						p.Render(buf[:])
						p.ReportOutput(len(buf), -1)
						time.Sleep(250 * time.Millisecond)
					}
				}
				switch stage {
				case "stopping":
					p.Stop()
				case "large period":
					p.ReportOutput(p.Rate()/2, -1)
					time.Sleep(1500 * time.Millisecond)
				}
				time.Sleep(500 * time.Millisecond)
				if c := poll(); c.Err != nil || c.Player != nil || wakes.Load() != 1 {
					t.Fatal("idle output or temporary gap treated as loss", c, wakes.Load())
				}
				time.Sleep(time.Second)
				if c := poll(); c.Err == nil || c.Player != nil {
					t.Fatal("silent stream did not report loss", c)
				}
				replacement := poll()
				if replacement.Player == nil || replacement.Player == p || replacement.Player.Requested() || len(streams) != 2 || streams[0].closes != 1 || wakes.Load() != 3 {
					t.Fatal("replacement must be fresh and silent", replacement, wakes.Load())
				}
			})
		})
	}
}
