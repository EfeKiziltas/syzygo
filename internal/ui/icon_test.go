package ui

import (
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func TestIconsWithDifferentSizesAndColours(t *testing.T) {
	var ops op.Ops
	c := canvas{View: new(View), gtx: layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}}
	b := box{5, 6, 40, 40}
	draw := func() {
		ops.Reset()
		c.icon(b, downIcon, 18, foreground)
		c.icon(b, downIcon, 15, grey)
		c.icon(b, downIcon, 21, foreground)
		c.icon(b, addIcon, 16, subdued)
		c.icon(b, addIcon, 16, foreground)
	}
	for _, scale := range []float32{1, 1.5, 2} {
		c.gtx.Metric = unit.Metric{PxPerDp: scale, PxPerSp: scale}
		if n := testing.AllocsPerRun(30, draw); n != 0 {
			t.Fatalf("scale %.1f, %v allocations per warm draw", scale, n)
		}
		if len(c.icons) != 5 {
			t.Fatal("retained older display sizes", len(c.icons))
		}
	}
	c.theme = material.NewTheme()
	c.SetLight(true)
	if len(c.icons) != 0 {
		t.Fatal("retained the dark appearance")
	}
	draw()
	if len(c.icons) != 5 {
		t.Fatal("missing light icons")
	}
}
