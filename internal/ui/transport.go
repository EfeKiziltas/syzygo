package ui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

var (
	openIcon = newIcon(icons.FileFolderOpen)
	saveIcon = newIcon(icons.ContentSave)
	undoIcon = newIcon(icons.ContentUndo)
	redoIcon = newIcon(icons.ContentRedo)
	playIcon = newIcon(icons.AVPlayArrow)
	stopIcon = newIcon(icons.AVStop)
)

type outputReadout struct {
	last                  player.Timing
	next                  time.Time
	number, label, detail string
}

// Keep small changes in the reported delay readable at a glance and
// avoid publishing new accessibility text on every frame. The playhead
// always uses the latest measurement, even between label updates.
func (o *outputReadout) update(now time.Time, t player.Timing) {
	sample := t
	if now.Before(o.next) {
		sample.LatencyFrames = o.last.LatencyFrames
	}
	if sample == o.last {
		return
	}
	*o = outputReadout{last: t, next: now.Add(500 * time.Millisecond)}
	if t.Frames == 0 {
		return
	}
	o.detail = fmt.Sprintf("%d Hz · %d frames · %.1f ms per buffer", t.Rate, t.Frames, t.Buffer().Seconds()*1000)
	if t.Measured {
		o.number = fmt.Sprintf("%.1f ms", t.Latency().Seconds()*1000)
		o.label = "Output latency " + o.number
		o.detail += " · " + o.number + " latency"
	}
	if t.Underruns > 0 {
		o.detail += fmt.Sprintf(" · %d underrun", t.Underruns)
		if t.Underruns != 1 {
			o.detail += "s"
		}
	}
}

func (c canvas) outputLatency() {
	if !c.ready {
		return
	}
	o := &c.output
	o.update(c.gtx.Now, c.state.Timing)
	if o.label == "" {
		return
	}
	const left = 163
	b := box{left, 8, c.width/2 - 145 - 8 - left, 32}
	label, size := o.label, 13
	if b.w < 152 {
		label = "Latency " + o.number
	}
	if b.w < 105 {
		size = 12
		if len(o.number) > 8 {
			label = o.number
		}
	}
	c.line(149, 15, 149, 33, edge)
	c.label(b, label, size, grey)
	c.expose("outputDelay", b, AccessItem{Role: "text", Label: o.label})
}

func (c canvas) header() int {
	h, w := 48, c.width
	c.gradient(box{0, 0, w, h}, 0, raised, panel)
	c.orbit(box{17, 7, 48, h - 14})
	c.text(box{73, 0, 78, h}, "Syzygo", 18, font.Bold, foreground, layout.W)
	c.outputLatency()
	title := c.session.Title()
	if c.session.Dirty() {
		title += "  •"
	}
	heading := box{w/2 - 145, 0, 290, h}
	limbs := c.session.Score.LimbNotice
	if limbs != "" {
		heading.h = 24
	}
	c.text(heading, title, 17, font.Bold, foreground, layout.Center)
	editor := c.session.Editor
	x := w - 260
	if w < 930 {
		x = w - 245
	}
	if c.opensField().iconButton(box{x, 8, 32, 32}, "open", "Open pattern", openIcon, !c.busy) {
		c.ask(openFile)
	}
	save := c
	untitled := c.session.Path == ""
	if untitled {
		save = c.opensField()
	}
	if save.iconButton(box{x + 36, 8, 32, 32}, "save", "Save pattern", saveIcon, !c.busy) {
		if untitled {
			c.ask(saveFile)
		} else {
			c.toolbar("save")
		}
	}
	if c.iconButton(box{x + 76, 8, 32, 32}, "undo", "Undo", undoIcon, editor.CanUndo()) {
		c.toolbar("undo")
	}
	if c.iconButton(box{x + 112, 8, 32, 32}, "redo", "Redo", redoIcon, editor.CanRedo()) {
		c.toolbar("redo")
	}
	export := box{w - 101, 9, 84, 30}
	click, _ := c.opensField().hit(export, "export", "Export WAV, MIDI or SVG overview", !c.busy)
	c.fill(export, 6, button)
	c.stroke(export, 6, edge)
	c.centreLabel(box{export.x + 4, export.y, 56, 30}, "Export", 14, foreground)
	c.icon(box{w - 43, 9, 22, 30}, downIcon, 18, foreground)
	if click {
		c.chooseExport()
	}
	// Keep Open first in the Tab order. A warning adds one stop
	// between the file buttons and Play.
	if limbs != "" {
		c.limbNotice(box{w/2 - 84, 24, 168, 21}, limbs)
	}
	c.line(0, h-1, w, h, edge)
	return h
}

