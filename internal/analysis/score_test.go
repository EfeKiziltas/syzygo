package analysis

import (
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func setup(t *testing.T) (document.Pattern, instrument.Kit) {
	t.Helper()
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	return document.Starter(k), k
}

func TestStarter(t *testing.T) {
	p, k := setup(t)
	s := Build(p)
	if s.Cycle != music.Beats(42, 1) || s.LimbMeetings != 52 || len(s.Conflicts) != 0 || len(s.Lanes[2]) != 168 {
		t.Fatalf("%v %d %d", s.Cycle, s.LimbMeetings, len(s.Conflicts))
	}
	p.Tracks[1].Select(k[instrument.HiHat][2])
	p.Tracks[1].Muted = true
	s = Build(p)
	times := []uint64{1, 7, 11, 15, 21, 25, 29, 35, 39}
	if s.LimbMeetings != 52 || len(s.Conflicts) != len(times) {
		t.Fatal(s.Conflicts)
	}
	for i, at := range times {
		c := s.Conflicts[i]
		if c.At != music.Beats(at, 1) || c.Tracks != 7 || c.Kind != tooManyHands {
			t.Fatal(i, c)
		}
		if got := s.Advice(p, k, i).Suggestion; got != "Choose the sound Pedal · Chick on track 2." {
			t.Fatal(got)
		}
	}
	if got := s.Advice(p, k, 0).Reason; got != "Beat 2 · Tracks 1, 2, 3 need more than two hands" {
		t.Fatal(got)
	}
}
func TestSuggestionChecksLaterHits(t *testing.T) {
	p, k := setup(t)
	p.Tracks = p.Tracks[:3]
	for i, c := range []music.Cell{"Xg", "x.", ".x"} {
		p.Tracks[i].Sound = k[instrument.Kick][0]
		p.Tracks[i].Cell = c
	}
	p.Tracks[2].Pin = instrument.LeftFoot
	s := Build(p)
	if got := s.Advice(p, k, 0).Suggestion; got != "Choose Left foot on track 2." {
		t.Fatal(got)
	}
	p.Tracks[1].Cell = "xx"
	s = Build(p)
	if got := s.Advice(p, k, 0).Suggestion; got != "Move a hit to another step." {
		t.Fatal(got)
	}
}
func TestFractionalMeetingsAndHats(t *testing.T) {
	p, k := setup(t)
	p.Tracks = p.Tracks[:2]
	p.Tracks[0].Cell = "xxx"
	p.Tracks[0].Sound = k[instrument.HiHat][2]
	p.Tracks[0].Grid = music.Triplet
	s := Build(p)
	if len(s.Meetings) != 1 || !s.Lanes[0][0].Choked || s.Lanes[1][0].Choked {
		t.Fatal(s)
	}
	p.Tracks[1].Cell = "xxxx"
	s = Build(p)
	if len(s.Meetings) != 1 {
		t.Fatal(s.Meetings)
	}
	p.Tracks[1].OwnBPM = p.BPM
	if s = Build(p); s.Hidden == "" || s.Lanes != nil || s.Cycle != music.Beats(1, 1) {
		t.Fatal("independent at same tempo")
	}
}
func TestBounds(t *testing.T) {
	p, _ := setup(t)
	p.Tracks = p.Tracks[:2]
	p.Tracks[0].Cell = music.Cell(strings.Repeat(".", 25))
	p.Tracks[0].Grid = music.Grid{Steps: 1, Beats: 16, Tuplet: true}
	p.Tracks[1].Cell = music.Cell(strings.Repeat(".", 25))
	p.Tracks[1].Grid = music.Grid{Steps: 1, Beats: 5, Tuplet: true}
	if s := Build(p); s.Hidden != "" || s.Cycle.Num != 2000 {
		t.Fatal(s.Cycle, s.Hidden)
	}
	p.Tracks[0].Grid.Beats = 17
	if s := Build(p); s.Hidden == "" || s.Lanes != nil {
		t.Fatal("unbounded cycle")
	}
}

func TestStepLimit(t *testing.T) {
	p, _ := setup(t)
	// The first two tracks meet every 800 beats. Each beat needs
	// 1 + 1 + 23 slots, right up to the 20,000-slot limit.
	for i, n := range []int{32, 25, 1, 1} {
		p.Tracks[i].Cell = music.Cell(strings.Repeat(".", n))
		p.Tracks[i].Grid = music.Quarter
	}
	p.Tracks[2].Grid = music.Grid{Steps: 23, Beats: 1, Tuplet: true}
	first := p
	first.Tracks = p.Tracks[:3]
	s := Build(first)
	if s.Hidden != "" || s.Cycle != music.Beats(800, 1) || len(s.Lanes) != 3 ||
		len(s.Lanes[0])+len(s.Lanes[1])+len(s.Lanes[2]) != 20000 {
		t.Fatal("declined a cycle at the limit", s.Cycle, s.Hidden)
	}
	if s := Build(p); s.Hidden == "" || s.Lanes != nil || s.Cycle != music.Beats(800, 1) {
		t.Fatal("constructed an oversized score")
	}
}
