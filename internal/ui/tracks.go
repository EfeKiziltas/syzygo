package ui

import (
	"fmt"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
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
	art      padArt
	notation widget.Editor
	history  textHistory
	keyHover hoverArea
	last     string
	openedBy string
	making   bool
	labels   rowLabels
}

// Targets follow a track ID. Spoken positions follow its current row.
// Keep only the current wording and the inputs that determine it.
// The sound name, EQ indicator and volume can change independently.
type rowLabels struct {
	id, name        string
	position, total int

	cell music.Cell
	pads []padLabel

	grid                       music.Grid
	bpm                        int
	spacing, ownTempo, repeats string

	preset                                  *instrument.Preset
	instrument, file, sound, soundTitle     string
	soundID                                 string
	rate                                    controlLabel
	grip, mute, solo, settings              controlLabel
	length                                  stepperLabels
	volume                                  faderLabels
	positionName, positionValue, eqSettings string
}

func (l *rowLabels) update(position int, t document.Track) {
	moved := l.position != position
	if moved {
		l.moveTo(position)
	}
	// Published presets are immutable. Recheck the instrument name
	// and recording too, since either can change without a new preset.
	if moved || t.Sound != l.preset || t.Name() != l.instrument || t.File != l.file {
		l.preset, l.instrument, l.file = t.Sound, t.Name(), t.File
		l.sound = soundLabel(t)
		l.soundTitle = l.name + l.instrument + " · " + l.sound + " · " + techniqueLabel(t)
	}
	if moved || l.grid != t.Grid || l.bpm != t.OwnBPM || len(l.cell) != len(t.Cell) {
		l.setTiming(t.Grid, t.OwnBPM, len(t.Cell))
	}
	if moved || l.cell != t.Cell {
		l.setSteps(t.Cell)
	}
}

func (l *rowLabels) moveTo(position int) {
	l.position = position
	l.total = 0
	l.name = fmt.Sprintf("Track %d ", position)
	label := func(key, title string) controlLabel { return controlLabel{l.id + key, l.name + title} }
	l.soundID, l.rate.id = l.id+"sound", l.id+"rate"
	l.grip = label("grip", "move · Drag or use the up and down arrow keys")
	l.positionName = l.name + "position"
	l.mute = label("mute", "mute")
	l.solo = label("solo", "solo")
	l.volume = faderText(l.id+"volume", l.name+"volume")
	l.length = stepperText(l.id+"length", l.name+"length")
	l.settings = label("edit", "settings")
	l.eqSettings = l.settings.name + " · EQ active"
	clear(l.pads)
}

func (l *rowLabels) setTiming(grid music.Grid, bpm, steps int) {
	l.grid, l.bpm = grid, bpm
	l.spacing = grid.String()
	l.ownTempo, l.repeats = "", ""
	duration := l.spacing
	if grid.Tuplet {
		l.repeats = "Repeats after " + countLabel(steps, "step")
		duration = "· " + countLabel(grid.Steps, "step") + " over " + countLabel(grid.Beats, "beat") + " · " + l.repeats
	}
	l.rate.name = l.name + "step duration " + duration
	if bpm != 0 {
		l.ownTempo = fmt.Sprintf("%d BPM", bpm)
		l.rate.name += " · Own tempo " + l.ownTempo
	}
}

type padLabel struct {
	step                  music.Step
	target, title, action string
}

