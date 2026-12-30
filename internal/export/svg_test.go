package export_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/analysis"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

type sheetXML struct {
	XMLName     xml.Name `xml:"svg"`
	Title       string   `xml:"title"`
	Description string   `xml:"desc"`
	Width       int      `xml:"width,attr"`
	Lines       []struct {
		Tracks []struct {
			Label   string `xml:"text"`
			Opacity string `xml:"opacity,attr"`
		} `xml:"g"`
	} `xml:"g"`
}

func TestSVG(t *testing.T) {
	p := starter(t)
	p.Tracks[0].Muted = true
	title := "Vurmalı <script> & 'göl' \"𐐷\""
	var b bytes.Buffer
	if err := export.SVG(&b, p, title); err != nil {
		t.Fatal(err)
	}
	var sheet sheetXML
	if err := xml.Unmarshal(b.Bytes(), &sheet); err != nil {
		t.Fatal(err)
	}
	if sheet.Width != 1000 || sheet.Title != title || sheet.Description != "100 bpm, realigns every 42 beats" || len(sheet.Lines) != 3 || strings.Contains(b.String(), "<script>") {
		t.Fatal(sheet)
	}
	score := analysis.Build(p)
	for _, line := range sheet.Lines {
		if len(line.Tracks) != 4 {
			t.Fatal(line)
		}
		for i, track := range line.Tracks {
			if track.Label != score.Labels[i] || (track.Opacity == ".5") != p.Tracks[i].Muted {
				t.Fatal(track)
			}
		}
	}
	for class, n := range map[string]int{"band": 52, "step": 4 * 168, "conflict": 0, "choke": 0, "cycle-end": 1} {
		if got := strings.Count(b.String(), `class="`+class+`"`); got != n {
			t.Errorf("%s count %d want %d", class, got, n)
		}
	}
	if !strings.Contains(b.String(), `fill="#1f86e0"`) || !strings.Contains(b.String(), `>42</text>`) {
		t.Fatal("missing ride ink or last number")
	}
	if err := export.SVG(shortWriter{}, p, title); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}

func TestFractionalCycleSVG(t *testing.T) {
	p := starter(t)
	p.Tracks = p.Tracks[:1]
	p.Tracks[0].Grid = music.Eighth
	p.Tracks[0].SetCell("X")
	var b bytes.Buffer
	if err := export.SVG(&b, p, "One eighth"); err != nil {
		t.Fatal(err)
	}
	// Both the accessible description and printed subtitle use the same unit.
	if strings.Count(b.String(), "100 bpm, realigns every ½ beat<") != 2 {
		t.Fatal("expected half a beat in the description and subtitle", b.String())
	}
}

func TestSVGMarks(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(k)
	p.Tracks = p.Tracks[:3]
	for i := range p.Tracks {
		p.Tracks[i].Cell = "X"
		p.Tracks[i].Grid = music.Quarter
	}
	p.Tracks[0].Select(k[instrument.HiHat][2])
	p.Tracks[0].Pin = instrument.RightHand
	p.Tracks[2].Pin = instrument.RightHand
	var b bytes.Buffer
	if err := export.SVG(&b, p, ""); err != nil {
		t.Fatal(err)
	}
	for label, n := range map[string]int{`class="ring"`: 3, `class="conflict"`: 2, `class="choke"`: 1, `class="band"`: 1, "Diamonds": 2, "A slash": 2, "Untitled": 2} {
		if strings.Count(b.String(), label) != n {
			t.Fatal(label, b.String())
		}
	}
	// A slow step spans lines when another track has a dense tuplet.
	p.Tracks = p.Tracks[:2]
	p.Tracks[0].Grid = music.Grid{Steps: 1, Beats: 8, Tuplet: true}
	p.Tracks[1].Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
	b.Reset()
	if err := export.SVG(&b, p, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), `class="continuation"`) != 3 || strings.Count(b.String(), `class="ring"`) != 2 {
		t.Fatal("wrapped step repeated an attack or lost its tail")
	}
	p.Tracks[1].OwnBPM = p.BPM
	b.Reset()
	if err := export.SVG(&b, p, ""); err == nil || err.Error() != analysis.Build(p).Hidden || b.Len() != 0 {
		t.Fatal("wrote an unavailable score")
	}
}

func TestSVGCustomInstrument(t *testing.T) {
	e := document.New(starter(t))
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	target := e.Target(e.Pattern().Tracks[0])
	if err := e.EditInstrument(target, func(m *instrument.Made, _ *instrument.Preset) error {
		m.Name = "Çin & Co"
		m.Tint = "forest"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := export.SVG(&out, e.Pattern(), "Kit"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Çin &amp; Co") || !strings.Contains(out.String(), `fill="#106038"`) {
		t.Fatal("missing instrument identity")
	}
}

func TestUnavailableOverview(t *testing.T) {
	check := func(p document.Pattern, reason string) {
		t.Helper()
		score := analysis.Build(p)
		var b bytes.Buffer
		if err := export.SVG(&b, p, ""); err == nil || err.Error() != score.Hidden || !strings.Contains(score.Hidden, reason) || b.Len() != 0 || score.ConflictLabel != "" {
			t.Fatal("score and export", score.Hidden, score.ConflictLabel, err, reason)
		}
	}
	p := starter(t)
	check(document.Pattern{}, "Add a track")
	p.Tracks[0].OwnBPM = p.BPM
	check(p, "own tempo")
	p.Tracks[0].OwnBPM = 0
	for i, n := range []int{32, 25, 1, 1} {
		p.Tracks[i].SetCell(music.Cell(strings.Repeat("X", n)))
		p.Tracks[i].Grid = music.Quarter
	}
	p.Tracks[2].Grid = music.Grid{Steps: 23, Beats: 1, Tuplet: true}
	check(p, "20,000 steps")
	p.Tracks[1].Grid = music.Grid{Steps: 1, Beats: 3, Tuplet: true}
	check(p, "too long")
	row := p.Tracks[0]
	p.Tracks = nil
	for i, n := range []int{32, 27, 25, 7, 11, 13, 17, 19, 23, 29, 31} {
		row.ID = document.ID(i + 1)
		row.SetCell(music.Cell(strings.Repeat("X", n)))
		row.Grid = music.Grid{Steps: 1, Beats: n, Tuplet: true}
		p.Tracks = append(p.Tracks, row)
	}
	check(p, "calculate exactly")
}
