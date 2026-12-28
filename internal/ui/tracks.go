package ui

import (
	"fmt"
	"math"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

type geometry struct {
	left, pattern, length, rate, mix, row, advance int
}

func (c canvas) geometry() geometry {
	w := c.width
	g := geometry{left: 16, row: max(68, min(90, w/16+7))}
	g.mix = w - min(345, w*24/100) - 12
	g.rate = g.mix - min(105, w/12)
	g.length = g.rate - min(120, w/10)
	g.pattern = min(305, w/5+16)
	g.advance = min(68, (g.length-g.pattern-7)/8)
	return g
}

func (c canvas) columns(g geometry) int {
	h := 38
	c.label(box{g.left + 20, 0, 85, h}, "Track", 14, grey)
	c.label(box{g.pattern, 0, 90, h}, "Pattern", 14, grey)
	c.centreLabel(box{g.length, 0, g.rate - g.length - 14, h}, "Steps", 14, grey)
	c.centreLabel(box{g.rate, 0, g.mix - g.rate - 14, h}, "Rate", 14, grey)
	c.label(box{g.mix, 0, 75, h}, "Mix", 14, grey)
	c.line(g.left, h-1, c.width-g.left, h, border)
	return h
}

type rowState struct {
	notation widget.Editor
	keyHover hoverArea
	last     string
	drag     gesture.Drag
	offset   float32
	moved    int
	making   bool
}

// A pad is a square at the default sixteenth. Spacing follows the effective
// duration, bounded to keep the shortest strokes clickable and the longest
// ones within the row. This is purely a display calculation.
func (g geometry) spacing(t document.Track, master int) (advance, pitch, gap int) {
	duration := t.Grid.Time(1, master, t.OwnBPM).Float64()
	advance = min(2*g.advance, max(26, int(math.Round(float64(g.advance)*4*duration))))
	pitch = min(advance, g.advance)
	gap = max(4, pitch/9)
	return
}

func (c canvas) track(g geometry, p document.Pattern, i int) int {
	t := p.Tracks[i]
	id := fmt.Sprintf("%d/", t.ID)
	name := fmt.Sprintf("Track %d ", i+1)
	w := c.row(t.ID)
	advance, pitch, gap := g.spacing(t, p.BPM)
	perLine := max(1, (g.length-g.pattern-7)/advance)
	lines := (len(t.Cell) + perLine - 1) / perLine
	h := g.row + (lines-1)*pitch
	mid := g.row / 2
	tint := trackTint(t)
	if !p.Audible(i) {
		tint = alpha(tint, 110)
	}
	c.grip(g, w, p, i, id, name)
	artWidth := min(88, g.pattern*32/100)
	art := box{g.left + 17, mid - 29, artWidth, 58}
	c.instrument(art, t.Sound.Family, trackTint(t))
	labelX := art.x + art.w + 12
	if c.width < 1000 {
		labelX -= 8
	}
	labelW := g.pattern - labelX - 5
	info := box{art.x, mid - 28, g.pattern - art.x - 7, 56}
	label := soundLabel(t)
	selectSound, _ := c.target(info, id+"sound", name+t.Name()+" · "+label+" · "+techniqueLabel(t), true, semantic.Button, c.inspector == t.ID)
	size := min(19, max(15, c.width/70))
	c.text(box{labelX, mid - 25, labelW, 27}, t.Name(), size, font.Bold, white, layout.W)
	arrowX := labelX + min(labelW-16, len(t.Name())*(size/2+1)+7)
	if labelW > 88 {
		c.icon(box{arrowX, mid - 24, 17, 26}, downIcon, 18, white)
	}
	c.label(box{labelX, mid + 1, labelW, 23}, label, min(14, max(11, c.width/85)), grey)
	c.hint(info, id+"sound", t.Name()+" · "+label)

	step := -1
	if c.session.WantPlay && c.state.Playing && c.state.Position.CountLeft == 0 {
		for j, part := range c.state.Plan.Parts {
			if part.ID == uint64(t.ID) {
				pos := c.state.Position.Lanes[j]
				step = int(math.Floor(pos*float64(part.Grid.Steps)/float64(part.Grid.Beats))) % len(part.Cell)
				break
			}
		}
	}
	for j := range len(t.Cell) {
		b := box{g.pattern + j%perLine*advance, mid - (pitch-gap)/2 + j/perLine*pitch, advance - gap, pitch - gap}
		c.pad(b, t, j, id, name, tint, j == step)
	}

	editor := c.session.Editor
	change := func(fn func(*document.Track)) { editor.EditTrack(t.ID, fn) }
	lenBox := box{g.length, mid - 15, g.rate - g.length - 14, 30}
	if t.Grid.Tuplet {
		c.centreLabel(box{g.length - 3, mid - 34, g.mix - g.length, 18}, "Repeats after "+countLabel(len(t.Cell), "step"), 11, grey)
	}
	c.stepper(lenBox, id+"length", name+"length", plain, integer{len(t.Cell), 1, music.MaxSteps, func(n int) {
		change(func(t *document.Track) { t.SetCell(t.Cell.Resize(n)) })
	}})
	rateBox := box{g.rate, mid - 15, g.mix - g.rate - 14, 30}
	rate, _ := c.hit(rateBox, id+"rate", name+"step duration "+t.Grid.String(), true)
	c.fill(rateBox, 5, rgb(0x202124))
	c.stroke(rateBox, 5, edge)
	c.centreLabel(box{rateBox.x + 1, rateBox.y, rateBox.w - 14, 30}, t.Grid.String(), 13, white)
	c.icon(box{rateBox.x + rateBox.w - 17, rateBox.y, 16, 30}, downIcon, 15, grey)
	if t.OwnBPM != 0 {
		c.centreLabel(box{rateBox.x, mid + 15, rateBox.w, 18}, fmt.Sprintf("%d BPM", t.OwnBPM), 11, tint)
	}

	bw := min(30, max(25, c.width/39))
	mute, solo := box{g.mix, mid - bw/2, bw, bw}, box{g.mix + bw + 7, mid - bw/2, bw, bw}
	if c.selectable(mute, id+"mute", "M", name+"mute", t.Muted, warning, semantic.CheckBox) {
		change(func(t *document.Track) { t.Muted = !t.Muted })
	}
	if c.selectable(solo, id+"solo", "S", name+"solo", t.Solo, rgb(0xffcc66), semantic.CheckBox) {
		change(func(t *document.Track) { t.Solo = !t.Solo })
	}
	c.hint(mute, id+"mute", "Mute this track")
	c.hint(solo, id+"solo", "Solo: hear only the soloed tracks")
	x := solo.x + bw + 12
	volumeEnd := c.width - 92
	if c.width < 1000 {
		volumeEnd += 10
	}
	volume := integer{t.Volume, 0, 100, func(n int) { change(func(t *document.Track) { t.Volume = n }) }}
	c.slider(box{x, mid - 15, volumeEnd - x, 30}, id+"volume", name+"volume", t.Volume, 0, 100, tint, volume.set)
	c.amount(box{volumeEnd + 1, mid - 16, c.width - volumeEnd - 40, 32}, id+"volume/value", name+"volume", percent, volume)
	more := c.iconButton(box{c.width - 36, mid - 16, 28, 32}, id+"edit", name+"settings", moreIcon, true)
	if t.EQ != [3]int{} {
		c.centreLabel(box{c.width - 39, mid + 11, 34, 19}, "EQ", 11, tint)
	}
	if more || selectSound || rate {
		if c.inspector == t.ID {
			c.inspector = 0
			c.endTyping(w)
		} else {
			c.inspector = t.ID
			c.reveal = t.ID
		}
		c.gtx.Execute(op.InvalidateCmd{})
	}
	if c.inspector == t.ID {
		h += c.inspect(h, t, w, id, name)
	} else if t.Error != "" {
		c.label(box{g.pattern, h - 6, c.width - g.pattern - 15, 22}, t.Error, 12, warning)
		h += 22
	}
	if w.making && t.Made != nil {
		h += c.maker(h, t, w, id+"make/", name)
	}
	c.line(g.left, h-1, c.width-g.left, h, border)
	return h
}

func (c canvas) pad(b box, t document.Track, i int, id, name string, col ink, current bool) {
	s := t.Cell.At(i)
	target := fmt.Sprintf("%sstep%d", id, i)
	title := fmt.Sprintf("%sstep %d: %s", name, i+1, s.Name())
	click, clear := c.target(b, target, title+" · Change to "+s.Next().Name(), true, semantic.Button, s != music.Rest)
	if click || clear {
		c.session.Editor.EditTrack(t.ID, func(row *document.Track) {
			if i >= len(row.Cell) {
				return
			}
			next := row.Cell.At(i).Next()
			if clear {
				next = music.Rest
			}
			row.SetCell(row.Cell.Set(i, next))
		})
	}
	r := min(7, b.h/6)
	if current {
		c.stroke(b.inset(-2), r+1, white)
		c.stroke(b.inset(-1), r+1, white)
	}
	switch s {
	case music.Rest:
		c.gradient(b, r, rgb(0x292a2d), rgb(0x222326))
		c.stroke(b, r, rgb(0x4b4d51))
		c.dot(b.centre(), b.mid(), max(3, b.h/13), rgb(0x64666a))
	case music.Ghost:
		c.fill(b, r, alpha(col, 45))
		c.stroke(b, r, col)
		c.cross(b, max(3, b.h/12), 2, col)
	case music.Stroke:
		c.fill(b, r, col)
		c.cross(b, max(3, b.h/10), max(2, b.h/17), dark)
	case music.Accent:
		c.fill(b, r, col)
		c.cross(b, max(5, b.h/6), max(3, b.h/10), dark)
	}
	if c.controls[target].Hovered() {
		c.stroke(b, r, white)
	}
	if c.gtx.Focused(&c.controls[target].Clickable) {
		c.stroke(b.inset(2), max(2, r-2), dark)
		c.stroke(b.inset(3), max(2, r-3), mint)
	}
	c.hint(b, target, title)
}

// The grip also supports one move per arrow press when focused.
func (c canvas) grip(g geometry, r *rowState, p document.Pattern, i int, id, name string) {
	b := box{g.left - 5, g.row/2 - 19, 19, 38}
	target := id + "grip"
	c.hit(b, target, name+"move", true)
	for row := range 3 {
		for col := range 2 {
			c.dot(b.x+5+col*7, b.y+11+row*8, 1, grey)
		}
	}
	tag := &c.controls[target].Clickable
	for {
		ev, ok := c.gtx.Event(key.Filter{Focus: tag, Name: key.NameUpArrow}, key.Filter{Focus: tag, Name: key.NameDownArrow})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			next := i + 1
			if k.Name == key.NameUpArrow {
				next = i - 1
			}
			c.session.Editor.Move(p.Tracks[i].ID, next)
		}
	}
	for {
		e, ok := r.drag.Update(c.gtx.Metric, c.gtx.Source, gesture.Vertical)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			r.offset = e.Position.Y
			r.moved = 0
		case pointer.Drag:
			r.moved = int(math.Round(float64((e.Position.Y - r.offset) / float32(c.px(g.row)))))
		case pointer.Cancel:
			r.moved = 0
		case pointer.Release:
			next := min(len(p.Tracks)-1, max(0, i+r.moved))
			c.session.Editor.Move(p.Tracks[i].ID, next)
			r.moved = 0
		}
	}
	area := c.rect(b)
	stack := clip.Rect(area).Push(c.gtx.Ops)
	pointer.CursorGrab.Add(c.gtx.Ops)
	pass := pointer.PassOp{}.Push(c.gtx.Ops)
	r.drag.Add(c.gtx.Ops)
	pass.Pop()
	stack.Pop()
	if r.moved != 0 {
		y := min(len(p.Tracks)-1-i, max(-i, r.moved)) * g.row
		if r.moved > 0 {
			y += g.row
		}
		c.fill(box{g.left, y - 1, c.width - 2*g.left, 2}, 1, mint)
	}
}

