package ui

import (
	"fmt"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (v *View) nameTaken(name string) bool {
	return v.shelf.Named(name) != nil || v.supplied.Named(name) != nil
}

func (c canvas) saveInstrument(t document.Track) {
	if c.busy {
		return
	}
	if c.shelfPath == "" {
		c.alerts.post("Instruments", failure, "No storage folder available for my instruments.")
		return
	}
	if c.shelfIssue != "" {
		c.browse(useSaved, t)
		return
	}
	row, err := c.session.Editor.Selected(c.session.Editor.Target(t))
	if !c.editResult(err) {
		return
	}
	c.rename(saveToShelf, row, row.Name())
}

func (c canvas) instrumentList(b box, d *chooser) {
	e := c.session.Editor
	// Reading an existing choice does not need the file worker.
	files := c
	if c.busy || c.dialog != nil {
		files.gtx = c.gtx.Disabled()
	}
	x, y := b.x+22, b.y+56
	list := c.shelf
	detail := "Each saved instrument opens as an independent copy."
	if d.mode == linkInstrument {
		list = make(storage.Shelf, len(d.instruments))
		for i, choice := range d.instruments {
			list[i] = choice.Made
		}
		detail = "Track entries link edits. Saved and App entries start an independent copy."
	} else {
		if c.shelfIssue != "" {
			detail = "The saved list could not be opened. Check the file, then Reload."
			d.message = c.shelfIssue
		}
		if files.chip(box{x + b.w - 151, y - 3, 105, 30}, "choice/reload", "Reload", "Reload my instruments", false, mint) {
			c.startShelf(nil, nil, true)
			return
		}
	}
	c.readLabel("shelf.detail", box{x, y, b.w - 157, 28}, detail, 14, grey)
	if len(list) == 0 {
		msg := "Use Make my own in a track’s settings to create an instrument."
		if d.mode == useSaved {
			msg = "Save an instrument from its editor to use it in another pattern."
		}
		bounds := box{x, y + 75, b.w - 44, 67}
		c.centreLabel(bounds, msg, 15, grey)
		c.expose("shelf.empty", bounds, AccessItem{Role: "text", Label: msg})
	}
	const pageSize = 10
	if len(list) > pageSize {
		defer c.scrollShelf(b, d, (len(list)-1)/pageSize)
	}
	d.page = min(d.page, max(0, (len(list)-1)/pageSize))
	start := pageSize * d.page
	for i, m := range list[start:min(len(list), start+pageSize)] {
		btn := box{x + 348*(i/5), y + 46 + (i%5)*53, 291, 39}
		label := m.Name
		if d.mode == linkInstrument {
			label += " · " + d.instruments[start+i].Source
			btn.w = 337
		}
		col := tintColour(m.Tint)
		tag := fmt.Sprintf("choice/instrument/%d", m.ID)
		if c.choices("instruments").chip(btn, tag, label, label, m == d.row.Made, col) {
			row, err := e.Selected(d.target)
			if err != nil {
				c.choiceResult(d, err)
				return
			}
			if d.mode == useSaved || !d.instruments[start+i].Linked {
				m = m.Independent()
			} else if !slices.ContainsFunc(e.Pattern().Tracks, func(t document.Track) bool { return t.Made == m }) {
				d.message = "This instrument changed. Open the list again."
				return
			}
			if row.Made != m {
				e.EditTrack(row.ID, func(t *document.Track) { t.Use(m, 0) })
				c.hearChange(row)
			}
			c.dismissChoice()
			return
		}
		c.dot(btn.x+14, btn.mid(), 5, col)
		c.hint(btn, tag, fmt.Sprintf("%s · %s · %d sounds", m.Name, m.Tint, len(m.Sounds)))
		if d.mode == useSaved && files.iconButton(box{btn.x + 296, btn.y + 2, 37, 35}, tag+"/delete", "Remove "+m.Name+" from my instruments", trashIcon, true) {
			d.mode, d.saved, d.message = removeSaved, m, ""
			return
		}
	}
	if len(list) > pageSize {
		right := b.x + b.w - 24
		y := b.y + b.h - 44
		if c.iconButton(box{right - 126, y, 30, 30}, "choice/prev", "Previous instruments", leftIcon, d.page > 0) {
			d.page--
		}
		c.centreLabel(box{right - 92, y, 58, 30}, fmt.Sprintf("%d / %d", d.page+1, (len(list)+9)/10), 13, grey)
		if c.iconButton(box{right - 30, y, 30, 30}, "choice/next", "Next instruments", rightIcon, start+pageSize < len(list)) {
			d.page++
		}
	}
}

// Keep wheel gestures inside the chooser. Accumulating touchpad deltas
// avoids skipping several pages from a single small movement.
func (c canvas) scrollShelf(b box, d *chooser, last int) {
	before := d.page
	for {
		ev, ok := c.gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -10000, Max: 10000}}, key.Filter{Name: key.NamePageDown}, key.Filter{Name: key.NamePageUp})
		if !ok {
			break
		}
		switch e := ev.(type) {
		case pointer.Event:
			if e.Scroll.Y*d.scroll < 0 {
				d.scroll = 0
			}
			d.scroll += e.Scroll.Y
			if d.scroll >= float32(c.px(28)) {
				d.page++
				d.scroll = 0
			}
			if d.scroll <= -float32(c.px(28)) {
				d.page--
				d.scroll = 0
			}
		case key.Event:
			if e.State != key.Press {
				continue
			}
			if e.Name == key.NamePageUp {
				d.page--
			} else {
				d.page++
			}
		}
	}
	d.page = min(last, max(0, d.page))
	if d.page != before {
		c.gtx.Execute(op.InvalidateCmd{})
	}
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, d)
}

