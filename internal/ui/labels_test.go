package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"gioui.org/font"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// The knob edits hundredths, but the control and both accessibility
// descriptions must give the drummer seconds.
func TestSliderUnits(t *testing.T) {
	w := window(t, 1200, 1020)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	check := func(name, value, limits string) {
		t.Helper()
		item := w.accessItem(t, "slider", name)
		if item.Value != value {
			t.Fatalf("%s: got %q, want %q", name, item.Value, value)
		}
		for _, node := range w.router.AppendSemantics(nil) {
			d := node.Desc
			if !strings.HasPrefix(d.Label, name+" ") || !strings.HasPrefix(d.Description, "Adjust from ") {
				continue
			}
			if d.Label != name+" "+value || d.Description != "Adjust from "+limits+" with the arrow keys" {
				t.Fatal(d)
			}
			return
		}
		t.Fatal("missing slider", name)
	}
	const length = "Track 1 Bright Length"
	id := w.accessItem(t, "slider", length).ID
	w.assisted(id, "set", "1.25")
	check(length, "1.25 s", "0.05 to 6 s")
	w.assisted(id, "increment", "")
	check(length, "1.26 s", "0.05 to 6 s")
	const level = "Track 1 Bright Level"
	w.assisted(w.accessItem(t, "slider", level).ID, "set", "42")
	check(level, "42 %", "0 to 100 %")
}

func TestUnchangedNumberLabels(t *testing.T) {
	var s slider
	var w control
	volume := integer{value: 80, high: 100}
	describe := func() {
		s.describe("Track 1 volume", volume, "%", 1)
		w.amount = w.describeAmount("Edit Track 1 volume", percent, volume.value)
	}
	describe()
	if n := testing.AllocsPerRun(1000, describe); n != 0 {
		t.Fatal("reformatted the same number", n)
	}
	s.describe("Length", integer{value: 80, low: 5, high: 600}, "s", 100)
	if s.title != "Length 0.8 s" || s.rangeHint != "Adjust from 0.05 to 6 s with the arrow keys" {
		t.Fatal(s.title, s.rangeHint)
	}
	if a := w.describeAmount("Gain", decibels, 4); a.label != "+4 dB" || a.reading != "4 dB" {
		t.Fatal(a)
	}
}

