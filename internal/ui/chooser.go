package ui

import (
	"fmt"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/lab"
)

type choiceMode int

const (
	newInstrument choiceMode = iota
	addPreset
	replacePreset
	chooseStroke
	chooseNote
	linkInstrument
	renameInstrument
	renameSound
	setKnob
	useSaved
	saveToShelf
	removeSaved
	labOpen
	labCompare
	labReplace
	labRemove
)

type chooser struct {
	labTarget   lab.Target
	instruments []document.InstrumentChoice
	mode        choiceMode
	target      document.SoundTarget
	row         document.Track
	family      instrument.Family
	knob        instrument.Knob
	message     string
	field       widget.Editor
	history     textHistory
	focus       bool
	save        bool
	page        int
	scroll      float32
	saved       *instrument.Made
	offered     *instrument.Made
}

func (d *chooser) instrumentEdit() bool {
	return d != nil && (d.mode == setKnob || d.mode == renameSound || d.mode == renameInstrument)
}

// Only an edit to this pattern can finish with Save. A shelf question,
// a Sound Lab draft and a failed write waiting behind the edit each
// have their own destination and confirmation.
func (v *View) canSaveEdit() bool {
	return v.chooser.instrumentEdit() && v.lab == nil && !v.busy && !v.CloseApproved &&
		v.dialog == nil && !v.confirmClose && v.session.Offer == nil && v.details == nil
}

func (c canvas) newChoice(mode choiceMode, t document.Track) *chooser {
	if c.chooser != nil || c.dialog != nil || c.CloseApproved {
		return nil
	}
	family := instrument.Kick
	if t.Sound != nil && t.Sound.Family != "" {
		family = t.Sound.Family
	}
	c.chooser = &chooser{mode: mode, target: c.session.Editor.Target(t), row: t, family: family}
	if c.lab != nil {
		c.chooser.labTarget = c.lab.work.Target()
		if mode == labCompare {
			c.chooser.family = c.lab.work.Side.Family
		}
	}
	if mode == linkInstrument {
		c.chooser.instruments = c.session.Editor.Pattern().Choices(c.shelf, c.supplied)
	}
	c.gtx.Execute(op.InvalidateCmd{})
	return c.chooser
}

func (c canvas) browse(mode choiceMode, t document.Track) *chooser {
	d := c.newChoice(mode, t)
	if d != nil {
		c.gtx.Execute(key.FocusCmd{})
	}
	return d
}

func (c canvas) dismissChoice() {
	c.chooser = nil
	c.gtx.Execute(key.FocusCmd{})
	c.gtx.Execute(op.InvalidateCmd{})
}

func (c canvas) rename(mode choiceMode, t document.Track, text string) *chooser {
	// Clearing focus before the field takes it would lose text
	// entered immediately after the click.
	d := c.newChoice(mode, t)
	if d == nil {
		return nil
	}
	d.focus = true
	d.field.SingleLine = true
	d.field.Submit = true
	d.field.MaxLen = 128
	d.history.open(&d.field, text)
	d.field.SetCaret(len([]rune(text)), 0)
	return d
}

func (c canvas) editKnob(t document.Track, k instrument.Knob, text string) {
	if d := c.rename(setKnob, t, text); d != nil {
		d.knob = k
	}
}

