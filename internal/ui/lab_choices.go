package ui

import (
	"fmt"

	"gioui.org/font"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/lab"
)

// Keep the shared browser. Kit drafts only borrow knob values from a
// preset and only show matching techniques for a new slot.
func (c canvas) labPreset(d *chooser, p *instrument.Preset) bool {
	s := c.lab.work
	if d.labTarget != s.Target() {
		c.choiceResult(d, lab.ErrChanged)
		return true
	}
	var err error
	switch d.mode {
	case labCompare:
		c.pendingKnob = nil
		side := lab.Comparison{Family: p.Family, Slot: p.Slot, Kit: true}
		s.Compare(side)
		c.lab.rival = side
	case newInstrument:
		err = s.New(p)
		if err == nil {
			c.bindDraft()
		}
	case replacePreset:
		if s.Current.Family == "" {
			return false
		}
		err = s.Current.Editor.EditInstrument(d.target, func(m *instrument.Made, sound *instrument.Preset) error {
			m.LoadKnobs(sound.Slot, p)
			return nil
		})
		if err == nil {
			c.hearChange(d.row)
		}
	default:
		return false
	}
	c.choiceResult(d, err)
	return true
}

func (c canvas) labInstruments(b box, d *chooser) {
	s := c.lab.work
	x, y := b.x+22, b.y+57
	c.label(box{x, y, b.w - 44, 27}, "Kit instruments", 14, grey)
	for i, f := range instrument.Families {
		if c.choices("kit").chip(box{x + i*116, y + 33, 108, 32}, "lab/open/"+string(f), f.Name(), "Open "+f.Name()+" from the kit", f == s.Current.Family, colour(f)) {
			c.openLab(d, func() error { return s.OpenKit(f) })
			return
		}
	}
	total := len(s.Parked) + len(s.Supplied)
	c.label(box{x, y + 81, b.w - 44, 26}, fmt.Sprintf("Parked drafts    %d      ·      Supplied with the app    %d", len(s.Parked), len(s.Supplied)), 14, grey)
	if total == 0 {
		c.centreLabel(box{x, y + 145, b.w - 44, 38}, "Opening another instrument keeps your unsaved draft here.", 14, grey)
		return
	}
	const size = 10
	last := (total - 1) / size
	d.page = min(d.page, last)
	start := d.page * size
	for n := start; n < min(total, start+size); n++ {
		var m *instrument.Made
		var open func() error
		var label string
		if n < len(s.Parked) {
			draft := s.Parked[n]
			m = draft.Row().Made
			label = fmt.Sprintf("%s  ·  Draft %d  ·  %s", m.Name, n+1, draft.Row().Sound.Name)
			open = func() error { return s.Resume(draft) }
		} else {
			m = s.Supplied[n-len(s.Parked)]
			label = m.Name + "  ·  App"
			open = func() error { return s.OpenSupplied(m) }
		}
		i := n - start
		bounds := box{x + 348*(i/5), y + 115 + 46*(i%5), 338, 36}
		tag := fmt.Sprintf("lab/open/%d", m.ID)
		if c.choices("drafts").chip(bounds, tag, label, "Open "+label, false, tintColour(m.Tint)) {
			c.openLab(d, open)
			return
		}
		c.hint(bounds, tag, label)
	}
	if last > 0 {
		c.scrollShelf(b, d, last)
		right := b.x + b.w - 22
		y := b.y + b.h - 44
		if c.iconButton(box{right - 130, y, 30, 30}, "choice/prev", "Previous instruments", leftIcon, d.page > 0) {
			d.page--
		}
		c.centreLabel(box{right - 96, y, 62, 30}, fmt.Sprintf("%d / %d", d.page+1, last+1), 13, grey)
		if c.iconButton(box{right - 30, y, 30, 30}, "choice/next", "Next instruments", rightIcon, d.page < last) {
			d.page++
		}
	}
}

func (c canvas) openLab(d *chooser, open func() error) {
	if d.labTarget != c.lab.work.Target() {
		c.choiceResult(d, lab.ErrChanged)
		return
	}
	err := open()
	if err == nil {
		c.bindDraft()
	}
	c.choiceResult(d, err)
}

type labSave struct {
	target lab.Target
	op     lab.Operation
}

func (c canvas) askLabSave(remove bool) {
	s := c.lab.work
	if c.busy || c.modalOpen() {
		return
	}
	// A knob edit belongs to the displayed sound. A switch of draft,
	// sound or comparison retires its Save, even within this frame.
	if s.Target() != c.lab.last {
		c.alerts.post("Instruments", failure, lab.ErrChanged.Error())
		return
	}
	if s.Current.Family != "" {
		c.lab.save = &labSave{s.Target(), lab.SaveKit}
		return
	}
	row := s.Current.Row()
	if existing := s.Supplied.Named(row.Name()); existing != nil {
		mode := labReplace
		if remove {
			mode = labRemove
		}
		if d := c.browse(mode, row); d != nil {
			d.saved = existing
		}
	} else if !remove {
		c.lab.save = &labSave{s.Target(), lab.Supply}
	}
}

func (c canvas) labConfirm(b box, d *chooser) {
	x, y := b.x+22, b.y+61
	name := d.saved.Name
	text := "An instrument called “" + name + "” is already supplied with the app. Existing patterns keep their own copies."
	if d.mode == labRemove {
		text = "Remove “" + name + "” from the supplied list? The working copy stays open. Existing patterns keep their own copies."
	}
	c.paragraph(x, y, b.w-44, text, 14, font.Normal, grey)
	c.expose("lab confirm", box{x, y, b.w - 44, 56}, AccessItem{Role: "text", Label: text})
	y += 73
	if c.chip(box{x, y, 120, 33}, "choice/cancel", "Cancel", "Cancel", false, mint) {
		c.dismissChoice()
		return
	}
	var op lab.Operation
	if d.mode == labRemove {
		if c.chip(box{x + 468, y, 157, 33}, "choice/remove", "Remove from app", "Remove from app", false, warning) {
			op = lab.Remove
		}
	} else {
		s := c.lab.work
		free := instrument.FreeName(name, func(n string) bool { return s.Supplied.Named(n) != nil })
		if c.chip(box{x + 214, y, 252, 33}, "choice/number", "Save as "+free, "Save as "+free, true, mint) {
			op = lab.Numbered
		}
		if c.chip(box{x + 477, y, 148, 33}, "choice/replace", "Replace", "Replace "+name, false, warning) {
			op = lab.Replace
		}
	}
	if op != 0 {
		if c.lab.work.Supplied.Named(name) != d.saved {
			c.choiceResult(d, lab.ErrChanged)
			return
		}
		c.lab.save = &labSave{d.labTarget, op}
		c.dismissChoice()
	}
}

func (c canvas) startLabWrite() {
	next := c.lab.save
	if next == nil {
		return
	}
	c.lab.save = nil
	if c.modalOpen() || c.CloseApproved {
		return
	}
	if err := c.lab.work.Begin(next.target, next.op, c.invalidate); err != nil {
		c.alerts.post("Instruments", failure, err.Error())
	} else {
		c.endEdit()
		c.pendingKnob = nil
		c.busy = true
		delete(c.alerts, "Instruments")
	}
	c.gtx.Execute(op.InvalidateCmd{})
}
