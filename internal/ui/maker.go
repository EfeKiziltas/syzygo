package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func trackTint(t document.Track) ink {
	if t.Made != nil {
		return tintColour(t.Made.Tint)
	}
	return colour(t.Sound.Family)
}

func (c canvas) editResult(err error) bool {
	if err != nil {
		c.alerts.post("Instruments", failure, err.Error())
	}
	c.gtx.Execute(op.InvalidateCmd{})
	return err == nil
}

func (c canvas) instrumentControls(y int, t document.Track, w *rowState, id, name string, tint ink) {
	c.label(box{31, y, 82, 28}, "Edit", 13, grey)
	title := "Make my own"
	if t.Made != nil {
		title = "Edit instrument"
	}
	if c.chip(box{116, y, 143, 28}, id+"ownSound", title, name+title, false, tint) {
		c.endTyping(w)
		if t.Made != nil || c.editResult(c.session.Editor.Make(t.ID, c.nameTaken)) {
			w.making = true
			c.inspector = 0
			c.reveal = t.ID
		}
	}
	if c.chip(box{268, y, 137, 28}, id+"link", "More instruments", name+"choose from this pattern, saved or supplied instruments", false, tint) {
		c.browse(linkInstrument, t)
	}
	if c.chip(box{414, y, 152, 28}, id+"library", "My instruments", name+"my instruments", false, tint) {
		c.browse(useSaved, t)
	}
	c.listen(box{580, y, 105, 28}, t, id, name, tint)
}

func sharedLabel(p document.Pattern, m *instrument.Made) string {
	var rows []string
	for i, t := range p.Tracks {
		if t.Made == m {
			rows = append(rows, strconv.Itoa(i+1))
		}
	}
	if len(rows) <= 1 {
		return "This track only"
	}
	return "Linked tracks " + strings.Join(rows, ", ")
}

func (c canvas) makerGrid(t document.Track) (cols, soundCols, lines, rows, height int) {
	cols = max(2, min(4, (c.width-80)/345))
	soundCols = max(1, (c.width-141)/122)
	lines = (len(t.Made.Sounds) + soundCols - 1) / soundCols
	rows = (len(t.Sound.Controls()) + cols - 1) / cols
	if t.Recording() != "" {
		rows = 1
	}
	height = 198 + lines*35 + rows*58
	return
}

