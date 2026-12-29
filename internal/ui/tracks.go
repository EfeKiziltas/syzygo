package ui

import (
	"fmt"
	"math"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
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

const columnHeight = 38
const addTrackHeight = 49
const notationHeight = 22

func (c canvas) columns(g geometry) int {
	h := columnHeight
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
	history  textHistory
	keyHover hoverArea
	last     string
	openedBy string
	making   bool
	labels   rowLabels
}

// Targets follow a track ID. Spoken positions follow its current row.
// Keep just the last wording for each step, including the hover hint.
type rowLabels struct {
	id, name string
	position int
	cell     music.Cell
	pads     []padLabel
}

type padLabel struct {
	step                  music.Step
	target, title, action string
}

func (l *rowLabels) update(position int, cell music.Cell) {
	if l.position == position && l.cell == cell {
		return
	}
	l.cell = cell
	if l.position != position {
		l.position = position
		l.name = fmt.Sprintf("Track %d ", position)
		clear(l.pads)
	}
	if extra := len(cell) - len(l.pads); extra > 0 {
		l.pads = append(l.pads, make([]padLabel, extra)...)
	}
	for i := range len(cell) {
		pad := &l.pads[i]
		if pad.step == cell.At(i) {
			continue
		}
		if pad.target == "" {
			pad.target = fmt.Sprintf("%sstep%d", l.id, i)
		}
		pad.step = cell.At(i)
		pad.title = fmt.Sprintf("%sstep %d: %s", l.name, i+1, pad.step.Name())
		pad.action = pad.title + " · Change to " + pad.step.Next().Name()
	}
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

func (g geometry) pads(t document.Track, bpm int) (advance, pitch, gap, perLine, height int) {
	advance, pitch, gap = g.spacing(t, bpm)
	perLine = max(1, (g.length-g.pattern-7)/advance)
	lines := (len(t.Cell) + perLine - 1) / perLine
	return advance, pitch, gap, perLine, g.row + (lines-1)*pitch
}

func (c canvas) track(g geometry, p document.Pattern, i int) int {
	t := p.Tracks[i]
	w := c.row(t.ID)
	w.labels.update(i+1, t.Cell)
	id, name := w.labels.id, w.labels.name
	advance, pitch, gap, perLine, h := g.pads(t, p.BPM)
	mid := g.row / 2
	tint := trackTint(t)
	if !p.Audible(i) {
		tint = alpha(tint, 110)
	}
	c.grip(g, t.ID, i, id, name)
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
	sound := id + "sound"
	selectSound, _ := c.target(info, sound, name+t.Name()+" · "+label+" · "+techniqueLabel(t), true, semantic.Button, c.inspector == t.ID)
	size := min(19, max(15, c.width/70))
	c.text(box{labelX, mid - 25, labelW, 27}, t.Name(), size, font.Bold, foreground, layout.W)
	arrowX := labelX + min(labelW-16, len(t.Name())*(size/2+1)+7)
	if labelW > 88 {
		c.icon(box{arrowX, mid - 24, 17, 26}, downIcon, 18, foreground)
	}
	c.label(box{labelX, mid + 1, labelW, 23}, label, min(14, max(11, c.width/85)), grey)
	if c.controls[sound].Hovered() {
		c.hint(info, sound, t.Name()+" · "+label)
	}

	step := -1
	if c.session.WantPlay && c.state.Playing && c.state.Position.CountLeft == 0 {
		for j, part := range c.state.Plan.Parts {
			if part.ID == uint64(t.ID) {
				pos := c.state.Position.Lanes[j]
				step = part.Grid.StepAt(pos) % len(part.Cell)
				break
			}
		}
	}
	for j := range len(t.Cell) {
		b := box{g.pattern + j%perLine*advance, mid - (pitch-gap)/2 + j/perLine*pitch, advance - gap, pitch - gap}
		c.pad(b, t.ID, j, w.labels.pads[j], tint, j == step)
	}

	editor, trackID := c.session.Editor, t.ID
	change := func(fn func(*document.Track)) { editor.EditTrack(trackID, fn) }
	lenBox := box{g.length, mid - 15, g.rate - g.length - 14, 30}
	if t.Grid.Tuplet {
		c.centreLabel(box{g.length - 3, mid - 34, g.mix - g.length, 18}, "Repeats after "+countLabel(len(t.Cell), "step"), 11, grey)
	}
	c.stepper(lenBox, id+"length", name+"length", plain, integer{len(t.Cell), 1, music.MaxSteps, func(n int) {
		change(func(t *document.Track) { t.SetCell(t.Cell.Resize(n)) })
	}})
	rateBox := box{g.rate, mid - 15, g.mix - g.rate - 14, 30}
	grid := t.Grid.String()
	duration := name + "step duration " + grid
	own := ""
	if t.OwnBPM != 0 {
		own = fmt.Sprintf("%d BPM", t.OwnBPM)
		duration += " · Own tempo " + own
	}
	rate, _ := c.hit(rateBox, id+"rate", duration, true)
	c.fill(rateBox, 5, buttonBase)
	c.stroke(rateBox, 5, edge)
	c.centreLabel(box{rateBox.x + 1, rateBox.y, rateBox.w - 14, 30}, grid, 13, foreground)
	c.icon(box{rateBox.x + rateBox.w - 17, rateBox.y, 16, 30}, downIcon, 15, grey)
	if own != "" {
		c.centreLabel(box{rateBox.x, mid + 15, rateBox.w, 18}, own, 11, tint)
	}

	bw := min(30, max(25, c.width/39))
	mute, solo := box{g.mix, mid - bw/2, bw, bw}, box{g.mix + bw + 7, mid - bw/2, bw, bw}
	if c.selectable(mute, id+"mute", "M", name+"mute", t.Muted, warning, semantic.CheckBox) {
		change(func(t *document.Track) { t.Muted = !t.Muted })
	}
	if c.selectable(solo, id+"solo", "S", name+"solo", t.Solo, gold, semantic.CheckBox) {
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
	c.fader(box{x, mid - 15, volumeEnd - x, 30}, box{volumeEnd + 1, mid - 16, c.width - volumeEnd - 40, 32},
		id+"volume", name+"volume", volume, tint, percent)
	settings := "settings"
	if t.EQ != [3]int{} {
		settings = "settings · EQ active"
		c.centreLabel(box{c.width - 39, mid + 11, 34, 19}, "EQ", 11, tint)
	}
	more := c.iconButton(box{c.width - 36, mid - 16, 28, 32}, id+"edit", name+settings, moreIcon, true)
	if more || selectSound || rate {
		if c.inspector == t.ID {
			c.inspector = 0
			c.endTyping(w)
		} else {
			c.inspector = t.ID
			c.reveal = t.ID
			switch {
			case more:
				w.openedBy = id + "edit"
			case selectSound:
				w.openedBy = sound
			case rate:
				w.openedBy = id + "rate"
			}
		}
		c.gtx.Execute(op.InvalidateCmd{})
	}
	if c.inspector == t.ID {
		h += c.inspect(h, t, w, id, name)
	} else if t.Error != "" {
		c.notationInfo(box{g.pattern, h - 6, c.width - g.pattern - 15, 22}, id, name, t.Error)
		h += notationHeight
	}
	if w.making && t.Made != nil {
		h += c.maker(h, t, w, id+"make/", name)
	}
	c.line(g.left, h-1, c.width-g.left, h, border)
	return h
}

func (c canvas) pad(b box, id document.ID, i int, label padLabel, col ink, current bool) {
	s, target := label.step, label.target
	click, clear := c.target(b, target, label.action, true, semantic.Button, s != music.Rest)
	if click || clear {
		c.session.Editor.EditTrack(id, func(row *document.Track) {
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
		c.stroke(b.inset(-2), r+1, foreground)
		c.stroke(b.inset(-1), r+1, foreground)
	}
	switch s {
	case music.Rest:
		c.gradient(b, r, padTop, raised)
		c.stroke(b, r, padEdge)
		c.dot(b.centre(), b.mid(), max(3, b.h/13), subdued)
	case music.Ghost:
		c.fill(b, r, alpha(col, 45))
		c.stroke(b, r, col)
		c.cross(b, max(3, b.h/12), 2, col)
	case music.Stroke:
		c.fill(b, r, col)
		c.cross(b, max(3, b.h/10), max(2, b.h/17), onAccent)
	case music.Accent:
		c.fill(b, r, col)
		c.cross(b, max(5, b.h/6), max(3, b.h/10), onAccent)
	}
	if c.controls[target].Hovered() {
		c.stroke(b, r, foreground)
	}
	if c.gtx.Focused(&c.controls[target].Clickable) {
		c.stroke(b.inset(2), max(2, r-2), onAccent)
		c.stroke(b.inset(3), max(2, r-3), mint)
	}
	c.hint(b, target, label.title)
}

func (c canvas) addTrack() int {
	h := addTrackHeight
	b := box{18, 7, 125, 35}
	allowed := len(c.session.Editor.Pattern().Tracks) < document.MaxTracks
	clicked, _ := c.hit(b, "add", "Add track", allowed)
	if clicked && c.session.Editor.Add(c.session.Kit) {
		c.gtx.Execute(op.InvalidateCmd{})
	}
	col := foreground
	if !allowed {
		col = soft
	} else if c.controls["add"].Hovered() {
		col = mint
	}
	c.icon(box{b.x, 0, 23, h}, addIcon, 21, col)
	c.text(box{b.x + 30, 0, 98, h}, "Add track", 15, font.Medium, col, layout.W)
	newBox := box{153, 7, 155, 35}
	if clicked, _ := c.hit(newBox, "newInstrument", "New instrument", allowed); clicked {
		c.command(MenuAction{Name: "new"})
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
		w.labels.id = fmt.Sprintf("%d/", id)
		w.notation.SingleLine = true
		w.notation.MaxLen = 256
		v.rows[id] = w
	}
	return w
}
