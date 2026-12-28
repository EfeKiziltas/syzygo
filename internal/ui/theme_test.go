package ui

import (
	"image/color"
	"math"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func contrast(a, b color.NRGBA) float64 {
	luminance := func(c color.NRGBA) float64 {
		linear := func(v byte) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B) + .05
	}
	x, y := luminance(a), luminance(b)
	return max(x, y) / min(x, y)
}

func TestThemeContrast(t *testing.T) {
	w := window(t, 820, 480)
	for _, light := range []bool{false, true} {
		w.SetLight(light)
		check := func(fg, bg ink) {
			a, b := w.resolve(fg), w.resolve(bg)
			if ratio := contrast(a, b); ratio < 4.5 {
				t.Errorf("light %t, %v on %v contrast %.2f", light, a, b, ratio)
			}
		}
		for _, surface := range []ink{background, panel, stripTop, buttonBase, fieldSurface, tipSurface} {
			for _, label := range []ink{foreground, grey, mint, warning} {
				check(label, surface)
			}
		}
		check(warning, conflictSurface)
		check(soft, background)
		check(soft, panel)
		check(onAccent, mintHover)
		inks := []ink{mint, warning}
		distinct := map[color.NRGBA]bool{}
		for _, f := range instrument.Families {
			tint := colour(f)
			c := w.resolve(tint)
			if distinct[c] {
				t.Fatal("kit colours collide", f)
			}
			distinct[c] = true
			inks = append(inks, tint)
		}
		for _, tint := range instrument.Tints {
			inks = append(inks, tintColour(tint))
		}
		for _, col := range inks {
			check(onAccent, col)
			check(col, panel)
			check(col, background)
			if w.resolve(alpha(col, 112).fade(3, 4)).A != 84 {
				t.Fatal("lost quiet lane opacity")
			}
		}
	}
}

func TestChangeAppearanceDuringPlay(t *testing.T) {
	w := window(t, 820, 480)
	w.session.Attach(new(app.Library))
	w.activate(t, "play")
	w.activate(t, "1/step0")
	w.focusButton(t, "1/step0")
	w.session.Player.Render(make([]float32, 128))
	first := w.session.Player.State()
	original := w.session.Editor.Pattern().Clone()
	tag := w.controls["1/step0"]
	for _, light := range []bool{true, false, true} {
		w.SetLight(light)
		w.frame()
		w.session.Player.Render(make([]float32, 128))
		now := w.session.Player.State()
		w.wantFocus(t, "1/step0")
		if !now.Playing || now.Position.Beat <= first.Position.Beat || !w.session.Editor.Pattern().Equal(original) || tag != w.controls["1/step0"] {
			t.Fatal("changing appearance interrupted editing or playback")
		}
		if w.theme.Fg != w.resolve(foreground) || w.theme.Bg != w.resolve(background) || w.theme.ContrastFg != w.resolve(onAccent) || w.theme.ContrastBg != w.resolve(mint) {
			t.Fatal("editor retained previous theme")
		}
		first = now
	}
}
