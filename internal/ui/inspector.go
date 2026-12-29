package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func (c canvas) inspectorGrid(t document.Track, n int) (per int, hats bool, lines, height int) {
	per = min(n, max(1, (c.width-136)/135))
	hats = t.Made == nil && t.Sound.Family == instrument.HiHat
	if hats {
		per = 3
	}
	lines = (n + per - 1) / per
	height = 283 + lines*35
	if t.Grid.Tuplet {
		height += 40
	}
	return
}

var rateChoices = [...]struct {
	label string
	grid  music.Grid
}{
	{music.Quarter.String(), music.Quarter},
	{music.Eighth.String(), music.Eighth},
	{music.Triplet.String(), music.Triplet},
	{music.Sixteenth.String(), music.Sixteenth},
	{"Tuplet", music.DefaultTuplet},
}

// Changing the grid affects both the pads and the height of the inspector.
// Retire the old tempo or tuplet fields before a queued adjustment can
// write into the new rhythm.
func (c canvas) readRate() {
	track := c.inspector
	row := c.rows[track]
	if row == nil {
		return
	}
	id, e := row.labels.id, c.session.Editor
	for _, choice := range rateChoices {
		if c.takeClick(c.controls[id+choice.label]) {
			e.EditTrack(track, func(t *document.Track) {
				if !t.Grid.Tuplet || !choice.grid.Tuplet {
					t.Grid = choice.grid
				}
			})
		}
	}
	if c.takeClick(c.controls[id+"own"]) {
		master := e.Pattern().BPM
		e.EditTrack(track, func(t *document.Track) {
			if t.OwnBPM == 0 {
				t.OwnBPM = master
			} else {
				t.OwnBPM = 0
			}
		})
	}
}

