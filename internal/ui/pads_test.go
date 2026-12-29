package ui

import (
	"bytes"
	"image"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Compare the reused row with drawing each step from scratch on the
// same graphics backend. Change just one input at a time.
func checkPadChanges(t *testing.T) {
	size := image.Pt(440, 206)
	gpu, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	var ops op.Ops
	c := canvas{View: &View{theme: material.NewTheme()}}
	c.gtx.Ops = &ops
	c.gtx.Metric.PxPerDp = 1
	c.SetLight(false)
	var art padArt
	grid := padGrid{box{6, 6, 36, 36}, 41, 42, 5}
	cell, tint := music.Cell("x.gX."), mint
	draw := func(reuse bool) *image.RGBA {
		ops.Reset()
		paint.Fill(&ops, c.resolve(background))
		if reuse {
			art.prepare(c, grid, cell, tint)
		}
		for i := range len(cell) {
			if reuse {
				art.faces[i].Add(&ops)
			} else {
				c.padFace(grid.at(i), cell.At(i), tint)
			}
		}
		if err := gpu.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := gpu.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img
	}
	var previous []byte
	check := func() {
		t.Helper()
		want := draw(false)
		if bytes.Equal(want.Pix, previous) {
			t.Fatal("the change had no visible effect")
		}
		previous = want.Pix
		for range 2 {
			if got := draw(true); !bytes.Equal(got.Pix, want.Pix) {
				t.Fatal("stale pad drawing", grid, cell, tint, c.light, c.gtx.Metric.PxPerDp)
			}
		}
	}
	check()
	cell = "X.gX."
	check()
	tint = alpha(mint, 110)
	check()
	tint = gold
	check()
	c.SetLight(true)
	check()
	grid.perLine = 3
	check()
	for _, scale := range []float32{1.25, 2, 1} {
		c.gtx.Metric.PxPerDp = scale
		check()
	}
	cell = "g"
	check()
	cell = "xxx.Xg"
	check()
}
