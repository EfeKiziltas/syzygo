package app

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Occupy the real preparation slot. Count disk work even when its result
// is superseded. No audio callback or sleep is needed to advance the test.
type blockedRead struct {
	release func()
	wake    chan struct{}
	reads   atomic.Int32
}

func blockRead(t testing.TB, s *Session) *blockedRead {
	t.Helper()
	gate := make(chan struct{})
	b := &blockedRead{release: sync.OnceFunc(func() { close(gate) }), wake: make(chan struct{}, 10)}
	t.Cleanup(b.release)
	s.OnSamples(func() { b.wake <- struct{}{} })
	s.samples.cache.read = func(path string, limit int64) ([]byte, error) {
		b.reads.Add(1)
		<-gate
		return storage.ReadRegular(path, limit)
	}
	return b
}

func (b *blockedRead) wait(t testing.TB) {
	t.Helper()
	select {
	case <-b.wake:
	case <-time.After(5 * time.Second):
		t.Fatal("no reply from the preparation worker")
	}
}

func TestPlayRetry(t *testing.T) {
	s := newSession(t)
	s.Attach(NewLibrary(audio.Rate))
	path := filepath.Join(t.TempDir(), "hit.wav")
	writeRecording(t, path, 192)
	s.Editor.Change(func(p *document.Pattern) {
		p.Tracks = p.Tracks[3:]
		p.Tracks[0].File = path
	})
	b := blockRead(t, s)
	now := time.Unix(1, 0)
	s.WantPlay = true
	if retry := s.FlushAt(now); retry != now {
		t.Fatal("first refusal should request the next frame", retry)
	}
	first := now.Add(50 * time.Millisecond)
	second := first.Add(50 * time.Millisecond)
	for _, tick := range []struct{ at, next time.Time }{
		{now, first}, {now, first}, {first.Add(-1), first},
		{first, second}, {first, second},
	} {
		if next := s.FlushAt(tick.at); next != tick.next || s.Player.Requested() || s.plan != nil {
			t.Fatal("retry changed or Play accepted prematurely", next)
		}
	}
	b.release()
	b.wait(t)
	setTempo(s, 217)
	if next := s.FlushAt(second.Add(-1)); next != second || s.Player.Requested() {
		t.Fatal("retried ahead of deadline")
	}
	if next := s.FlushAt(second); !next.IsZero() || !s.Player.Requested() || s.Player.State().Playing {
		t.Fatal("missed acceptance or claimed a buffer too early", next)
	}
	if n := testing.AllocsPerRun(1000, func() { s.FlushAt(second) }); n != 0 {
		t.Fatal("resubmitted Play before first buffer", n)
	}
	var out [256]float32
	s.Player.Render(out[:])
	got := s.Player.State()
	if !got.Playing || got.Plan.BPM != 217 || out[0] != .25 || b.reads.Load() != 1 {
		t.Fatal("wrong first hit or repeated read", got, out[0], b.reads.Load())
	}
}

func TestSupersededArrangement(t *testing.T) {
	s := newSession(t)
	s.Attach(NewLibrary(audio.Rate))
	s.WantPlay = true
	s.Practice.Enabled = true
	s.Practice.CountBars = 0
	s.Flush()
	var buf [256]float32
	s.Player.Render(buf[:])
	before := s.Player.State()
	b := blockRead(t, s)
	missing := filepath.Join(t.TempDir(), "obsolete.wav")
	s.Editor.EditTrack(1, func(r *document.Track) { r.File = missing })
	s.Flush()
	s.Editor.EditTrack(3, func(r *document.Track) {
		r.EQ = [3]int{4, 7, -3}
		r.Volume = 37
		r.Select(s.Kit[instrument.Snare][2])
	})
	s.Editor.Remove(1)
	s.Editor.Move(3, 0)
	s.Editor.Change(func(p *document.Pattern) {
		p.Master.Volume = 75
		p.BPM = 180
	})
	s.Practice.BeatsPerBar = 7
	s.Flush()
	if n := testing.AllocsPerRun(1000, s.Flush); n != 0 {
		t.Fatal("repeated work while busy", n)
	}
	s.Player.Render(buf[:])
	during := s.Player.State()
	if s.plan != before.Plan || during.Plan != before.Plan || during.Position.Beat <= before.Position.Beat {
		t.Fatal("partial settings or interruption while the new arrangement was unavailable")
	}
	b.release()
	for s.Loading() {
		b.wait(t)
		s.Flush()
	}
	s.Player.Render(buf[:])
	got := s.Player.State()
	p := s.Editor.Pattern()
	want := p.Tracks[0]
	q := got.Plan
	if !got.Playing || got.Position.Beat <= during.Position.Beat || q == before.Plan ||
		len(q.Parts) != 3 || q.Parts[0].ID != 3 || q.Parts[0].Sound != s.library.sound(want.Sound) ||
		q.Parts[1].Sound != before.Plan.Parts[1].Sound || q.Parts[2].Sound != before.Plan.Parts[3].Sound ||
		q.Master != audio.NewStrip(p.Master.Gain(), p.Master.EQ) || q.Strips[0] != audio.NewStrip(want.Gain(), want.EQ) ||
		q.Strips[3] != (audio.Strip{}) || q.BPM != 180 || q.Click.BeatsPerBar != 7 || q.Click.Sounds != before.Plan.Click.Sounds {
		t.Fatal("incomplete or obsolete update", got)
	}
	if msg, _ := s.SampleNotice(); msg != "" || b.reads.Load() != 1 || len(s.samples.cache.entries) != 0 {
		t.Fatal("obsolete read, diagnostic or cache entry survived", msg, b.reads.Load())
	}
}