func (c canvas) maker(y int, t document.Track, w *rowState, id, name string) int {
	if c.lab == nil {
		c.panel.open = &w.making
	}
	m, s := t.Made, t.Sound
	c = c.bound(m.ID)
	tint := trackTint(t)
	kit := c.lab != nil && c.lab.work.Current.Family != ""
	locked := kit && s.Slot < c.lab.work.Current.Protected()
	e := c.session.Editor
	target := e.Target(t)
	cols, soundCols, lines, rows, height := c.makerGrid(t)
	knobs := s.Controls()
	c.fill(box{14, y, c.width - 28, height - 8}, 10, panel)
	c.fill(box{14, y + 5, 3, height - 18}, 1, tint)
	x, yy := 31, y+12
	c.text(box{x, yy, 103, 30}, "Instrument", 14, font.Bold, foreground, layout.W)
	if kit {
		c.text(box{133, yy, c.width - 172, 30}, m.Name+"   ·   Kit instrument", 15, font.Medium, tint, layout.W)
		c.expose("kit", box{133, yy, c.width - 172, 30}, AccessItem{Role: "text", Label: "Kit instrument " + m.Name})
	} else {
		if c.opensField().chip(box{133, yy, 152, 30}, id+"name", m.Name, name+"rename instrument "+m.Name, false, tint) {
			c.rename(renameInstrument, t, m.Name)
		}
		for i, colour := range instrument.Tints {
			b := box{302 + i*34, yy + 1, 28, 28}
			label := string(colour)
			if click, _ := c.choices(id+"colour").target(b, id+label, name+"colour "+label, true, semantic.RadioButton, m.Tint == colour); click {
				c.editResult(e.EditInstrument(target, func(m *instrument.Made, _ *instrument.Preset) error { m.Tint = colour; return nil }))
			}
			c.dot(b.centre(), b.mid(), 9, tintColour(colour))
			if colour == m.Tint {
				c.stroke(b, 14, foreground)
			}
			c.hint(b, id+label, strings.ToUpper(label[:1])+label[1:])
		}
	}
	if c.lab == nil && c.chip(box{c.width - 208, yy, 127, 30}, id+"copy", "Make a copy", name+"make an independent copy", false, tint) {
		if c.editResult(e.Make(t.ID, c.nameTaken)) {
			c.reveal = t.ID
		}
	}
	if c.lab == nil && c.iconButton(box{c.width - 65, yy, 30, 30}, id+"close", name+"close instrument editor", closeIcon, true) {
		w.making = false
	}
	yy += 44
	c.label(box{x, yy, 100, 28}, fmt.Sprintf("Sounds  %d/16", len(m.Sounds)), 13, grey)
	for i, p := range m.Sounds {
		width := min(161, (c.width-157)/soundCols)
		b := box{133 + i%soundCols*width, yy + i/soundCols*35, width - 6, 29}
		key := fmt.Sprintf("%ssound%d", id, p.ID)
		if c.choices(id+"sounds").chip(b, key, p.Name, name+"sound "+p.Name, t.File == "" && s == p, tint) {
			e.EditTrack(t.ID, func(t *document.Track) { t.Select(p) })
			c.hearChange(t)
		}
		c.hint(b, key, p.Name+" · "+strokeName(p))
	}
	yy += lines * 35
	c = c.bound(s.ID)
	if len(m.Sounds) < instrument.MaxSounds {
		if !kit && c.chip(box{133, yy, 114, 27}, id+"add", "Add from kit", name+"add sound from kit", false, tint) {
			c.browse(addPreset, t)
		}
		duplicateX := 254
		if kit {
			duplicateX = 133
		}
		if c.chip(box{duplicateX, yy, 103, 27}, id+"duplicate", "Duplicate", name+"duplicate sound", false, tint) {
			c.editResult(e.AddSound(target, nil))
		}
	}
	if c.lab == nil && c.opensField().chip(box{364, yy, 107, 27}, id+"load", "Load WAV", name+"add a WAV recording", false, tint) {
		c.chooseSample(t)
	}
	if !locked && len(m.Sounds) > 1 && c.chip(box{478, yy, 96, 27}, id+"remove", "Remove", name+"remove "+s.Name, false, warning) {
		c.editResult(e.RemoveSound(target))
		c.hearChange(t)
	}
	if c.lab == nil {
		c.listen(box{583, yy, 107, 27}, t, id, name, tint)
	} else if kit {
		c.label(box{590, yy, c.width - 622, 27}, "Released slots are fixed", 13, grey)
	}
	yy += 40
	c.line(32, yy-5, c.width-32, yy-5, border)
	yy += 7
	c.label(box{31, yy, 96, 29}, "Sound name", 13, grey)
	if locked {
		c.labFixed(box{133, yy, 144, 29}, s.Name, "Sound name", tint)
	} else if c.opensField().chip(box{133, yy, 144, 29}, id+"rename", s.Name, name+"rename sound "+s.Name, false, tint) {
		c.rename(renameSound, t, s.Name)
	}
	label := "Load preset"
	if kit {
		label = "Load knobs"
	}
	if t.Recording() == "" && c.chip(box{285, yy, 116, 29}, id+"preset", label, name+label, false, tint) {
		c.browse(replacePreset, t)
	}
	half := (c.width - 449) / 2
	if locked {
		c.labFixed(box{413, yy, half, 29}, strokeName(s), "Played as", tint)
	} else if c.chip(box{413, yy, half, 29}, id+"stroke", strokeName(s), name+"played as "+strokeName(s), false, tint) {
		c.browse(chooseStroke, t)
	}
	c.hint(box{413, yy, half, 29}, id+"stroke", "Played as "+strokeName(s))
	note := fmt.Sprintf("MIDI %d · %s", s.Note, instrument.NoteName(s.Note))
	if kit {
		c.labFixed(box{421 + half, yy, half, 29}, note, "Export note", tint)
	} else if c.chip(box{421 + half, yy, half, 29}, id+"note", note, name+"export note "+note, false, tint) {
		c.browse(chooseNote, t)
	}
	c.hint(box{421 + half, yy, half, 29}, id+"note", "MIDI export note · "+note)
	yy += 40
	if file := t.Recording(); file != "" {
		label := "WAV · " + storage.Display(filepath.Base(file))
		button := "Use the knobs instead"
		if t.File != "" {
			label = "Track WAV overrides this instrument · " + storage.Display(filepath.Base(file))
			button = "Use selected sound"
		}
		c.label(box{32, yy, c.width - 280, 44}, label, 14, tint)
		if c.chip(box{c.width - 227, yy + 6, 194, 30}, id+"knobs", button, name+button, false, tint) {
			if t.File != "" {
				e.EditTrack(t.ID, func(t *document.Track) { t.File = "" })
			} else {
				c.editResult(e.EditInstrument(target, func(_ *instrument.Made, s *instrument.Preset) error { s.File = ""; return nil }))
			}
			c.hearChange(t)
		}
	} else {
		width := (c.width - 56) / cols
		for i, k := range knobs {
			b := box{31 + i%cols*width, yy + i/cols*58, width - 18, 54}
			c.knob(b, t, k, id, name, tint)
		}
	}
	yy += rows*58 + 2
	if c.lab != nil {
		c.labHint(yy, kit, locked)
		return height
	}
	c.label(box{31, yy, c.width - 296, 32}, sharedLabel(e.Pattern(), m), 13, grey)
	if c.opensField().chip(box{c.width - 239, yy, 207, 30}, id+"save", "Save to my instruments", name+"save to my instruments", false, tint) {
		c.saveInstrument(t)
	}
	return height
}