const limbHint = "Show the limb check in the overview"

func (c canvas) limbNotice(b box, text string) {
	if clicked, _ := c.hit(b, "limbNotice", text, true); clicked {
		c.showOverview("limbNotice")
	}
	c.fill(b, 5, conflictSurface)
	c.icon(box{b.x + 4, b.y, 18, b.h}, symbols[caution], 13, warning)
	c.centreLabel(box{b.x + 22, b.y, b.w - 44, b.h}, text, 13, warning)
	c.icon(box{b.x + b.w - 22, b.y, 18, b.h}, downIcon, 16, warning)
	c.hint(b, "limbNotice", limbHint)
}

func (c canvas) transport(y int) int {
	w := c.width
	h := 76
	compact := w < 1050
	if compact {
		h = 68
	}
	mid := y + h/2
	c.gradient(box{0, y, w, h}, 0, stripTop, stripBase)
	c.line(0, y+h-1, w, y+h, border)
	s := c.session
	p := s.Editor.Pattern()
	playWidth := min(148, w/8)
	play := box{16, mid - 21, playWidth, 42}
	label, icon := "Play", playIcon
	if s.WantPlay {
		label, icon = "Stop", stopIcon
	}
	clicked, _ := c.bound(s.WantPlay).hit(play, "play", label, c.ready || c.outputError != nil)
	if c.output.detail != "" {
		c.hint(play, "play", c.output.detail)
	}
	if clicked {
		c.command(MenuAction{Name: "play"})
	}
	col := mint
	if !c.ready {
		col = soft
	} else if c.controls["play"].Hovered() {
		col = mintHover
	}
	c.fill(play, 7, col)
	c.icon(box{play.centre() - 36, mid - 16, 26, 32}, icon, 26, onAccent)
	c.text(box{play.centre() - 9, mid - 20, 58, 40}, label, 18, font.Bold, onAccent, layout.W)

	gap := max(10, min(24, w/66))
	divider := func(x int) { c.line(x, mid-19, x, mid+19, edge) }
	x := 16 + playWidth + gap
	divider(x)
	x += gap
	speed := setting{field: masterTempo}
	bpm := c.stepValue("tempo", "Slower", "Faster", speed.bind(c.View))
	c.amount(box{x, mid - 21, 58, 42}, "tempo", "Master tempo", tempo, speed, bpm)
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
		next := bpm.value + op
		c.iconButton(b, name, name, ic, next >= music.MinBPM && next <= music.MaxBPM)
	}
	c.bindSteps("Slower", "Faster", speed)
	x += 58 + gap
	divider(x)
	x += gap
	mw := 148
	if compact {
		mw = 121
	}
	b := box{x, mid - 20, mw, 40}
	on := s.Practice.Enabled
	if click, _ := c.target(b, "metro", "Metronome", true, semantic.Switch, on); click {
		s.Practice.Enabled = !on
	}
	if !compact {
		d := c.drawing(box{x, mid - 15, 23, 30}, grey)
		d.path(4, 17, 50, 33, 1, 47, 1, 61, 50, 17, 50)
		d.path(4, 40, 39, 68, 6)
	}
	c.centreLabel(box{x + mw - 123, mid - 20, 89, 40}, "Metronome", 13, foreground)
	sw, sx := switchTrack, x+mw-25
	if on {
		sw, sx = mint, sx+14
	}
	c.fill(box{x + mw - 33, mid - 8, 31, 16}, 8, sw)
	c.dot(sx, mid, 7, thumb)
	c.hint(b, "metro", practiceTip)
	x += mw + gap
	divider(x)
	x += gap
	beatsW := min(170, max(105, w/7))
	c.beats(box{x, mid - 22, beatsW, 44})
	x += beatsW + gap
	divider(x)
	x += gap

	meterWidth := masterMeterWidth(w)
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
	c.label(box{x, mid - 18, 54, 36}, "Master", 14, foreground)
	master := setting{field: mixLevel}
	c.fader(box{x + 56, mid - 15, right - x - 154, 30}, box{right - 98, mid - 16, 52, 32},
		faderText("master.gain", "Master volume"), master, mint, percent)
	eq := box{right - 36, mid - 15, 36, 30}
	if c.chip(eq, "master.eq", "EQ", "Master equalizer", c.masterEQ || p.Master.EQ != [3]int{}, mint) {
		c.masterEQ = !c.masterEQ
	}
	return h
}

