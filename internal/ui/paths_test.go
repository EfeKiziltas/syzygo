package ui

import (
	"bytes"
	"image"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestDrawingLifetime(t *testing.T) {
	var ops op.Ops
	c := canvas{View: new(View)}
	c.gtx.Ops = &ops
	b := box{4, 8, 84, 52}
	draw := func() {
		ops.Reset()
		c.artwork.begin()
		c.instrument(b, instrument.Ride, mint)
		c.instrument(b, instrument.Ride, gold)
		c.stroke(b, 5, mint)
		c.stroke(b, 5, gold)
	}
	for i := range 40 {
		c.gtx.Metric.PxPerDp = 1 + float32(i)/40
		b.x++
		draw()
		draw()
		if n := testing.AllocsPerRun(5, draw); n != 0 {
			t.Fatalf("warm drawings allocated %g times", n)
		}
		if len(c.artwork.figures.current) != 2 || len(c.artwork.borders.current) != 1 {
			t.Fatal("only a figure needs a separate drawing for each colour")
		}
	}
	c.artwork.begin()
	c.artwork.begin()
	if len(c.artwork.figures.previous)+len(c.artwork.borders.previous) != 0 {
		t.Fatal("retained drawings after they left the screen")
	}
}

// Render the original paths on the same backend as the reusable drawings.
// The orbit and the default drum can share the same bounds and colour.
func checkDrawingChanges(t *testing.T) {
	size := image.Pt(208, 146)
	gpu, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	var ops op.Ops
	c := canvas{View: &View{theme: material.NewTheme()}}
	c.gtx.Ops = &ops
	b := box{6, 8, 84, 52}
	family, tint, radius := instrument.Family(""), foreground, 5
	render := func(reuse, logo bool) []byte {
		ops.Reset()
		paint.Fill(&ops, c.resolve(background))
		if reuse {
			c.artwork.begin()
			c.stroke(b, radius, tint)
			if logo {
				c.orbit(b)
			} else {
				c.instrument(b, family, tint)
			}
		} else {
			path := clip.UniformRRect(c.rect(b), c.px(radius)).Path(&ops)
			paint.FillShape(&ops, c.resolve(tint), clip.Stroke{Path: path, Width: max(1, float32(c.px(10))/10)}.Op())
			d := c.drawing(b, tint)
			if logo {
				d.orbit()
			} else {
				d.instrument(family)
			}
		}
		if err := gpu.Frame(&ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: size})
		if err := gpu.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		return img.Pix
	}
	check := func(logo bool) {
		t.Helper()
		want := render(false, logo)
		for range 2 {
			if !bytes.Equal(render(true, logo), want) {
				t.Fatal("stale drawing", b, logo, family, radius, c.light, c.gtx.Metric.PxPerDp)
			}
		}
	}
	for _, scale := range []float32{1, 1.25, 2} {
		c.gtx.Metric.PxPerDp = scale
		family, tint = "", foreground
		check(true)
		check(false)
		family = instrument.Ride
		check(false)
		tint = mint
		check(false)
		c.SetLight(!c.light)
		check(false)
		b.x++
		check(false)
		radius++
		check(false)
	}
}
