package analysis

import (
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestLines(t *testing.T) {
	p, k := setup(t)
	s := Build(p)
	sheet := s.Layout(1200, 14)
	if sheet.Lines != 3 || sheet.PerLine != 14 || sheet.Line(2).Last != 42 || sheet.Line(2).Stop != 42 ||
		s.Labels[1] != "2 Hi-hat · Pedal · LF" {
		t.Fatal(sheet, s.Labels)
	}
	for i := range sheet.Lines {
		l := sheet.Line(i)
		if l.X(l.Stop) != 1184 || l.X(float64(l.First)) != sheet.Left {
			t.Fatal("different scale", l)
		}
	}
	p.Tracks[0].Grid = music.Grid{Steps: 1, Beats: 3, Tuplet: true}
	p.Tracks[0].Cell = "X."
	p.Tracks[1].Cell = "...."
	p.Tracks[2].Cell = "X..."
	p.Tracks[3].Cell = "..x."
	p.Tracks[0].Select(k[instrument.HiHat][2])
	p.Tracks[2].Select(k[instrument.HiHat][0])
	p.Tracks[0].Pin = instrument.LeftHand
	p.Tracks[2].Pin = instrument.LeftHand
	s = Build(p)
	sheet = s.Layout(820, 2)
	next := slices.Collect(sheet.Line(1).Pieces(s.Lanes[0]))
	if !s.HasChokes || len(next) != 2 || !next[0].Tail || next[0].Meeting || next[0].Choked || next[0].Conflict || next[1].Tail {
		t.Fatal(next)
	}
	first := slices.Collect(sheet.Line(0).Pieces(s.Lanes[0]))
	if len(first) != 1 || !first[0].Meeting || !first[0].Choked || !first[0].Conflict || first[0].Tail {
		t.Fatal(first)
	}
	bands := slices.Collect(sheet.Line(0).Bands(s.Meetings))
	if len(bands) != 1 || bands[0].Top != 0 || bands[0].Bottom != 2 || bands[0].Width != sheet.Line(0).X(.25)-sheet.Left+3 {
		t.Fatal(bands)
	}
	if s.Lanes[1][0].Meeting {
		t.Fatal("rest marked")
	}
}

func TestFractionalLineEnd(t *testing.T) {
	p, _ := setup(t)
	p.Tracks = p.Tracks[:1]
	p.Tracks[0].Cell = "X..g"
	p.Tracks[0].Grid = music.DefaultTuplet
	s := Build(p)
	sheet := s.Layout(1000, 3)
	last := sheet.Line(sheet.Lines - 1)
	if sheet.PerLine != 2 || last.Stop != 3.2 || last.Last != 4 || last.X(3.2) >= last.X(4) {
		t.Fatal(sheet, last)
	}
}