// A hit can start and finish between two Gio frames. Keep that peak
// visible, then halve the reading every 70 ms, even during a drag or
// a slow frame. Below −60 dB the last segment goes dark.
func (v *View) updatePeak(now time.Time) {
	if !v.session.WantPlay || !v.state.Playing {
		v.peak = 0
		return
	}
	peak := max(v.session.Player.TakePeak(), v.state.Peak)
	if peak < v.peak {
		age := max(0, now.Sub(v.peakAt))
		peak = max(peak, v.peak*float32(math.Exp2(-float64(age)/float64(70*time.Millisecond))))
	}
	if peak < .001 {
		peak = 0
	}
	v.peak, v.peakAt = peak, now
}

func masterMeterWidth(width int) int {
	w := (width - 830) / 4
	if w < 50 {
		return 0
	}
	return min(w, 108)
}

func (c canvas) beats(b box) {
	n := c.session.BarLength()
	status, current, size := "Beat —", -1, 14
	if c.session.WantPlay {
		pos := c.state.Position
		switch {
		case !c.state.Playing:
			status = "Starting…"
		case pos.CountLeft > 0:
			// Count forward with the click, even if the bar changed
			// during the lead-in. Beat one of the groove is a downbeat.
			current = (n - pos.CountLeft%n) % n
			status = fmt.Sprintf("Count-in %d", current+1)
			size = 12
		default:
			// Keep counting past the bar. Only the dots wrap.
			beat := int(pos.Beat)
			current = beat % n
			status = fmt.Sprintf("Beat %d", beat+1)
			if beat+1 >= 10000 {
				size = 12
			}
		}
		place := status
		if !c.state.Playing {
			place = "Waiting for playback"
		}
		c.expose("place", box{b.x, b.y, b.w, 21}, AccessItem{Role: "text", Label: place})
	}
	width := c.text(box{b.x, b.y, b.w, 23}, status, size, font.Bold, foreground, layout.W)
	c.barDots(b, n, current, max(65, c.dp(width)+5))
	title, detail := c.session.Realignment()
	link := c.cycleLink(box{b.x, b.y + 23, b.w, 21}, title)
	if clicked, _ := c.hit(link, "cycle", "Show the overview · "+detail, true); clicked {
		c.showOverview("cycle")
	}
	c.hint(link, "cycle", "Show the overview · "+detail)
}

// Fit each beat beside the label. With less than five points per
// dot, wrap the whole bar into two or three evenly spaced rows.
func (c canvas) barDots(b box, n, current, used int) {
	space := b.w - used
	capacity := space / 5
	if capacity < 1 {
		return
	}
	rows := (n + capacity - 1) / capacity
	if rows > 3 {
		return
	}
	columns := (n + rows - 1) / rows
	pitch := min(11, space/columns)
	height := min(10, 21/rows)
	radius := min(4, (min(pitch, height)-1)/2)
	right := b.x + b.w - (pitch+3)/2
	top := b.y + 11 - (rows-1)*height/2
	for i := range n {
		col := edge
		if i == current {
			col = mint
		}
		x := right - (columns-1-i%columns)*pitch
		y := top + (i/columns)*height
		c.dot(x, y, radius, col)
	}
}