func (c canvas) inspect(y int, t document.Track, w *rowState, id, name string) int {
	c.panel.settings = t.ID
	editor, trackID := c.session.Editor, t.ID
	change := func(edit func(*document.Track)) { editor.EditTrack(trackID, edit) }
	f := t.Sound.Family
	tint := trackTint(t)
	sounds := t.Sounds(c.session.Kit)
	per, hats, lines, height := c.inspectorGrid(t, len(sounds))
	c.fill(box{14, y, c.width - 28, height - 8}, 8, panel)
	c.fill(box{14, y + 5, 3, height - 18}, 1, tint)
	c.label(box{31, y + 8, 78, 32}, "Instrument", 13, grey)
	x := 116
	switched := false
	for _, family := range instrument.Families {
		b := box{x, y + 10, 80, 28}
		if c.choices(id+"family").chip(b, id+string(family), family.Name(), name+family.Name(), t.Made == nil && f == family, colour(family)) && (t.Made != nil || f != family) {
			change(func(t *document.Track) { t.Switch(c.session.Kit[family][0]) })
			c.hearChange(t)
			// The sound buttons below still describe the previous family.
			// A queued click on one of them must not undo the switch.
			switched = true
		}
		x += 87
	}
	if c.iconButton(box{c.width - 99, y + 8, 32, 32}, id+"remove", name+"remove", trashIcon, true) {
		c.endTyping(w)
		editor.Remove(t.ID)
		// Its stable ID can become visible again on Undo. Opening another
		// inspector meanwhile takes precedence.
		return height
	}
	if c.iconButton(box{c.width - 57, y + 8, 32, 32}, id+"close", "Close track settings", closeIcon, true) {
		c.endTyping(w)
		c.inspector = 0
		// The nearest control can be a volume field at narrow widths.
		// Return to the opener by track identity, even after a move.
		if opener := c.controls[w.openedBy]; opener != nil && !c.nav.pointer {
			c.nav.restore = focusSite{tag: &opener.Clickable, id: w.openedBy}
		}
	}

	yy := y + 46
	c.label(box{31, yy, 75, 29}, "Sound", 13, grey)
	left := 116
	if hats {
		left = 181
		for i, area := range []string{"Bow", "Edge", "Bell", "Pedal"} {
			c.label(box{116, yy + i*35, 61, 28}, area, 13, grey)
		}
	}
	choiceWidth := min(180, (c.width-left-28)/per)
	for i, p := range sounds {
		b := box{left + i%per*choiceWidth, yy + i/per*35, choiceWidth - 7, 28}
		label := p.Label
		if hats {
			label = p.Name
			if _, stroke, ok := strings.Cut(p.Label, " · "); ok {
				label = stroke
			}
		}
		tag := fmt.Sprintf("%spreset%d", id, i)
		if t.Made != nil {
			tag = fmt.Sprintf("%svoice%d", id, p.ID)
		}
		picker := c.choices(id + "voice")
		if t.Made == nil {
			picker = picker.bound(p)
		}
		if picker.chip(b, tag, label, name+p.Label, t.File == "" && t.Sound == p, tint) && !switched {
			change(func(t *document.Track) { t.Select(p) })
			c.hearChange(t)
		}
	}

	yy += lines*35 + 4
	c.label(box{31, yy, 75, 29}, "Rate", 13, grey)
	for i, choice := range rateChoices {
		label, g := choice.label, choice.grid
		b := box{116 + i*68, yy, 61, 28}
		c.choices(id+"grid").chip(b, id+label, label, name+label, t.Grid == g || t.Grid.Tuplet && g.Tuplet, tint)
	}
	c.selectable(box{476, yy, 105, 28}, id+"own", "Own tempo", name+"own tempo", t.OwnBPM != 0, tint, semantic.CheckBox)
	if t.OwnBPM != 0 {
		c.stepper(box{590, yy, 110, 28}, id+"bpm", name+"tempo in BPM", plain, integer{t.OwnBPM, music.MinBPM, music.MaxBPM, func(n int) {
			change(func(t *document.Track) { t.OwnBPM = n })
		}})
		c.label(box{711, yy, 45, 28}, "BPM", 13, grey)
	}
	yy += 38
	if t.Grid.Tuplet {
		c.stepper(box{116, yy, 96, 28}, id+"tsteps", name+"tuplet steps", spacing, integer{t.Grid.Steps, 1, 32, func(n int) {
			change(func(t *document.Track) { t.Grid.Steps = n })
		}})
		c.label(box{224, yy, 83, 28}, "steps over", 13, grey)
		c.stepper(box{308, yy, 96, 28}, id+"tbeats", name+"tuplet beats", spacing, integer{t.Grid.Beats, 1, 32, func(n int) {
			change(func(t *document.Track) { t.Grid.Beats = n })
		}})
		c.label(box{414, yy, 366, 28}, "beats   ·   Spacing only. Set the repeat length above.", 13, grey)
		yy += 40
	}
	c.label(box{31, yy, 82, 30}, "Notation", 13, grey)
	c.notation(box{116, yy, 273, 30}, w, t, name)
	c.label(box{416, yy, 50, 30}, "Limb", 13, grey)
	options, span := 3, 102
	if t.Sound.Stroke == "" {
		options = 5
		span = min(95, (c.width-486)/5)
	}
	for i := range options {
		which := instrument.Limb(i)
		if i != 0 && !t.Sound.Limb.Hand() {
			which += 2
		}
		label := which.String()
		if i == 0 && !t.Sound.Limb.Hand() {
			label = "Auto"
		}
		text := label
		if span < 90 {
			text = which.Code()
			if i == 0 {
				text = "Auto"
			}
		}
		if c.choices(id+"limb").chip(box{466 + i*span, yy, span - 6, 28}, id+"limb"+label, text, name+label, t.Pin == which, tint) {
			change(func(t *document.Track) { t.Pin = which })
		}
	}
	yy += 31
	c.notationInfo(box{116, yy, c.width - 303, 21}, id, name, t.Error)
	if !t.Grid.Tuplet {
		c.label(box{c.width - 190, yy, 166, 21}, "Repeats after "+countLabel(len(t.Cell), "step"), 12, grey)
	}
	c.equalizer(yy+25, t.ID)
	c.sampleControls(yy+69, t, id, name, tint)
	c.instrumentControls(yy+108, t, w, id, name, tint)
	return height
}

func (c canvas) endTyping(r *rowState) {
	if c.gtx.Focused(&r.notation) {
		c.endEdit()
		c.gtx.Execute(key.FocusCmd{})
	}
}

func (r *rowState) syncNotation(value string, keepLayout bool) {
	if value == r.last && len(r.history.entries) > 0 {
		return
	}
	// A document edit replaces this field's history. Release the Gio
	// buffer too, unless the pending click needs its text layout.
	if !keepLayout || len(r.history.entries) == 0 {
		r.notation = widget.Editor{SingleLine: true, MaxLen: document.MaxDraftRunes}
	}
	r.last = value
	r.history.open(&r.notation, value)
}

func (c canvas) notation(b box, r *rowState, t document.Track, name string) {
	field := &r.notation
	r.syncNotation(t.Notation(), false)
	help := music.SpokenNotationKey
	if t.Error != "" && c.access != nil {
		help = t.Error + " " + help
	}
	c.editBox(b, field, name+"notation", help, t.Error != "")
	c.trackHover(b, &r.keyHover)
	if r.keyHover.inside && c.gtx.Enabled() {
		// Keep the notation key above the field and the diagnostic below it.
		c.tooltip(box{b.x, b.y - 39, b.w, 28}, music.NotationKey)
	}
}

