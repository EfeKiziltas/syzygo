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
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

var (
	openIcon = newIcon(icons.FileFolderOpen)
	saveIcon = newIcon(icons.ContentSave)
	undoIcon = newIcon(icons.ContentUndo)
	redoIcon = newIcon(icons.ContentRedo)
	playIcon = newIcon(icons.AVPlayArrow)
	stopIcon = newIcon(icons.AVStop)
)

func (c canvas) header() int {
	h, w := 48, c.width
	c.gradient(box{0, 0, w, h}, 0, rgb(0x222326), panel)
	c.orbit(box{17, 7, 48, h - 14})
	c.text(box{73, 0, 110, h}, "Syzygo", 18, font.Bold, white, layout.W)
	title := c.session.Title()
	if c.session.Dirty() {
		title += "  •"
	}
	c.text(box{w/2 - 145, 0, 290, h}, title, 17, font.Bold, white, layout.Center)
	editor := c.session.Editor
	x := w - 260
	if w < 930 {
		x = w - 245
	}
	if c.iconButton(box{x, 8, 32, 32}, "open", "Open pattern", openIcon, !c.busy) {
		c.ask(openFile)
	}
	if c.iconButton(box{x + 36, 8, 32, 32}, "save", "Save pattern", saveIcon, !c.busy) {
		c.saveRequested = true
	}
	if c.iconButton(box{x + 76, 8, 32, 32}, "undo", "Undo", undoIcon, editor.CanUndo()) {
		editor.Undo()
	}
	if c.iconButton(box{x + 112, 8, 32, 32}, "redo", "Redo", redoIcon, editor.CanRedo()) {
		editor.Redo()
	}
	export := box{w - 101, 9, 84, 30}
	click, _ := c.hit(export, "export", "Export WAV, MIDI or SVG overview", !c.busy)
	c.fill(export, 6, button)
	c.stroke(export, 6, edge)
	c.centreLabel(box{export.x + 4, export.y, 56, 30}, "Export", 14, white)
	c.icon(box{w - 43, 9, 22, 30}, downIcon, 18, white)
	if click {
		c.ask(wavFile)
	}
	c.line(0, h-1, w, h, edge)
	return h
}