func (l *rowLabels) setSteps(cell music.Cell) {
	l.cell = cell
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

func (c canvas) trackTitle(b box, name string, size int) {
	// Reserve room for the arrow before Gio shortens the name. Use
	// the width of the same line we drew, including any ellipsis.
	const arrow, gap = 17, 3
	showArrow := b.w > 88
	if showArrow {
		b.w -= arrow + gap
	}
	pixels := c.text(b, name, size, font.Bold, foreground, layout.W)
	if showArrow {
		x := b.x + min(b.w, c.dp(pixels)) + gap
		c.icon(box{x, b.y + 1, arrow, b.h - 1}, downIcon, 18, foreground)
	}
}

func (c canvas) track(g geometry, p document.Pattern, i int) int {
	t := p.Tracks[i]
	w := c.row(t.ID)
	labels := &w.labels
	labels.update(i+1, t)
	id, name := labels.id, labels.name
	pads, h := g.pads(t, p.BPM)
	mid := g.row / 2
	tint := trackTint(t)
	if !p.Audible(i) {
		tint = alpha(tint, 110)
	}
	c.grip(g, t.ID, i, labels)
	artWidth := min(88, g.pattern*32/100)
	art := box{g.left + 17, mid - 29, artWidth, 58}
	c.instrument(art, t.Sound.Family, trackTint(t))
	labelX := art.x + art.w + 12
	if c.width < 1000 {
		labelX -= 8
	}
	labelW := g.pattern - labelX - 5
	info := box{art.x, mid - 28, g.pattern - art.x - 7, 56}
	label := labels.sound
	sound := labels.soundID
	selectSound, _ := c.target(info, sound, labels.soundTitle, true, semantic.Button, c.inspector == t.ID)
	size := min(19, max(15, c.width/70))
	c.trackTitle(box{labelX, mid - 25, labelW, 27}, labels.instrument, size)
	c.label(box{labelX, mid + 1, labelW, 23}, label, min(14, max(11, c.width/85)), grey)
	if c.controls[sound].Hovered() {
		c.hint(info, sound, labels.instrument+" · "+label)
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
	w.art.prepare(c, pads, t.Cell, tint)
	for j := range len(t.Cell) {
		c.pad(pads.at(j), t.ID, j, labels.pads[j], w.art.faces[j], j == step)
	}

	lenBox := box{g.length, mid - 15, g.rate - g.length - 14, 30}
	if labels.repeats != "" {
		c.centreLabel(box{g.length - 3, mid - 34, g.mix - g.length, 18}, labels.repeats, 11, grey)
	}
	c.stepper(lenBox, labels.length, plain, setting{field: trackLength, track: t.ID})
	rateBox := box{g.rate, mid - 15, g.mix - g.rate - 14, 30}
	rate, _ := c.hit(rateBox, labels.rate.id, labels.rate.name, true)
	if t.Grid.Tuplet {
		c.hint(rateBox, labels.rate.id, labels.rate.name)
	}
	c.fill(rateBox, 5, buttonBase)
	c.stroke(rateBox, 5, edge)
	c.centreLabel(box{rateBox.x + 1, rateBox.y, rateBox.w - 14, 30}, labels.spacing, 13, foreground)
	c.icon(box{rateBox.x + rateBox.w - 17, rateBox.y, 16, 30}, downIcon, 15, grey)
	if labels.ownTempo != "" {
		c.centreLabel(box{rateBox.x, mid + 15, rateBox.w, 18}, labels.ownTempo, 11, tint)
	}

	bw := min(30, max(25, c.width/39))
	mute, solo := box{g.mix, mid - bw/2, bw, bw}, box{g.mix + bw + 7, mid - bw/2, bw, bw}
	muteClick := c.selectable(mute, labels.mute.id, "M", labels.mute.name, t.Muted, warning, semantic.CheckBox)
	c.trackButton(labels.mute.id, trackAction{id: t.ID, kind: tapMute}, muteClick, false)
	soloClick := c.selectable(solo, labels.solo.id, "S", labels.solo.name, t.Solo, gold, semantic.CheckBox)
	c.trackButton(labels.solo.id, trackAction{id: t.ID, kind: tapSolo}, soloClick, false)
	c.hint(mute, labels.mute.id, "Mute this track")
	c.hint(solo, labels.solo.id, "Solo: hear only the soloed tracks")
	x := solo.x + bw + 12
	volumeEnd := c.width - 92
	if c.width < 1000 {
		volumeEnd += 10
	}
	volume := setting{field: mixLevel, track: t.ID}
	c.fader(box{x, mid - 15, volumeEnd - x, 30}, box{volumeEnd + 1, mid - 16, c.width - volumeEnd - 40, 32},
		labels.volume, volume, tint, percent)
	settings := labels.settings.name
	if t.EQ != [3]int{} {
		settings = labels.eqSettings
		c.centreLabel(box{c.width - 39, mid + 11, 34, 19}, "EQ", 11, tint)
	}
	more := c.iconButton(box{c.width - 36, mid - 16, 28, 32}, labels.settings.id, settings, moreIcon, true)
	if more || selectSound || rate {
		if c.inspector == t.ID {
			c.inspector = 0
			c.endTyping(w)
		} else {
			c.inspector = t.ID
			c.reveal = t.ID
			switch {
			case more:
				w.openedBy = labels.settings.id
			case selectSound:
				w.openedBy = sound
			case rate:
				w.openedBy = labels.rate.id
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
		v.rows[id] = w
	}
	return w
}
