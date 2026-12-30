package ui

import (
	"bytes"
	"image"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// The window owns just one page. A different playback position, mix
// level or unfinished notation can all use the same picture.
func TestScorePage(t *testing.T) {
	w := window(t, 1200, 820)
	e := w.session.Editor
	page := &w.scorePage
	look := page.layout
	if look.rows != 4 || !page.matches(look, e.Pattern()) {
		t.Fatal("missing starter page")
	}
	e.EditTrack(1, func(row *document.Track) {
		row.Volume++
		row.Type("x?x")
	})
	if !page.matches(look, e.Pattern()) {
		t.Fatal("volume or draft invalidated the score")
	}
	var ops op.Ops
	c := canvas{View: w.View, width: w.size.X}
	c.gtx = layout.Context{Ops: &ops, Metric: look.metric, Constraints: layout.Exact(w.size)}
	plot := cyclePlot{sheet: w.session.Score.Layout(c.width, 14), y: look.top, playing: true}
	draw := func() {
		ops.Reset()
		plot.position += 0.1
		if !c.drawPlot(plot, e.Pattern(), 0, w.size.Y) {
			t.Fatal("lost playhead")
		}
	}
	if n := testing.AllocsPerRun(25, draw); n != 0 {
		t.Fatalf("moving the playhead allocated %g times per frame", n)
	}
	e.EditTrack(1, func(row *document.Track) { row.Muted = true })
	if page.matches(look, e.Pattern()) {
		t.Fatal("mute left an old page")
	}
	w.frame()
	if !page.matches(look, e.Pattern()) {
		t.Fatal("mute did not reach the page")
	}
	e.EditTrack(2, func(row *document.Track) { row.Solo = true })
	if page.matches(look, e.Pattern()) {
		t.Fatal("solo left an old page")
	}
	e.Undo()
	e.EditTrack(1, func(row *document.Track) { row.Type("g.x.x..") })
	if page.matches(look, e.Pattern()) {
		t.Fatal("a new stroke left an old page")
	}
}

// Compare a reused page with a fresh one on the same renderer. Reset
// the picture only after drawing the change with the previous page available.
func checkScoreChanges(t *testing.T) {
	w := window(t, 1000, 715)
	s := w.session
	e := s.Editor
	gpu, err := headless.NewWindow(w.size.X, w.size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	var ops op.Ops
	c := canvas{View: w.View, width: w.size.X}
	c.gtx = layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(w.size)}
	offset, height := 0, w.size.Y
	plot := cyclePlot{y: overviewTitle, playing: true}
	render := func() []byte {
		ops.Reset()
		c.artwork.begin()
		s.RefreshScore()
		plot.sheet = s.Score.Layout(c.width, 14)
		c.drawPlot(plot, e.Pattern(), offset, height)
		if err := gpu.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.size})
		if err := gpu.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	check := func() {
		t.Helper()
		got := render()
		w.scorePage = pageArt{}
		if want := render(); !bytes.Equal(got, want) || !bytes.Equal(render(), want) {
			t.Fatal("stale score")
		}
	}
	check()
	plot.position = 3.25
	check()
	w.page = 1
	check()
	w.page = 0
	height = 154
	check()
	offset = -76
	check()
	offset, height = 0, w.size.Y
	e.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	check()
	e.EditTrack(4, func(row *document.Track) { row.Solo = true })
	check()
	e.Undo()
	check()
	if err := e.Make(1, nil); err != nil {
		t.Fatal(err)
	}
	check()
	target := e.Target(e.Pattern().Tracks[0])
	err = e.EditInstrument(target, func(m *instrument.Made, _ *instrument.Preset) error {
		m.Tint = "indigo"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	check()
	w.SetLight(true)
	check()
	c.width = 820
	check()
	c.gtx.Metric = unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}
	check()
}