func (c canvas) transport(y int) int {
	w := c.width
	h := 76
	compact := w < 1050
	if compact {
		h = 68
	}
	mid := y + h/2
	c.gradient(box{0, y, w, h}, 0, rgb(0x111215), rgb(0x17181a))
	c.line(0, y+h-1, w, y+h, border)
	s := c.session
	p := s.Editor.Pattern()
	playWidth := min(148, w/8)
	play := box{16, mid - 21, playWidth, 42}
	label, icon := "Play", playIcon
	if s.WantPlay {
		label, icon = "Stop", stopIcon
	}
	clicked, _ := c.hit(play, "play", label, c.ready)
	if report := c.state.Timing; report.Frames != 0 {
		detail := fmt.Sprintf("%d frames · %.1f ms per buffer", report.Frames, float64(report.Buffer().Microseconds())/1000)
		if report.Measured {
			detail += fmt.Sprintf(" · %.1f ms latency", float64(report.Latency().Microseconds())/1000)
		}
		if report.Underruns > 0 {
			detail += fmt.Sprintf(" · %d underruns", report.Underruns)
		}
		c.hint(play, "play", detail)
	}
	if clicked {
		s.WantPlay = !s.WantPlay
	}
	col := mint
	if !c.ready {
		col = soft
	} else if c.controls["play"].Hovered() {
		col = rgb(0xa6ffdc)
	}
	c.fill(play, 7, col)
	c.icon(box{play.centre() - 36, mid - 16, 26, 32}, icon, 26, dark)
	c.text(box{play.centre() - 9, mid - 20, 58, 40}, label, 18, font.Bold, dark, layout.W)

	gap := max(10, min(24, w/66))
	divider := func(x int) { c.line(x, mid-19, x, mid+19, edge) }
	x := 16 + playWidth + gap
	divider(x)
	x += gap
	c.tempoField(box{x, mid - 21, 58, 42}, p.BPM)
	c.centreLabel(box{x + 58, mid - 20, 35, 40}, "BPM", 13, grey)
	x += 101
	for i, op := range []int{-1, 1} {
		b := box{x + 29*i, mid - 15, 29, 30}
		name, ic := "Slower", minusIcon
		if op == 1 {
			name, ic = "Faster", addIcon
		}
		c.fill(b, 4, button)
		c.stroke(b, 4, edge)
		next := p.BPM + op
		if c.iconButton(b, name, name, ic, next >= music.MinBPM && next <= music.MaxBPM) {
			s.Editor.Change(func(p *document.Pattern) { p.BPM = next })
		}
	}
	x += 58 + gap
	divider(x)
	x += gap
	mw := 148
	if compact {
		mw = 121
	}
	b := box{x, mid - 20, mw, 40}
	on := s.Practice.Enabled
	if click, _ := c.hit(b, "metro", "Metronome", true); click {
		s.Practice.Enabled = !on
	}
	if !compact {
		d := c.drawing(box{x, mid - 15, 23, 30}, grey)
		d.path(4, 17, 50, 33, 1, 47, 1, 61, 50, 17, 50)
		d.path(4, 40, 39, 68, 6)
	}
	c.centreLabel(box{x + mw - 123, mid - 20, 89, 40}, "Metronome", 13, white)
	sw, sx := rgb(0x45474a), x+mw-25
	if on {
		sw, sx = mint, sx+14
	}
	c.fill(box{x + mw - 33, mid - 8, 31, 16}, 8, sw)
	c.dot(sx, mid, 7, white)
	c.hint(b, "metro", "Set a count-in, a click while playing, or both")
	x += mw + gap
	divider(x)
	x += gap
	beatsW := min(170, max(105, w/7))
	c.beats(box{x, mid - 22, beatsW, 44})
	x += beatsW + gap
	divider(x)
	x += gap

	meterWidth := min(108, max(0, (w-830)/4))
	if meterWidth < 50 {
		meterWidth = 0
	}
	right := w - 16 - meterWidth
	if meterWidth != 0 {
		for i := range 12 {
			fill := border
			if float32(i)/12 < c.peak {
				fill = mint
				if i >= 10 {
					fill = warning
				}
			}
			c.fill(box{right + 9 + i*(meterWidth-9)/12, mid - 12, (meterWidth-9)/12 - 2, 24}, 1, fill)
		}
	}
	eq := box{right - 36, mid - 15, 36, 30}
	if c.chip(eq, "master.eq", "EQ", "Master equalizer", c.masterEQ || p.Master.EQ != [3]int{}, mint) {
		c.masterEQ = !c.masterEQ
	}
	c.label(box{x, mid - 18, 54, 36}, "Master", 14, white)
	c.slider(box{x + 56, mid - 15, right - x - 154, 30}, "master.gain", "Master volume", p.Master.Volume, 0, 100, mint, func(n int) {
		s.Editor.Change(func(p *document.Pattern) { p.Master.Volume = n })
	})
	c.text(box{right - 98, mid - 17, 52, 34}, fmt.Sprintf("%d%%", p.Master.Volume), 14, font.Medium, white, layout.E)
	return h
}

// A tempo can be typed during playback. Incomplete values stay local to
// the field, and all valid digits in one edit form a single Undo step.
func (c canvas) tempoField(b box, bpm int) {
	s := c.session
	opened := c.tempo == nil
	if opened {
		label := strconv.Itoa(bpm)
		clicked, _ := c.hit(b, "tempo", "Master tempo "+label+" BPM", true)
		if !clicked {
			c.text(b, label, 27, font.Bold, white, layout.Center)
			c.hint(b, "tempo", "Type a tempo from 20 to 400 BPM")
			return
		}
		c.tempo = &widget.Editor{SingleLine: true, Submit: true, Filter: "0123456789", MaxLen: 3}
		c.tempo.SetText(label)
		c.tempo.SetCaret(0, len(label))
		s.Editor.Begin()
		c.gtx.Execute(key.FocusCmd{Tag: c.tempo})
	}
	field := c.tempo
	finished := !opened && !c.gtx.Focused(field)
	for {
		e, ok := field.Update(c.gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			finished = true
		}
	}
	n, err := strconv.Atoi(field.Text())
	valid := err == nil && n >= music.MinBPM && n <= music.MaxBPM
	if !finished && valid && n != bpm {
		s.Editor.Change(func(p *document.Pattern) { p.BPM = n })
	}
	if finished {
		if c.gtx.Focused(field) {
			if valid && n != bpm {
				s.Editor.Change(func(p *document.Pattern) { p.BPM = n })
			}
			c.gtx.Execute(key.FocusCmd{})
		}
		c.tempo = nil
		s.Editor.End()
		c.gtx.Execute(op.InvalidateCmd{})
	}
	c.editBox(box{b.x, b.y + 4, b.w, b.h - 8}, field, "Master tempo in BPM", !valid)
}