func (c canvas) addTrack() int {
	h := 49
	b := box{18, 7, 125, 35}
	allowed := len(c.session.Editor.Pattern().Tracks) < document.MaxTracks
	clicked, _ := c.hit(b, "add", "Add track", allowed)
	if clicked && c.session.Editor.Add(c.session.Kit) {
		c.gtx.Execute(op.InvalidateCmd{})
	}
	col := white
	if !allowed {
		col = soft
	} else if c.controls["add"].Hovered() {
		col = mint
	}
	c.icon(box{b.x, 0, 23, h}, addIcon, 21, col)
	c.text(box{b.x + 30, 0, 98, h}, "Add track", 15, font.Medium, col, layout.W)
	newBox := box{153, 7, 155, 35}
	if clicked, _ := c.hit(newBox, "newInstrument", "New instrument", allowed); clicked {
		c.browse(newInstrument, document.Track{})
	}
	c.icon(box{newBox.x, 0, 23, h}, addIcon, 21, col)
	c.text(box{newBox.x + 30, 0, 128, h}, "New instrument", 15, font.Medium, col, layout.W)
	c.line(0, h-1, c.width, h, edge)
	return h
}

func (v *View) row(id document.ID) *rowState {
	w := v.rows[id]
	if w == nil {
		w = &rowState{}
		w.notation.SingleLine = true
		w.notation.MaxLen = 256
		v.rows[id] = w
	}
	return w
}