func strokeName(s *instrument.Preset) string {
	if s.Stroke == "" {
		return "Other"
	}
	return s.Part()
}

// A displayed percentage is the musical share multiplied by 100. Seconds
// get hundredths on the slider, pitch whole hertz. Typed values keep their
// precision in the document.
func (c canvas) knobNumber(t document.Track, k instrument.Knob, key string) integer {
	target := c.session.Editor.Target(t)
	scale := 1.0
	if k.Unit != "Hz" {
		scale = 100
	}
	value := k.Value(t.Sound.Design)
	toInt := func(v float64) int { return int(math.Round(v * scale)) }
	return integer{toInt(value), toInt(k.Min), toInt(k.Max), func(n int) {
		if c.editResult(c.session.Editor.EditInstrument(target, func(_ *instrument.Made, s *instrument.Preset) error { return s.Set(k.ID, float64(n)/scale) })) {
			c.queueKnob(t, key)
		}
	}}
}

func (c canvas) knob(b box, t document.Track, k instrument.Knob, id, name string, tint ink) {
	key := fmt.Sprintf("%s%d/%s", id, t.Sound.ID, k.ID)
	label := name + t.Sound.Name + " " + k.Label
	c.label(box{b.x, b.y, b.w - 99, 24}, k.Label, 13, grey)
	button := box{b.x + b.w - 94, b.y, 94, 23}
	text := knobValue(k, k.Value(t.Sound.Design))
	if pressed, _ := c.opensField().hit(button, key+"/value", label+" "+text+" "+k.Unit, true); pressed {
		c.editKnob(t, k, text)
	}
	c.text(button, text+" "+k.Unit, 13, font.Medium, tint, layout.E)
	c.hint(button, key+"/value", k.Help+" · Click to type")
	stepScale := 1.0
	if k.Unit == "s" {
		stepScale = 100
	}
	source := adjustment{setting: setting{track: t.ID}, sound: t.Sound.ID, knob: k.ID, key: key}
	c.adjust(box{b.x, b.y + 23, b.w, 24}, controlLabel{key, label}, source, c.knobNumber(t, k, key), tint, k.Unit, k.Help, stepScale)
}

func knobValue(k instrument.Knob, value float64) string {
	if k.Unit == "%" {
		value *= 100
	}
	return strconv.FormatFloat(math.Round(value*1000)/1000, 'f', -1, 64)
}
