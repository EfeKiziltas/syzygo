package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func openTupletPair(w *testWindow, grid music.Grid, a, b int) {
	p := w.session.Editor.Pattern().Clone()
	p.Tracks = p.Tracks[:2]
	for i, n := range []int{a, b} {
		track := &p.Tracks[i]
		track.Grid = grid
		track.SetCell(track.Cell.Resize(n))
	}
	w.session.Open(p, "")
}

func TestFractionalCycleLink(t *testing.T) {
	// At 90% scale the quarter glyph puts the last word just over the edge.
	w := window(t, 908, 432)
	defer w.Stop()
	w.EnableAccess(true)
	openTupletPair(w, music.Grid{Steps: 4, Beats: 7, Tuplet: true}, 25, 27)
	w.session.Practice.Enabled = true
	w.session.Practice.BeatsPerBar = 1
	w.frame()
	w.frame()
	link := w.accessItem(t, "link", "Show the overview")
	title, _ := w.session.Realignment()
	if title != "1181¼ beats · 1181¼ bars" || link.Bounds.Dy() < 28 {
		t.Fatal(title, link)
	}
	for _, y := range []int{7, 22} {
		w.folded = true
		w.click(link.Bounds.Min.X+5, link.Bounds.Min.Y+y, pointer.ButtonPrimary)
		if w.folded {
			t.Fatal("could not open from line at", y)
		}
	}
	w.size.X = 924
	w.frame()
	w.frame()
	single := w.accessItem(t, "link", "Show the overview")
	if single.ID != link.ID || single.Bounds.Dy() > 20 {
		t.Fatal("expected the same link on one line", single)
	}
	if text := w.findLabel(t, title); text.Bounds.Max.X > single.Bounds.Max.X+1 {
		t.Fatal("text extends into Master", text.Bounds, single.Bounds)
	}
}

func TestLongCycleDetails(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	w.EnableAccess(true)
	s := w.session
	for range 3 {
		s.Editor.Add(s.Kit)
	}
	p := s.Editor.Pattern().Clone()
	p.BPM = 97
	// Each length contributes a square to the common cycle. Both
	// counts exceed the space in the link, even when it wraps.
	for i, n := range []int{7, 11, 13, 17, 19, 23, 29} {
		row := &p.Tracks[i]
		row.OwnBPM = 397
		row.Grid = music.Grid{Steps: 32, Beats: n, Tuplet: true}
		row.SetCell(row.Cell.Resize(n))
	}
	s.Open(p, "")
	s.Practice.Enabled, s.Practice.BeatsPerBar = true, 13
	w.folded = true
	w.frame()
	w.frame()
	const beats = "Realigns every 355104451577793 6385/12704 beats"
	const bars = "27315727044445 8309/12704 bars of 13/4"
	const detail = beats + " (" + bars + ")"
	w.findLabel(t, "Cycle details")
	link := w.accessItem(t, "link", "Show the overview · "+detail)
	w.assisted(link.ID, "press", "")
	heading := w.accessItem(t, "button", "Cycle overview · A track has its own tempo")
	timing := w.accessItem(t, "text", detail)
	if !heading.Focused || w.folded || timing.Bounds.Overlaps(heading.Bounds) {
		t.Fatal("expected the exact time beside the explanation", heading, timing)
	}
	first, last := w.findLabel(t, beats).Bounds, w.findLabel(t, bars).Bounds
	if first.Max.Y > last.Min.Y || last.Max.Y > w.size.Y {
		t.Fatal("beat and bar lines overlap or leave the window", first, last)
	}
	s.Practice.Enabled = false
	w.frame()
	_, updated := s.Realignment()
	if !strings.HasSuffix(updated, "of 4/4)") || w.accessItem(t, "text", updated).ID != timing.ID {
		t.Fatal("did not update the bar length", updated)
	}
}

func TestLastConflict(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	w.EnableAccess(true)
	s := w.session
	p := s.Editor.Pattern().Clone()
	// Two left hands on each beat and two right hands on each tuplet
	// stroke fill the 20,000-step overview with 10,000 double bookings.
	for i, n := range []int{32, 25, 23, 23} {
		row := &p.Tracks[i]
		row.Select(s.Kit[instrument.Snare][0])
		row.SetCell(music.Cell(strings.Repeat("x", n)))
		row.Grid, row.Pin = music.Quarter, instrument.LeftHand
		if i >= 2 {
			row.Grid, row.Pin = music.Grid{Steps: 23, Beats: 2, Tuplet: true}, instrument.RightHand
		}
	}
	s.Open(p, "")
	w.list.ScrollTo(len(p.Tracks) + 2)
	w.frame()
	w.frame()
	first := w.accessItem(t, "text", "Conflict 1 of 10000")
	prev := w.accessItem(t, "button", "Previous conflict")
	w.assisted(prev.ID, "press", "")
	last := w.accessItem(t, "text", "Conflict 10000 of 10000")
	next := w.accessItem(t, "button", "Next conflict")
	if last.ID != first.ID || last.Bounds.Dx() < 90 || last.Bounds.Overlaps(prev.Bounds) || last.Bounds.Overlaps(next.Bounds) {
		t.Fatal("need space for both five-digit numbers", last.Bounds, prev.Bounds, next.Bounds)
	}
	if w.page != s.Score.Layout(820, 14).Lines-1 || !w.accessItem(t, "button", "Previous conflict").Focused {
		t.Fatal("last conflict", w.page)
	}
	w.shortcut(key.NameRightArrow, 0)
	if w.page != 0 || s.Conflict != 0 {
		t.Fatal("back to first conflict", w.page, s.Conflict)
	}
}

// A reader receives the whole beat count even when the visible text
// has been shortened. Check that the second line is drawn too.
func checkCycleLength(t *testing.T) {
	w := window(t, 820, 750)
	defer w.Stop()
	w.EnableAccess(true)
	openTupletPair(w, music.Grid{Steps: 19, Beats: 25, Tuplet: true}, 30, 31)
	w.list.ScrollTo(4)
	w.frame()
	w.frame()
	r := w.accessItem(t, "text", "1223 13/19 beats").Bounds
	gpu, err := headless.NewWindow(w.size.X, w.size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	if err := gpu.Frame(&w.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: w.size})
	if err := gpu.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	bg := img.RGBAAt(r.Max.X-1, r.Min.Y)
	top, bottom := r.Max.Y, r.Min.Y
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if img.RGBAAt(x, y) != bg {
				top = min(top, y)
				bottom = max(bottom, y)
				break
			}
		}
	}
	if bottom-top < 22 {
		t.Fatal("expected two lines of text", top, bottom)
	}
}
