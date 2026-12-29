package ui

import (
	"image/color"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// Pair the colours at their definition so an appearance change needs no
// new controls, score or document. Both variants use the same opacity.
type ink struct{ night, day color.NRGBA }

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255}
}
func tone(night, day uint32) ink { return ink{rgb(night), rgb(day)} }
func alpha(c ink, a byte) ink    { c.night.A, c.day.A = a, a; return c }
func (c ink) fade(n, d int) ink  { return alpha(c, byte(int(c.night.A)*n/d)) }

func (v *View) resolve(c ink) color.NRGBA {
	if v.light {
		return c.day
	}
	return c.night
}

// SetLight changes only drawing and text selection. Call on the window
// goroutine before the next Layout, including during an edit or playback.
func (v *View) SetLight(light bool) {
	if light != v.light {
		clear(v.icons)
	}
	v.light = light
	v.theme.Fg, v.theme.Bg = v.resolve(foreground), v.resolve(background)
	v.theme.ContrastFg, v.theme.ContrastBg = v.resolve(onAccent), v.resolve(mint)
}

var (
	background = tone(0x141517, 0xf5f7f8)
	panel      = tone(0x1b1c1f, 0xffffff)
	border     = tone(0x393b3e, 0xcad3da)
	edge       = tone(0x54565a, 0x89979f)
	button     = tone(0x292b2e, 0xfdfefe)
	buttonBase = tone(0x202124, 0xe9eef1)
	foreground = tone(0xf6f7f8, 0x142229)
	grey       = tone(0xbbbdc2, 0x41535c)
	soft       = tone(0x8e9299, 0x586971)
	mint       = tone(0x83f6c7, 0x006947)
	mintHover  = tone(0xa6ffdc, 0x005139)
	onAccent   = tone(0x0b1615, 0xffffff)
	warning    = tone(0xffb697, 0x9e3b1a)
	gold       = tone(0xffcc66, 0x915600)

	fieldSurface    = tone(0x101113, 0xffffff)
	raised          = tone(0x222326, 0xffffff)
	stripTop        = tone(0x111215, 0xeaf0f2)
	stripBase       = tone(0x17181a, 0xf5f8f9)
	padTop          = tone(0x292a2d, 0xe5ebef)
	padEdge         = tone(0x4b4d51, 0xa7b4bd)
	sliderTrack     = tone(0x404246, 0xc2cdd5)
	switchTrack     = tone(0x45474a, 0x82919b)
	thumb           = tone(0xf6f7f8, 0xffffff)
	thumbShadow     = alpha(tone(0x0b1615, 0x203841), 110)
	subdued         = tone(0x64666a, 0x84949f)
	scoreSurface    = tone(0x191a1c, 0xffffff)
	quietStep       = tone(0x2a2b2e, 0xe1e8ed)
	conflictSurface = tone(0x2c2321, 0xffeee8)
	tipSurface      = tone(0x35373b, 0xffffff)
	scrim           = tone(0x020304, 0x253640)
)

func colour(f instrument.Family) ink {
	switch f {
	case instrument.Ride:
		return tone(0x50cffa, 0x00658f)
	case instrument.HiHat:
		return tone(0x61efb3, 0x006b52)
	case instrument.Snare:
		return gold
	case instrument.Kick:
		return tone(0xff9b8c, 0xaa3931)
	case instrument.Tom:
		return tone(0xb5a2ff, 0x6144ae)
	default:
		return tone(0xe9a4df, 0x923876)
	}
}

func tintColour(t instrument.Tint) ink {
	night, day := t.Colours()
	col := tone(night, day)
	// Lift the darker inks on slate. Sand needs a deeper shade beneath
	// white text than the tint used for marks on the printed score.
	if c := col.night; int(c.R)+int(c.G)*2+int(c.B) < 610 {
		lift := func(v byte) byte { return v + (255-v)/3 }
		col.night = color.NRGBA{R: lift(c.R), G: lift(c.G), B: lift(c.B), A: 255}
	}
	if t == "sand" {
		col.day = rgb(0x7d6027)
	}
	return col
}
