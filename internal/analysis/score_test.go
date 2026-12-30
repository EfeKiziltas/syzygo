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
	if s.LimbNotice != "" {
		t.Fatal(s.LimbNotice)
	}
	if s.Cycle != music.Beats(42, 1) || s.LimbMeetings != 52 || len(s.Conflicts) != 0 || len(s.Lanes[2]) != 168 {
		t.Fatalf("%v %d %d", s.Cycle, s.LimbMeetings, len(s.Conflicts))
	}
	p.Tracks[1].Select(k[instrument.HiHat][2])
	p.Tracks[1].Muted = true
	s = Build(p)
	times := []uint64{1, 7, 11, 15, 21, 25, 29, 35, 39}
	if s.LimbMeetings != 52 || len(s.Conflicts) != len(times) || s.LimbNotice != "9 limb conflicts" {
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
	if s = Build(p); s.Hidden == "" || s.Lanes != nil || s.Cycle != music.Beats(1, 1) || s.CycleLabel != "1 beat" {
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
	if s := Build(p); s.Hidden != "" || s.Cycle.Num != 2000 || s.CycleLabel != "2000 beats" {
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
	if s := Build(p); s.Hidden == "" || s.Lanes != nil || s.Cycle != music.Beats(800, 1) || s.LimbNotice != "Limbs not checked" {
		t.Fatal("constructed an oversized score")
	}
}

func TestFreshSpareHands(t *testing.T) {
	p, k := setup(t)
	p.Tracks = p.Tracks[:3]
	for i, v := range []music.Cell{"Xx.", "X..", ".x."} {
		row := &p.Tracks[i]
		row.Cell = v
		row.Grid = music.Triplet
		row.Switch(k[instrument.Ride][0])
	}
	p.Tracks[1].Pin = instrument.RightHand
	p.Tracks[2].Pin = instrument.LeftHand
	s := Build(p)
	if len(s.Conflicts) != 0 || s.LimbMeetings != 2 || len(s.Meetings) != 2 || s.Lanes[0][2].Meeting {
		t.Fatal("did not reassign the flexible hand", s)
	}
	p.Tracks[0].Pin = instrument.LeftHand
	s = Build(p)
	if len(s.Conflicts) != 1 || s.LimbNotice != "1 limb conflict" || s.LimbMeetings != 1 ||
		s.Conflicts[0].At != music.Beats(1, 3) || s.Conflicts[0].Tracks != 5 {
		t.Fatal(s.Conflicts, s.LimbMeetings)
	}
	advice := s.Advice(p, k, 0)
	if advice.Reason != "Beat 1⅓ · Tracks 1, 3 need the same left hand" || advice.Steps != "Track 1 step 2 (Ride · Bow)   /   Track 3 step 2 (Ride · Bow)" || advice.Suggestion != "Choose Either hand on track 1." {
		t.Fatal(advice)
	}
	if !strings.HasPrefix(s.Lanes[0][1].Mark, "Track 1 step 2 (Ride · Bow)") || s.Lanes[1][1].Mark != "" {
		t.Fatal("misleading marker")
	}
	p.Tracks[1].Cell = "Xx."
	if got := Build(p); len(got.Conflicts) != 1 || got.Advice(p, k, 0).Suggestion != "Move a hit to another step." {
		t.Fatal("created a new hand shortage at the same beat")
	}
}

func TestAllFixedLimbs(t *testing.T) {
	for l := instrument.RightHand; l <= instrument.LeftFoot; l++ {
		met, collisions := check(3, limbs{l, l})
		if met || collisions[l-1] != 3 {
			t.Fatal(l, met, collisions)
		}
	}
	p, k := setup(t)
	for i := range p.Tracks {
		p.Tracks[i].Cell = "X"
		if i < 2 {
			p.Tracks[i].Switch(k[instrument.Kick][0])
		} else {
			p.Tracks[i].Switch(k[instrument.Snare][0])
			p.Tracks[i].Pin = instrument.LeftHand
		}
	}
	s := Build(p)
	if len(s.Conflicts) != 2 || s.LimbMeetings != 1 || s.Advice(p, k, 1).Suggestion != "Choose Left foot on track 1." {
		t.Fatal("unrelated double booking blocked a safe change", s.Conflicts)
	}
}

func TestWrittenHatMarks(t *testing.T) {
	p, k := setup(t)
	for i, j := range []int{2, 10, 1, 9} {
		p.Tracks[i].Switch(k[instrument.HiHat][j])
		p.Tracks[i].Cell = "X."
	}
	p.Tracks[3].Muted = true
	s := Build(p)
	if !s.HasChokes {
		t.Fatal("missing written chokes")
	}
	for i, row := range s.Lanes {
		if row[0].Choked != (i < 3) || strings.Contains(row[0].Mark, "Closed by") != (i < 3) || row[1].Mark != "" {
			t.Fatal(i, row)
		}
	}
}
