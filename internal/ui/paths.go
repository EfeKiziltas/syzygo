package ui

import (
	"image"
	"image/color"

	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// Gio can reuse the vertices of a path when it sees the same recorded
// operations. Keep only the drawings used in this frame and the last.
// Each owns its operations so a pad can safely replay a border even
// after the window has stopped tracking it here.
type drawings[K comparable, V any] struct {
	current, previous map[K]V
}

func (d *drawings[K, V]) begin() {
	d.current, d.previous = d.previous, d.current
	clear(d.current)
}

func (d *drawings[K, V]) get(key K, record func(*op.Ops) V) V {
	if value, ok := d.current[key]; ok {
		return value
	}
	value, ok := d.previous[key]
	if !ok {
		value = record(new(op.Ops))
	}
	if d.current == nil {
		d.current = make(map[K]V)
	}
	d.current[key] = value
	return value
}

type artwork struct {
	borders drawings[clip.RRect, clip.PathSpec]
	figures drawings[figure, op.CallOp]
}

func (a *artwork) begin() {
	a.borders.begin()
	a.figures.begin()
}

type figure struct {
	rect   image.Rectangle
	colour color.NRGBA
	family instrument.Family
	logo   bool
}