func TestStopBeforeRetry(t *testing.T) {
	s := newSession(t)
	s.Attach(NewLibrary(audio.Rate))
	s.WantPlay = true
	s.Flush()
	var buf, ringing [256]float32
	var reference audio.Mixer
	reference.Start(s.plan)
	reference.Render(ringing[:])
	s.Player.Render(buf[:])
	b := blockRead(t, s)
	path := filepath.Join(t.TempDir(), "new.wav")
	writeRecording(t, path, 192)
	s.Editor.EditTrack(4, func(r *document.Track) { r.File = path })
	s.Flush()
	now := time.Unix(1, 0)
	s.WantPlay = false
	s.FlushAt(now)
	if s.Player.Requested() || !s.Loading() {
		t.Fatal("Stop waited for a recording")
	}
	for range 100 {
		s.WantPlay = true
		s.FlushAt(now)
		s.FlushAt(now)
		s.Listen(s.Editor.Pattern().Tracks[0])
		s.WantPlay = false
		if next := s.FlushAt(now); !next.IsZero() || s.Player.Requested() {
			t.Fatal("Stop retained a pending Play", next)
		}
	}
	s.Player.Render(buf[:])
	reference.Stop()
	reference.Render(ringing[:])
	if s.Player.State().Playing || buf != ringing {
		t.Fatal("Stop missed first callback")
	}
	s.Editor.Remove(4)
	b.release()
	for s.Loading() {
		b.wait(t)
		s.FlushAt(now.Add(time.Second))
	}
	s.Player.Render(buf[:])
	reference.Update(s.plan)
	reference.Render(ringing[:])
	if s.Player.Requested() || s.Player.State().Playing || b.reads.Load() != 1 ||
		len(s.plan.Parts) != 3 || buf != ringing {
		t.Fatal("late recording restored playback, an accent or a deleted part")
	}
}

// Compare the work done on the window thread while a WAV is in use,
// including the first accepted Play before its initial audio callback.
func BenchmarkDelivery(b *testing.B) {
	kit, err := instrument.Load()
	if err != nil {
		b.Fatal(err)
	}
	for _, state := range []string{"busy", "retry", "accepted", "playing", "fader"} {
		b.Run(state, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "hit.wav")
			writeRecording(b, path, 192)
			s := New(kit)
			s.Attach(NewLibrary(audio.Rate))
			s.Editor.EditTrack(4, func(r *document.Track) { r.File = path })
			worker := blockRead(b, s)
			now := time.Unix(1, 0)
			s.WantPlay = true
			s.FlushAt(now)
			s.FlushAt(now)
			now = now.Add(50 * time.Millisecond)
			var buf [256]float32
			if state != "busy" && state != "retry" {
				worker.release()
				worker.wait(b)
				s.FlushAt(now)
				if state != "accepted" {
					s.Player.Render(buf[:])
				}
			} else if state == "busy" {
				now = now.Add(-time.Millisecond)
			}
			original := s.plan
			b.ReportAllocs()
			for b.Loop() {
				if state == "fader" {
					s.Editor.EditTrack(4, func(r *document.Track) { r.Volume = (r.Volume + 1) % 101 })
				} else if state == "retry" {
					now = now.Add(50 * time.Millisecond)
				}
				s.FlushAt(now)
			}
			if state == "busy" || state == "retry" {
				if s.Player.Requested() || !s.Loading() {
					b.Fatal("started before the read finished")
				}
				worker.release()
				worker.wait(b)
				s.FlushAt(now.Add(50 * time.Millisecond))
			}
			s.Player.Render(buf[:])
			last := s.Player.State()
			if !last.Playing || last.Plan != s.plan || worker.reads.Load() != 1 || len(s.library.presets) != 3 {
				b.Fatal("missed delivery or repeated preparation")
			}
			if original != nil && (!last.Plan.SameParts(original) || state != "fader" && original != last.Plan) {
				b.Fatal("rebuilt the arrangement")
			}
			if row := s.Editor.Pattern().Tracks[3]; last.Plan.Strips[3] != audio.NewStrip(row.Gain(), row.EQ) {
				b.Fatal("lost a fader update")
			}
		})
	}
}