func (c canvas) changeShelf(d *chooser) {
	row, err := c.session.Editor.Selected(d.target)
	if err != nil {
		c.choiceResult(d, err)
		return
	}
	if d.mode == removeSaved {
		if d.saved == nil || c.shelf.Named(d.saved.Name) != d.saved {
			d.message = "Select the saved instrument again."
			return
		}
		c.startShelf(d.saved, nil, false)
		return
	}
	name, err := instrument.Name(d.field.Text())
	if err != nil {
		c.choiceResult(d, err)
		return
	}
	if c.inUse(name, row.Made.ID) && name != row.Name() {
		d.message = "That name is already in this pattern."
		return
	}
	next := row.Made.Clone()
	next.Name = name
	if c.shelf.Named(name) != d.offered {
		d.message = "Review the saved instrument and try again."
		return
	}
	// Match the completion against the revision actually saved, including
	// any linked gesture that finished while the name field was open.
	d.row = row
	c.startShelf(d.offered, next, false)
}

// The file worker keeps the exact selection and shelf entry confirmed in
// this window. A catalogue operation cannot overlap a pattern export.
func (v *View) startShelf(before, next *instrument.Made, reload bool) {
	if v.busy || v.CloseApproved {
		return
	}
	path := v.shelfPath
	v.runJob(fileResult{action: shelfChange, reloaded: reload}, func(r *fileResult) {
		if reload {
			r.shelf, r.err = storage.ReadShelf(path)
		} else {
			r.shelf, r.err = storage.ChangeShelf(path, before, next)
			if next != nil {
				r.renamed = next.Name
				r.summary = "Saved to my instruments · " + next.Name
			} else {
				r.summary = "Removed from my instruments · " + before.Name
			}
		}
	})
}

func (v *View) finishShelf(r fileResult, gtx layout.Context) {
	d := v.chooser
	if r.shelf != nil {
		v.shelf = r.shelf
		v.shelfIssue = ""
		delete(v.alerts, "Instruments")
	}
	if r.err != nil {
		text := storage.Display(r.err.Error())
		if r.reloaded {
			v.shelfIssue = text
		}
		if d != nil {
			d.message = text
			if r.shelf != nil {
				d.mode = useSaved
				d.saved = nil
			}
		} else {
			v.alerts.post("Instruments", failure, text)
		}
		return
	}
	if r.reloaded {
		if d != nil {
			d.message = ""
			d.page = 0
		}
		return
	}
	if d != nil && r.renamed != "" && d.row.Name() != r.renamed {
		e := v.session.Editor
		if row, err := e.Selected(d.target); err == nil && row.Made == d.row.Made {
			_ = e.EditInstrument(d.target, func(m *instrument.Made, _ *instrument.Preset) error { m.Name = r.renamed; return nil })
		}
	}
	v.chooser = nil
	v.alerts.post("Action", information, r.summary)
	gtx.Execute(key.FocusCmd{})
	gtx.Execute(op.InvalidateCmd{})
}
