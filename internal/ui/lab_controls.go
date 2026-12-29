package ui

import (
	"fmt"
	"io"
	"strings"

	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/layout"

	"github.com/EfeKiziltas/syzygo/internal/lab"
)

func (c canvas) labHeader() int {
	const h = 54
	if c.busy {
		c.gtx = c.gtx.Disabled()
	}
	s, w := c.lab.work, c.width
	d := s.Current
	c = c.bound(s.Target())
	c.gradient(box{0, 0, w, h}, 0, raised, panel)
	c.orbit(box{17, 9, 47, h - 18})
	c.text(box{73, 0, 119, h}, "Sound Lab", 19, font.Bold, foreground, layout.W)
	if c.chip(box{198, 11, 77, 32}, "lab/new", "New…", "New instrument", false, mint) {
		c.labCommand(MenuAction{Name: "new"})
	}
	open := "Open…"
	if n := len(s.Parked); n > 0 {
		open = fmt.Sprintf("Open · %d", n)
	}
	if c.chip(box{284, 11, 94, 32}, "lab/open", open, "Open kit, supplied instrument or draft", false, mint) {
		c.labCommand(MenuAction{Name: "open"})
	}
	if c.iconButton(box{387, 10, 34, 34}, "undo", "Undo", undoIcon, d.Editor.CanUndo()) {
		c.labCommand(MenuAction{Name: "undo"})
	}
	if c.iconButton(box{424, 10, 34, 34}, "redo", "Redo", redoIcon, d.Editor.CanRedo()) {
		c.labCommand(MenuAction{Name: "redo"})
	}
	save := "Save to app"
	if d.Family != "" {
		save = "Save to kit"
	}
	if d.Dirty() {
		save += "   •"
	}
	if d.Family == "" && s.Supplied.Named(d.Row().Name()) != nil {
		if c.iconButton(box{w - 323, 10, 34, 34}, "lab/removeApp", "Remove from app", trashIcon, true) {
			c.askLabSave(true)
		}
	}
	if c.chip(box{w - 280, 11, 110, 32}, "lab/code", "Copy code", "Copy selected design as Go code", false, mint) {
		code := lab.Code(d.Row().Sound.Design)
		c.gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(code))})
		c.alerts.post("Copy", information, d.Row().Sound.Name+" copied as Go code.")
	}
	if c.chip(box{w - 159, 11, 142, 32}, "lab/save", save, save, true, mint) {
		c.askLabSave(false)
	}
	c.line(0, h-1, w, h, edge)
	return h
}