func (c canvas) notationInfo(b box, id, name, issue string) {
	if issue == "" {
		c.label(b, music.NotationKey, 12, grey)
		return
	}
	c.label(b, issue, 12, warning)
	if c.access != nil {
		c.expose(id+"notationIssue", b, AccessItem{Role: "text", Label: name + "notation · " + issue})
	}
}

func (c canvas) editorStyle(field *widget.Editor) material.EditorStyle {
	style := material.Editor(c.theme, field, "")
	style.TextSize = unit.Sp(14)
	style.Font.Weight = font.Medium
	return style
}

func (c canvas) editBox(b box, field *widget.Editor, name, help string, invalid bool) {
	c.register(field, "", b, false)
	if c.nav.restore.tag == field && !c.nav.pointer {
		// Restore the selection to the desktop before the field lays
		// out. The first keystroke after Cancel can arrive immediately.
		c.gtx.Execute(key.FocusCmd{Tag: field})
	}
	col := edge
	if c.gtx.Focused(field) {
		col = mint
		c.typing = true
	}
	if invalid {
		col = warning
	}
	c.fill(b, 5, fieldSurface)
	c.stroke(b, 5, col)
	padding := min(8, max(2, (b.w-28)/2))
	inner := box{b.x + padding, b.y, b.w - 2*padding, b.h}
	if c.gtx.Enabled() {
		// Observe the order of presses on the line and in its padding.
		// Gio still owns selection, multiple clicks and dragging.
		defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
		event.Op(c.gtx.Ops, fieldPress{field})
	}
	c.fieldMargins(b, inner, field)
	c.at(inner, func(gtx layout.Context) {
		defer clip.Rect(image.Rectangle{Max: gtx.Constraints.Min}).Push(gtx.Ops).Pop()
		semantic.Editor.Add(gtx.Ops)
		semantic.LabelOp(name).Add(gtx.Ops)
		semantic.DescriptionOp(field.Text()).Add(gtx.Ops)
		semantic.EnabledOp(gtx.Enabled()).Add(gtx.Ops)
		style := c.editorStyle(field)
		layout.W.Layout(gtx, func(ctx layout.Context) layout.Dimensions {
			// W drops the minimum width. Keep the whole line clickable
			// past the last character, including when the field is empty.
			ctx.Constraints.Min = image.Pt(ctx.Constraints.Max.X, 0)
			dims := style.Layout(ctx)
			if c.access != nil && gtx.Enabled() {
				area := c.rect(inner).Sub(c.rect(b).Min)
				origin := area.Min.Add(layout.W.Position(dims.Size, area.Size()))
				value := field.Text()
				c.expose(field, b, AccessItem{
					Role: "editor", Label: name, Value: value, Hint: help, CanPress: true,
					Selection: selection(field),
					Text:      c.access.textLayout(field, value, textView{clip: area, origin: origin, size: gtx.Sp(style.TextSize)}),
				})
			}
			return dims
		})
	})
}

func (c canvas) equalizer(y int, id document.ID) int {
	e := c.session.Editor
	p := e.Pattern()
	eq := p.Master.EQ
	tint := mint
	label := "Master"
	if id != 0 {
		i := p.Index(id)
		if i < 0 {
			return 0
		}
		t := p.Tracks[i]
		tint, eq, label = trackTint(t), t.EQ, fmt.Sprintf("Track %d", i+1)
	} else {
		c.panel.open = &c.masterEQ
		c.fill(box{0, y, c.width, 48}, 0, panel)
	}
	reset := fmt.Sprintf("flat%d", id)
	if c.takeClick(c.controls[reset]) {
		eq = [3]int{}
		if id == 0 {
			e.Change(func(p *document.Pattern) { p.Master.EQ = [3]int{} })
		} else {
			e.EditTrack(id, func(t *document.Track) { t.EQ = [3]int{} })
		}
	}
	c.label(box{31, y, 70, 44}, "EQ", 13, grey)
	width := (c.width - 225) / 3
	for i, band := range []string{"Low", "Mid", "High"} {
		x := 116 + i*width
		c.label(box{x, y, 35, 44}, band, 13, grey)
		key := fmt.Sprintf("%d.eq%d", id, i)
		binding := integer{eq[i], -12, 12, func(n int) {
			if id == 0 {
				e.Change(func(p *document.Pattern) { p.Master.EQ[i] = n })
			} else {
				e.EditTrack(id, func(t *document.Track) { t.EQ[i] = n })
			}
		}}
		c.fader(box{x + 36, y + 7, width - 102, 30}, box{x + width - 59, y + 7, 55, 30},
			key, label+" "+band, binding, tint, decibels)
	}
	c.chip(box{c.width - 95, y + 8, 64, 28}, reset, "Reset", label+" flat EQ", false, mint)
	return 48
}