func TestTrackDescriptionsAfterEdits(t *testing.T) {
	w := window(t, 1200, 1020)
	w.EnableAccess(true)
	w.frame()
	e := w.session.Editor
	check := func() {
		t.Helper()
		w.frame()
		w.frame()
		p := e.Pattern()
		i := p.Index(1)
		track := p.Tracks[i]
		prefix := fmt.Sprintf("Track %d ", i+1)
		title := prefix + track.Name() + " · " + soundLabel(track) + " · " + techniqueLabel(track)
		w.accessItem(t, "button", title)
		if f := w.accessItem(t, "slider", prefix+"position"); f.Value != fmt.Sprintf("%d of %d", i+1, len(p.Tracks)) {
			t.Fatal(f)
		}
		value := fmt.Sprintf("%d %%", track.Volume)
		if f := w.accessItem(t, "slider", prefix+"volume"); f.Value != value {
			t.Fatal(f)
		}
		if f := w.accessItem(t, "slider", "Edit "+prefix+"volume"); f.Value != value {
			t.Fatal(f)
		}
		if n := w.findLabel(t, "Edit "+prefix+"volume"); !strings.Contains(n.Label, fmt.Sprintf(" %d percent", track.Volume)) {
			t.Fatal(n)
		}
	}
	check()
	e.EditTrack(1, func(row *document.Track) {
		row.File = "Ride head.wav"
		row.Volume = 71
	})
	check()
	e.EditTrack(1, func(row *document.Track) { row.Select(w.session.Kit[instrument.Snare][0]) })
	check()
	e.Move(1, 2)
	check()
	if !e.Add(w.session.Kit) {
		t.Fatal("could not add a track")
	}
	check()
	if err := e.Make(1, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	check()
	p := e.Pattern()
	target := e.Target(p.Tracks[p.Index(1)])
	if err := e.EditInstrument(target, func(m *instrument.Made, s *instrument.Preset) error {
		m.Name = "Evening"
		s.Name = "Back beat"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	check()
	for range 6 {
		if !e.Undo() {
			t.Fatal("missing Undo")
		}
		check()
	}
}

// Compare the track heading with its text alone on the same backend.
// Wide letters, accents and a shortened name must each leave a gap.
func checkTrackHeadings(t *testing.T) {
	size := image.Pt(300, 60)
	gpu, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	w := window(t, 1200, 820)
	defer w.Stop()
	c := canvas{View: w.View}
	var ops op.Ops
	c.gtx.Ops = &ops
	draw := func(name string, arrow bool) *image.RGBA {
		ops.Reset()
		paint.Fill(&ops, c.resolve(background))
		if arrow {
			c.trackTitle(box{2, 0, 124, 27}, name, 17)
		} else {
			c.text(box{2, 0, 104, 27}, name, 17, font.Bold, foreground, layout.W)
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
	for _, scale := range []float32{1, 1.5, 2} {
		c.gtx.Metric = unit.Metric{PxPerDp: scale, PxPerSp: scale}
		for _, name := range []string{"WWW", "Miércoles", "Winter Morning", "Çıngırak"} {
			text, arrow := draw(name, false), draw(name, true)
			right, left := 0, size.X
			bg := text.RGBAAt(0, 0)
			for y := range size.Y {
				for x := range size.X {
					a := text.RGBAAt(x, y)
					if a != bg {
						right = max(right, x+1)
					}
					if a != arrow.RGBAAt(x, y) {
						left = min(left, x)
					}
				}
			}
			if gap := c.dp(left - right); gap < 3 || gap > 13 {
				t.Errorf("%s at %gx: %d dp between name and arrow", name, scale, gap)
			}
		}
	}
}

func TestTrackHints(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	e := w.session.Editor
	if err := e.Make(1, func(string) bool { return false }); err != nil {
		t.Fatal(err)
	}
	target := e.Target(e.Pattern().Tracks[0])
	name, sound := strings.Repeat("W", instrument.MaxName), strings.Repeat("M", instrument.MaxName)
	if err := e.EditInstrument(target, func(m *instrument.Made, s *instrument.Preset) error {
		m.Name, s.Name = name, sound
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	w.frame()
	w.hoverLabel(t, "Track 1 "+name)
	title := name + " · " + sound
	var ops op.Ops
	c := canvas{View: w.View}
	c.gtx.Ops = &ops
	width := c.text(box{w: 820, h: 28}, title, 12, font.Medium, foreground, layout.W)
	if hint := w.hintBounds(title); hint.Dx() < width {
		t.Errorf("text needs %d pixels, hint occupies %v", width, hint)
	}
	for _, field := range []string{"Track 1 settings", "Track 4 settings", "Open pattern", "Save pattern"} {
		w.hoverLabel(t, field)
		if hint := w.hintBounds(field); hint.Empty() || !hint.In(image.Rectangle{Max: w.size}) {
			t.Errorf("%s hint outside window: %v", field, hint)
		}
	}
}

func TestLongSampleHint(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	c := canvas{View: w.View, width: w.size.X}
	c.gtx = layout.Context{Ops: &w.ops, Constraints: layout.Exact(w.size)}
	name := "Ride · " + strings.Repeat("W", 245) + ".wav"
	for _, y := range []int{14, 410} {
		w.ops.Reset()
		track := box{32, y, 140, 56}
		c.tooltip(track, name, tipSurface, false)
		c.drawTooltip(0, nil)
		w.router.Frame(&w.ops)
		hint := w.hintBounds(name)
		if hint.Dy() < 40 || !hint.In(image.Rectangle{Max: w.size}) || hint.Overlaps(c.rect(track)) {
			t.Errorf("expected a wrapped hint next to track at %d, got %v", y, hint)
		}
	}
}