func (c canvas) labTransport(y int) int {
	const h = 108
	s, w := c.lab.work, c.width
	c.gradient(box{0, y, w, h}, 0, stripTop, stripBase)
	c.line(0, y+h-1, w, y+h, border)
	menu := c.labMenu()
	label, icon := "Play", playIcon
	if menu.Playing {
		label, icon = "Stop", stopIcon
	}
	play := box{17, y + 14, 105, 38}
	pressed, _ := c.bound(menu.Playing).hit(play, "play", label, menu.Playback)
	tint := mint
	if !menu.Playback {
		tint = soft
	}
	c.fill(play, 7, tint)
	c.icon(box{play.x + 14, play.y + 4, 25, 30}, icon, 23, onAccent)
	c.text(box{play.x + 43, play.y, 59, 38}, label, 17, font.Bold, onAccent, layout.W)
	if pressed {
		c.command(MenuAction{Name: "play"})
	}

	if !c.ready || c.busy {
		c.gtx = c.gtx.Disabled()
	}
	target := s.Target()
	c = c.bound(target)
	if c.chip(box{132, y + 16, 82, 34}, "lab/listen", "Listen", "Listen to one accent", false, mint) && c.canPreview() {
		c.pendingKnob = nil
		c.lab.audio.Listen(s, target)
	}
	c.line(229, y+17, 229, y+49, edge)
	mode := c.choices("backing")
	if mode.chip(box{245, y + 16, 68, 34}, "lab/alone", "Alone", "Play the selected sound alone", !s.Groove, mint) {
		s.Groove = false
	}
	if mode.chip(box{319, y + 16, 107, 34}, "lab/groove", "In the groove", "Play with the starter backing", s.Groove, mint) {
		s.Groove = true
	}

	x := max(446, w-480)
	side := c.choices("comparison")
	if side.chip(box{x, y + 16, 134, 34}, "lab/own", "This instrument", "Compare this instrument", !s.Side.Kit, mint) {
		s.Compare(lab.Comparison{Family: s.Side.Family})
	}
	chosen := c.lab.rival
	if s.Side.Kit {
		chosen = s.Side
		c.lab.rival = chosen
	}
	kit := "Choose kit sound"
	if chosen.Kit && chosen.Slot < len(s.Kit[chosen.Family]) {
		p := s.Kit[chosen.Family][chosen.Slot]
		kit = p.Family.Name() + " · " + p.Label
	} else {
		chosen = lab.Comparison{}
	}
	b := box{x + 140, y + 16, w - x - 193, 34}
	if side.chip(b, "lab/kit", kit, kit, s.Side.Kit, gold) {
		if chosen.Kit && !s.Side.Kit {
			s.Compare(chosen)
		} else {
			c.browse(labCompare, s.Current.Row())
		}
	}
	c.hint(b, "lab/kit", kit)
	if c.iconButton(box{w - 51, y + 16, 34, 34}, "lab/compare", "Choose a kit sound to compare", downIcon, true) {
		c.browse(labCompare, s.Current.Row())
	}

	c.labPart(y + 65)
	heard := s.Heard()
	info := fmt.Sprintf("%s   ·   MIDI %d", heard.Description(), heard.Note)
	if heard.Family != "" {
		c.instrument(box{x, y + 61, 48, 32}, heard.Family, colour(heard.Family))
		x += 56
	}
	c.text(box{x, y + 60, w - x - 17, 34}, info, 14, font.Medium, foreground, layout.W)
	c.expose("heard", box{x, y + 60, w - x - 17, 34}, AccessItem{Role: "text", Label: "Hearing " + info})
	return h
}

func (c canvas) labPart(y int) {
	s := c.lab.work
	cell := lab.Alone
	id := uint64(5)
	if s.Groove {
		p, i := s.Pattern()
		cell, id = p.Tracks[i].Cell, uint64(p.Tracks[i].ID)
	}
	now, first := -1, 0
	if c.state.Playing && c.state.Plan != nil {
		for i, part := range c.state.Plan.Parts {
			if part.ID == id {
				step := part.Grid.StepAt(c.state.Position.Lanes[i])
				now, first = step%16, step/16*16
			}
		}
	}
	for i := range 16 {
		b := box{17 + i*19 + i/4*5, y, 16, 24}
		ink := quietStep
		if i%4 == 0 {
			ink = border
		}
		c.fill(b, 4, ink)
		switch cell[(first+i)%len(cell)] {
		case 'X':
			c.dot(b.centre(), b.mid(), 5, mint)
		case 'x':
			c.dot(b.centre(), b.mid(), 4, foreground)
		case 'g':
			c.dot(b.centre(), b.mid(), 2, grey)
		}
		if i == now {
			c.stroke(b, 4, gold)
		}
	}
	c.label(box{351, y, 78, 24}, "100 BPM", 13, grey)
}

func (c canvas) labHint(y int, kit, locked bool) {
	text := "Save to app adds an editable instrument to More instruments after the next build."
	if kit {
		text = "Choose a matching technique for a new sound. Saving adds it after the released sounds."
		if locked {
			text = "Load knobs keeps the released name, technique and note. Duplicate to add another sound."
		}
	}
	c.label(box{31, y, c.width - 62, 32}, text, 13, grey)
}

func (c canvas) labFixed(b box, text, title string, tint ink) {
	c.text(b, text, 13, font.Medium, tint, layout.W)
	c.expose(title, b, AccessItem{Role: "text", Label: title + " " + text + " (fixed)"})
}