func (c canvas) choiceDialog(height int) {
	d := c.chooser
	title := [...]string{"New instrument", "Add from kit", "Load preset", "Played as", "MIDI export note",
		"In this pattern and more", "Instrument name", "Sound name", "Edit knob", "My instruments", "Save to my instruments", "Remove saved instrument", "Open instrument", "Compare with a kit sound", "Save to the app", "Remove from the app"}[d.mode]
	if c.lab != nil && d.mode == replacePreset && c.lab.work.Current.Family != "" {
		title = "Load knobs"
	}
	width, h := 734, 326
	closeAtTop := true
	switch d.mode {
	case chooseNote:
		width, h = 792, 454
	case linkInstrument, useSaved, labOpen:
		h = 428
	case labReplace, labRemove:
		width, h, closeAtTop = 670, 224, false
	case renameInstrument, renameSound, setKnob, saveToShelf, removeSaved:
		width, h, closeAtTop = 570, 232, false
	default:
		if len(c.session.Kit[d.family]) > 12 {
			h = 406
		}
	}
	if d.mode == setKnob {
		title = d.knob.Label
	}
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	b := box{(c.width - width) / 2, (height - h) / 2, width, h}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+22, b.y+12
	c.text(box{x, y, b.w - 88, 40}, title, 20, font.Bold, foreground, layout.W)
	c.expose("chooser", box{x, y, b.w - 88, 40}, AccessItem{Role: "text", Label: title + " " + d.message})
	// A question with its own Cancel button needs only one Tab stop
	// and one reader action for it.
	if closeAtTop {
		c.iconButton(box{b.x + b.w - 54, y + 4, 32, 32}, closeChoiceID, "Cancel", closeIcon, true)
	}
	switch d.mode {
	case labOpen:
		c.labInstruments(b, d)
	case labReplace, labRemove:
		c.labConfirm(b, d)
	case chooseNote:
		c.notes(x, y+47, d)
	case linkInstrument, useSaved:
		c.instrumentList(b, d)
	case renameInstrument, renameSound, setKnob, saveToShelf, removeSaved:
		c.choiceField(b, d)
	default:
		c.presets(b, d)
	}
	if d.message != "" {
		c.label(box{x, b.y + b.h - 44, b.w - 44, 32}, d.message, 13, warning)
	}
}

func (c canvas) presets(b box, d *chooser) {
	c = c.choices("presets")
	x, y := b.x+22, b.y+66
	only := (d.mode == chooseStroke && c.lab != nil && c.lab.work.Current.Family != "")
	for i, f := range instrument.Families {
		if only && f != c.lab.work.Current.Family {
			continue
		}
		if c.chip(box{x + i*99, y, 92, 30}, "choice/"+string(f), f.Name(), f.Name(), d.family == f, colour(f)) {
			d.family = f
		}
	}
	if !only && d.mode == chooseStroke && c.chip(box{x + 594, y, 94, 30}, "choice/other", "Other", "Other, use any hand or foot", d.row.Sound.Stroke == "", mint) {
		c.choosePreset(d, nil)
		return
	}
	c.line(x, y+43, b.x+b.w-22, y+43, border)
	n := 0
	seen := map[string]bool{}
	for i, p := range c.session.Kit[d.family] {
		tag := fmt.Sprintf("choice/%s/%d", p.Family, i)
		label := p.Label
		selected := d.row.Sound != nil && d.row.Sound.Matches(p)
		if d.mode == labCompare {
			side := c.lab.work.Side
			selected = side.Kit && p.Family == side.Family && i == side.Slot
		}
		if d.mode == chooseStroke {
			if seen[p.Stroke] {
				continue
			}
			seen[p.Stroke] = true
			label = p.Area
			if label == "" {
				label = p.Family.Name()
			}
			selected = p.Stroke == d.row.Sound.Stroke
		}
		bounds := box{x + n%3*232, y + 56 + n/3*39, 225, 32}
		if c.chip(bounds, tag, label, p.Family.Name()+" "+label, selected, colour(p.Family)) {
			c.choosePreset(d, p)
			return
		}
		c.hint(bounds, tag, fmt.Sprintf("MIDI %d · %s", p.Note, instrument.NoteName(p.Note)))
		n++
	}
}

func (c canvas) choosePreset(d *chooser, p *instrument.Preset) {
	if c.lab != nil && c.labPreset(d, p) {
		return
	}
	e := c.session.Editor
	var err error
	switch d.mode {
	case newInstrument:
		err = c.makeTrack(p)
	case addPreset:
		err = e.AddSound(d.target, p)
	case replacePreset:
		err = e.EditInstrument(d.target, func(m *instrument.Made, s *instrument.Preset) error { m.LoadPreset(s.Slot, p); return nil })
	case chooseStroke:
		id := ""
		if p != nil {
			id = p.Stroke
		}
		err = e.EditInstrument(d.target, func(_ *instrument.Made, s *instrument.Preset) error { return s.SetStroke(id) })
	}
	if err == nil && (d.mode == addPreset || d.mode == replacePreset) {
		c.hearChange(d.row)
	}
	c.choiceResult(d, err)
}