func (c canvas) beats(b box) {
	n := c.session.BarLength()
	position := c.state.Position
	beat := int(position.Beat) % n
	status := fmt.Sprintf("Beat %d", beat+1)
	if position.CountLeft > 0 {
		status = fmt.Sprintf("In %d", position.CountLeft)
	}
	if !c.session.WantPlay {
		beat = -1
		status = "Beat —"
	}
	c.text(box{b.x, b.y, 70, 23}, status, 14, font.Bold, white, layout.W)
	count := min(n, (b.w-65)/11)
	for i := range count {
		col := edge
		if i == beat%max(1, count) {
			col = mint
		}
		c.dot(b.x+b.w-7-(count-1-i)*11, b.y+11, 4, col)
	}
	title, detail := c.session.Realignment()
	link := box{b.x, b.y + 23, b.w, 21}
	if len([]rune(title))*6 > b.w {
		if beats, bars, ok := strings.Cut(title, " · "); ok {
			link.y -= 2
			link.h = 32
			c.underlined(box{link.x, link.y, link.w, 16}, beats)
			c.underlined(box{link.x, link.y + 16, link.w, 16}, bars)
		} else {
			c.underlined(link, title)
		}
	} else {
		c.underlined(link, title)
	}
	if clicked, _ := c.hit(link, "cycle", "Show the overview · "+detail, true); clicked {
		c.folded = false
		c.focusOverview = !c.controls["cycle"].pointerClick(c.gtx.Now)
		c.list.ScrollTo(len(c.session.Editor.Pattern().Tracks) + 2)
		c.gtx.Execute(op.InvalidateCmd{})
	}
	c.hint(link, "cycle", "Show the overview · "+detail)
}

func (c canvas) practice(y int) int {
	p := &c.session.Practice
	c.fill(box{0, y, c.width, 48}, 0, panel)
	c.label(box{18, y, 52, 48}, "Sound", 13, grey)
	sounds := [...]string{"Click", "Wood block", "Beep"}
	if c.chip(box{70, y + 10, 100, 28}, "click.tone", sounds[p.Sound], "Change click sound", false, mint) {
		p.Sound = (p.Sound + 1) % 3
		if c.ready {
			c.session.TestClick()
		}
	}
	c.label(box{188, y, 60, 48}, "Beats/bar", 12, grey)
	p.BeatsPerBar = c.stepper(box{250, y + 10, 82, 28}, "click.bar", "beats per bar", p.BeatsPerBar, 1, 16)
	c.label(box{350, y, 62, 48}, "Count-in", 13, grey)
	if c.chip(box{415, y + 10, 65, 28}, "click.count", [3]string{"Off", "1 bar", "2 bars"}[p.CountBars], "Count-in length", false, mint) {
		p.CountBars = (p.CountBars + 1) % 3
	}
	if c.chip(box{496, y + 10, 125, 28}, "click.play", "While playing", "Click while playing", p.WhilePlaying || p.CountBars == 0, mint) && p.CountBars != 0 {
		p.WhilePlaying = !p.WhilePlaying
	}
	c.slider(box{645, y + 9, c.width - 730, 30}, "click.vol", "Click volume", p.Volume, 0, 100, mint, func(n int) { p.Volume = n })
	c.centreLabel(box{c.width - 80, y, 60, 48}, fmt.Sprintf("%d%%", p.Volume), 13, white)
	c.line(0, y+47, c.width, y+47, border)
	return 48
}
