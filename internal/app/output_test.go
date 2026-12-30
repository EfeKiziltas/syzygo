package app

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// Measure preparing the starter on an empty output cache. This excludes
// opening the device and the wait for the first callback.
func BenchmarkPrepareStarter(b *testing.B) {
	kit, err := instrument.Load()
	if err != nil {
		b.Fatal(err)
	}
	s := New(kit)
	p := s.Editor.Pattern()
	for _, rate := range synth.ReferenceRates() {
		b.Run(strconv.Itoa(rate), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				plan := NewLibrary(rate).Prepare(p, s.Practice)
				if plan.Rate != rate || len(plan.Parts) != 4 {
					b.Fatal("incomplete starter")
				}
				for i, part := range plan.Parts {
					if part.Sound == nil || len(part.Sound.Accent.Samples) == 0 {
						b.Fatalf("no sound on track %d", i+1)
					}
				}
			}
		})
	}
}

func outputAt(t *testing.T, rate int) *player.Player {
	t.Helper()
	p := new(player.Player)
	if err := p.Configure(rate); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReconnectDuringRead(t *testing.T) {
	s := newSession(t)
	path := filepath.Join(t.TempDir(), "tap.wav")
	writeRecording(t, path, 192)
	a := outputAt(t, 44100)
	s.Connect(a)
	s.Practice.Enabled = true
	s.Practice.CountBars = 0
	s.Practice.Sound = 2
	s.Practice.BeatsPerBar = 9
	s.Editor.Change(func(p *document.Pattern) {
		p.Tracks = p.Tracks[2:]
		p.Tracks[1].File = path
		p.Tracks[0].Volume = 37
		p.Tracks[0].EQ = [3]int{-6, 7, 10}
		p.Master.Volume = 48
	})
	wake := make(chan struct{}, 5)
	gate := make(chan struct{})
	s.OnSamples(func() { wake <- struct{}{} })
	s.samples.cache.read = func(path string, limit int64) ([]byte, error) { <-gate; return storage.ReadRegular(path, limit) }
	s.WantPlay = true
	s.Flush()
	if !s.Loading() {
		t.Fatal("expected blocked recording")
	}
	s.Listen(s.Editor.Pattern().Tracks[0])
	b := outputAt(t, 96000)
	s.Connect(b)
	s.Flush()
	if !s.Loading() || s.WantPlay || a.State().Requested || b.State().Requested {
		t.Fatal("transport followed output change")
	}
	s.Editor.Change(func(p *document.Pattern) { p.BPM = 177; p.Tracks[0].Volume = 38 })
	close(gate)
	wait := func() {
		t.Helper()
		for s.Loading() {
			select {
			case <-wake:
				s.Flush()
			case <-time.After(12 * time.Second):
				t.Fatal("output did not settle")
			}
		}
	}
	wait()
	var buf [1024]float32
	b.Render(buf[:])
	if slices.Max(buf[:]) != 0 || slices.Min(buf[:]) != 0 || b.State().Playing || b.State().Requested {
		t.Fatal("unheard preview started on replacement output")
	}
	q := s.plan
	doc := s.Editor.Pattern()
	want := synth.RenderAt(doc.Tracks[0].Sound.Design, b.Rate())
	if q == nil || q.Rate != 96000 || q.BPM != 177 || q.Master != audio.NewStripAt(doc.Master.Gain(), doc.Master.EQ, b.Rate()) ||
		q.Strips[0] != audio.NewStripAt(doc.Tracks[0].Gain(), doc.Tracks[0].EQ, b.Rate()) ||
		q.Click.BeatsPerBar != 9 || len(q.Click.Sounds[0].Samples) != 9600 ||
		!slices.Equal(q.Parts[0].Sound.Accent.Samples, want.Accent.Samples) || len(q.Parts[1].Sound.Accent.Samples) != 8 {
		t.Fatal("wrong sound, recording rate or mix after reconnection")
	}
	if len(s.samples.cache.entries) != 1 || s.samples.cache.entries[sampleKey{path, 96000}].sound == nil {
		t.Fatal("retained previous output's recording")
	}
	s.WantPlay = true
	s.Flush()
	wait()
	b.Render(buf[:])
	if !b.State().Playing || b.State().Plan != q {
		t.Fatal("fresh Play failed to use the current plan")
	}
}

func TestIncrementalPreparation(t *testing.T) {
	s := newSession(t)
	path := filepath.Join(t.TempDir(), "sample.wav")
	writeRecording(t, path, 64)
	s.Editor.EditTrack(4, func(r *document.Track) { r.File = path })
	if err := s.Editor.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	s.Connect(outputAt(t, 44100))
	s.Practice.Enabled = true
	s.Practice.CountBars = 0
	s.WantPlay = true
	s.Flush()
	var buf [32]float32
	s.Player.Render(buf[:])
	a := s.Player.State().Plan
	if a == nil || a.Rate != 44100 || !a.Click.On || len(a.Parts) != 4 || len(a.Parts[3].Sound.Accent.Samples) != 3 {
		t.Fatal("incomplete first plan")
	}
	s.OnSamples(func() {})
	if n := testing.AllocsPerRun(100, s.Flush); n != 0 {
		t.Fatal("unchanged frame allocated", n)
	}
	e := s.Editor
	target := e.Target(e.Pattern().Tracks[0])
	if err := e.EditInstrument(target, func(m *instrument.Made, sound *instrument.Preset) error {
		m.Name = "New name"
		sound.Note = 67
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.EditTrack(3, func(r *document.Track) { r.Type("invalid") })
	s.Flush()
	if s.Loading() || s.plan != a {
		t.Fatal("renaming, editing MIDI or typing a draft resubmitted audio")
	}
	e.Change(func(p *document.Pattern) {
		p.Tracks[0].Volume = 71
		p.Tracks[1].EQ[1] = -7
		p.Master.Volume = 41
	})
	s.Flush()
	b := s.plan
	if s.Loading() || b == a || !b.SameParts(a) || a.Strips[0] == b.Strips[0] || a.Strips[1] == b.Strips[1] || a.Master == b.Master {
		t.Fatal("a strip edit rebuilt the arrangement or changed the old snapshot")
	}
	s.Practice.Volume = 22
	e.Change(func(p *document.Pattern) { p.BPM = 248 })
	s.Flush()
	c := s.plan
	if s.Loading() || !b.SameParts(c) || c.Click.Sounds != a.Click.Sounds || c.Click.Gain == a.Click.Gain || c.BPM != 248 {
		t.Fatal("tempo or click preparation")
	}
	e.EditTrack(3, func(r *document.Track) { r.SetCell("g...") })
	s.Flush()
	if s.Loading() || s.plan.SameParts(c) || a.Parts[2].Cell == s.plan.Parts[2].Cell || a.Parts[3].Sound != s.plan.Parts[3].Sound {
		t.Fatal("pad edit reloaded the WAV or mutated the old plan")
	}
	s.Player.Render(buf[:])
	if s.Player.State().Plan != s.plan {
		t.Fatal("renderer missed the latest complete edit")
	}
}