func (c canvas) notes(x, y int, d *chooser) {
	c = c.choices("notes")
	for n := uint8(instrument.FirstNote); n <= instrument.LastNote; n++ {
		i := int(n) - instrument.FirstNote
		b := box{x + i/12*189, y + i%12*31, 183, 26}
		title := fmt.Sprintf("%d  %s", n, instrument.NoteName(n))
		if c.chip(b, fmt.Sprintf("choice/note/%d", n), title, title, n == d.row.Sound.Note, mint) {
			err := c.session.Editor.EditInstrument(d.target, func(_ *instrument.Made, s *instrument.Preset) error { s.Note = n; return nil })
			c.choiceResult(d, err)
			return
		}
	}
}

func (c canvas) choiceResult(d *chooser, err error) {
	if err == nil {
		c.dismissChoice()
		return
	}
	d.message = err.Error()
	c.gtx.Execute(op.InvalidateCmd{})
}

func (c canvas) choiceField(b box, d *chooser) {
	x, y := b.x+22, b.y+60
	title := "Use up to 14 characters."
	label := "Apply"
	showField := true
	switch d.mode {
	case setKnob:
		a := d.knob
		title = fmt.Sprintf("%s · %s–%s %s", a.Help, knobValue(a, a.Min), knobValue(a, a.Max), a.Unit)
	case saveToShelf:
		title = "Choose a name for the saved copy."
		label = "Save"
	case removeSaved:
		title = "Remove “" + d.saved.Name + "” from my instruments?"
		label = "Remove"
		showField = false
	}
	apply := false
	if showField {
		submitted := c.readChoice(d)
		if c.chooser != d {
			return
		}
		if submitted {
			apply = d.mode != saveToShelf || c.shelf.Named(strings.TrimSpace(d.field.Text())) == nil
		}
		if d.mode == saveToShelf {
			d.offered = c.shelf.Named(strings.TrimSpace(d.field.Text()))
			if d.offered != nil {
				title = "Replace the saved instrument or type a new name to save a copy."
				label = "Replace"
			}
		}
		c.editBox(box{x, y + 34, b.w - 44, 35}, &d.field, title, d.message, d.message != "")
	}
	c.label(box{x, y, b.w - 44, 27}, title, 14, grey)
	c.chip(box{x + b.w - 300, y + 84, 120, 33}, cancelChoiceID, "Cancel", "Cancel", false, mint)
	// A press on Save cannot authorise Replace. Retire that target as
	// soon as the name refers to a different saved instrument.
	accept := c.bound(struct {
		dialog  *chooser
		replace *instrument.Made
	}{d, d.offered})
	name := label
	if d.mode == removeSaved {
		name += " “" + d.saved.Name + "” from my instruments"
	} else if d.offered != nil {
		name += " “" + d.offered.Name + "” in my instruments"
	}
	if accept.chip(box{x + b.w - 169, y + 84, 125, 33}, "choice/accept", label, name, true, mint) {
		apply = true
	}
	if apply {
		c.commitField(d)
	}
}

func (c canvas) commitField(d *chooser) {
	if d.mode == saveToShelf || d.mode == removeSaved {
		c.changeShelf(d)
		return
	}
	c.choiceResult(d, c.editInstrument(d, d.field.Text()))
}

func (c canvas) editInstrument(d *chooser, text string) error {
	raw := strings.TrimSpace(text)
	err := c.session.Editor.EditInstrument(d.target, func(m *instrument.Made, s *instrument.Preset) error {
		switch d.mode {
		case renameInstrument:
			if raw != m.Name && c.inUse(raw, m.ID) {
				return fmt.Errorf("another instrument in this pattern is called %s", raw)
			}
			m.Name = raw
		case renameSound:
			if s.Name != raw {
				s.Name, s.Follow = raw, false
			}
		case setKnob:
			// The button rounds long values for display. Opening a
			// field and accepting it unchanged must keep the original.
			if raw == knobValue(d.knob, d.knob.Value(s.Design)) {
				return nil
			}
			n, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(raw, d.knob.Unit)), 64)
			if err != nil {
				return fmt.Errorf("enter a number in %s", d.knob.Unit)
			}
			if d.knob.Unit == "%" {
				n /= 100
			}
			if err := s.Set(d.knob.ID, n); err != nil {
				return fmt.Errorf("choose a value in the range above")
			}
		}
		return nil
	})
	if err == nil && d.mode == setKnob {
		c.hearChange(d.row)
	}
	return err
}

func (c canvas) inUse(name string, except uint64) bool {
	for _, t := range c.session.Editor.Pattern().Tracks {
		if t.Made != nil && t.Made.ID != except && t.Name() == name {
			return true
		}
	}
	return false
}