func (c canvas) showOverview(id string) {
	c.folded = false
	c.focusOverview = !c.controls[id].pointerClick(c.gtx.Now)
	c.list.ScrollTo(len(c.session.Editor.Pattern().Tracks) + 2)
	c.gtx.Execute(op.InvalidateCmd{})
}

// Keep the text and its semantic bounds inside the link. At small
// display scales a fraction can tip the last word onto another line.
func (c canvas) cycleLink(link box, title string) box {
	recording := op.Record(c.gtx.Ops)
	fits := c.underlined(link, title)
	single := recording.Stop()
	if fits {
		single.Add(c.gtx.Ops)
		return link
	}
	top, bottom, both := strings.Cut(title, " · ")
	if !both {
		top, bottom, _ = strings.Cut(title, " ")
	}
	recording = op.Record(c.gtx.Ops)
	first := c.underlined(box{link.x, link.y - 2, link.w, 16}, top)
	last := c.underlined(box{link.x, link.y + 14, link.w, 16}, bottom)
	wrapped := recording.Stop()
	if first && last {
		wrapped.Add(c.gtx.Ops)
		return box{link.x, link.y - 2, link.w, 32}
	}
	// Very long exact counts are still available in the overview and on hover.
	c.underlined(link, "Cycle details")
	return link
}

const (
	practiceTip  = "Set a count-in, a click while playing, or both"
	countOnlyTip = "Turn off to hear just the count-in"
)

func (c canvas) practice(y int) int {
	p := &c.session.Practice
	c.fill(box{0, y, c.width, 48}, 0, panel)
	c.label(box{18, y, 52, 48}, "Sound", 13, grey)
	sounds := [...]string{"Click", "Wood block", "Beep"}
	sound := sounds[p.Sound]
	if c.chip(box{70, y + 10, 100, 28}, "click.tone", sound, "Change click sound · "+sound, false, mint) {
		p.Sound = (p.Sound + 1) % len(sounds)
		if c.canPreview() {
			c.session.TestClick()
		}
	}
	c.label(box{188, y, 60, 48}, "Beats/bar", 12, grey)
	c.stepper(box{250, y + 10, 82, 28}, stepperText("click.bar", "beats per bar"), plain, setting{field: beatsPerBar})
	c.label(box{350, y, 62, 48}, "Count-in", 13, grey)
	counts := [...]string{"Off", "1 bar", "2 bars"}
	length := counts[p.CountBars]
	if c.chip(box{415, y + 10, 65, 28}, "click.count", length, "Count-in length · "+length, false, mint) {
		p.CountBars = (p.CountBars + 1) % len(counts)
	}
	play := box{496, y + 10, 125, 28}
	if p.CountBars == 0 {
		const fixed = "Without a count-in the click is always on while playing."
		c.target(play, "click.play", fixed, false, semantic.CheckBox, true)
		c.centreLabel(play, "Click always on", 13, grey)
		c.expose("click.fixed", play, AccessItem{Role: "text", Label: fixed})
	} else if c.selectable(play, "click.play", "While playing", "Click while playing", p.WhilePlaying, mint, semantic.CheckBox) {
		p.WhilePlaying = !p.WhilePlaying
	}
	c.hint(play, "click.play", countOnlyTip)
	volume := setting{field: clickVolume}
	c.fader(box{645, y + 9, c.width - 730, 30}, box{c.width - 80, y + 9, 50, 30},
		faderText("click.vol", "Click volume"), volume, mint, percent)
	c.line(0, y+47, c.width, y+47, border)
	return 48
}
