package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

type severity uint8

const (
	information severity = iota
	caution
	failure
)

var symbols = [...]*widget.Icon{
	newIcon(icons.ActionInfoOutline), newIcon(icons.AlertWarning), newIcon(icons.AlertErrorOutline),
}

func (l severity) tint() ink      { return [...]ink{mint, gold, warning}[l] }
func (l severity) String() string { return [...]string{"information", "warning", "error"}[l] }

type notice struct {
	level     severity
	text      string
	until     time.Time
	dismissed bool
}

// A persistent condition is compared with the last observation even if
// the user hid it. A deliberate action always posts its result afresh.
type notices map[string]notice

func (m notices) follow(topic string, level severity, text string) {
	text = storage.Display(text)
	if last := m[topic]; last.text != text || last.level != level {
		m.post(topic, level, text)
	}
}
func (m notices) post(topic string, level severity, text string) {
	if text == "" {
		delete(m, topic)
		return
	}
	m[topic] = notice{level: level, text: storage.Display(text)}
}
func (m notices) dismiss(topic string) {
	n := m[topic]
	n.dismissed = true
	m[topic] = n
}
func (m notices) text(topic string) string {
	if n := m[topic]; !n.dismissed {
		return n.text
	}
	return ""
}
func (m notices) visible(topic string, gtx layout.Context) bool {
	n, ok := m[topic]
	if !ok || n.dismissed {
		return false
	}
	if n.level != failure {
		if n.until.IsZero() {
			n.until = gtx.Now.Add(30 * time.Second)
			m[topic] = n
		}
		if !gtx.Now.Before(n.until) {
			m.dismiss(topic)
			return false
		}
		gtx.Execute(op.InvalidateCmd{At: n.until})
	}
	return true
}

var topics = [...]string{"Audio", "Samples", "Session", "Recovery", "Copy", "Settings", "Instruments", "Action", "Export"}

func (a fileAction) topic() string {
	switch a {
	case midiFile, wavFile, svgFile:
		return "Export"
	default:
		return "Action"
	}
}

func (v *View) togglePlay() {
	if v.ready && v.session.WantPlay {
		v.session.Stop()
	} else if v.ready {
		v.session.WantPlay = true
	} else if v.outputError != nil {
		v.alerts.post("Audio", failure, "Audio unavailable · "+v.outputError.Error())
		v.noticePage = 0
		v.Retry = true
		v.invalidate()
	}
}

func (c canvas) activity() string {
	if !c.busy {
		return ""
	}
	if c.lab != nil {
		return c.labProgress()
	}
	msg := [...]string{"Opening pattern…", "Saving pattern…", "Preparing audio…", "Exporting MIDI…", "Exporting overview…", "Loading WAV…", "Updating my instruments…"}[c.working]
	if c.working == wavFile {
		if n := c.percent.Load(); n > 0 {
			msg = fmt.Sprintf("Exporting WAV · %d%%", n)
		}
	}
	if c.closePending {
		msg += "   ·   Waiting to close"
	}
	return msg
}

// A new progress line can move a pressed pad out from under the pointer.
// Wait for release before showing the first Save notice. Let the file
// job finish and the edited mark change immediately.
type saveNotice struct {
	down    pointer.Event
	visible bool
}

func (s *saveNotice) filter() pointer.Filter {
	return pointer.Filter{Target: s, Kinds: pointer.Press | pointer.Release}
}

func (s *saveNotice) track(p pointer.Event) bool {
	s.down = pointer.Event{}
	if p.Kind == pointer.Press {
		s.down = p
	}
	return p.Kind == pointer.Press || p.Kind == pointer.Release
}

func (s *saveNotice) next(gtx layout.Context) pointer.Event {
	if !gtx.Enabled() {
		s.down = pointer.Event{}
	}
	for {
		ev, ok := gtx.Event(s.filter())
		if !ok {
			return pointer.Event{}
		}
		if p := ev.(pointer.Event); s.track(p) {
			return p
		}
	}
}

func (s *saveNotice) waiting(gtx layout.Context) bool {
	for s.next(gtx).Kind != 0 {
	}
	return s.down.Kind == pointer.Press && !s.visible
}

// Keep the progress line visible. Reserve space for the actual editor,
// even with both practice and master EQ expanded at the minimum height.
func (c canvas) status(y int) int {
	start := y
	progress := func(id, s string) {
		c.fill(box{0, y, c.width, 30}, 0, panel)
		c.readLabel(id, box{18, y, c.width - 36, 30}, s, 13, grey)
		y += 30
	}
	if !c.ready && c.outputError == nil {
		progress("preparing", "Preparing kit and audio output…")
	}
	working := c.activity()
	hold := c.saveNotice.waiting(c.gtx) && c.working == saveFile && !c.closePending
	if hold {
		working = ""
	}
	action := saveFile.topic()
	c.saveNotice.visible = working != "" && c.working.topic() == action
	if working != "" {
		progress("activity", working)
	}
	var active [len(topics)]string
	visible := active[:0]
	for _, topic := range topics {
		if working != "" && topic == c.working.topic() {
			continue
		}
		if hold && topic == action && c.alerts[topic].level != failure {
			continue
		}
		if c.alerts.visible(topic, c.gtx) {
			c.saveNotice.visible = c.saveNotice.visible || topic == action
			visible = append(visible, topic)
		}
	}
	room := max(2, (c.dp(c.gtx.Constraints.Max.Y)-y-124)/30)
	first, last := 0, len(visible)
	if len(visible) > room {
		count := room - 1
		pages := (len(visible) + count - 1) / count
		c.noticePage = min(c.noticePage, pages-1)
		c.fill(box{0, y, c.width, 30}, 0, panel)
		c.readLabel("notices", box{18, y, c.width - 160, 30}, fmt.Sprintf("%d notices   ·   Page %d of %d", len(visible), c.noticePage+1, pages), 13, foreground)
		if c.iconButton(box{c.width - 92, y, 30, 30}, "alerts.prev", "Previous notices", leftIcon, c.noticePage > 0) {
			c.noticePage--
		}
		if c.iconButton(box{c.width - 46, y, 30, 30}, "alerts.next", "Next notices", rightIcon, c.noticePage+1 < pages) {
			c.noticePage++
		}
		first = c.noticePage * count
		last = min(len(visible), first+count)
		y += 30
	} else {
		c.noticePage = 0
	}
	for _, topic := range visible[first:last] {
		n := c.alerts[topic]
		col := n.level.tint()
		c.fill(box{0, y, c.width, 30}, 0, panel)
		c.icon(box{16, y, 20, 30}, symbols[n.level], 16, col)
		text := topic + " · " + n.text
		width := c.width - 94
		if topic == "Audio" {
			width -= 91
			text = n.text
		}
		b := box{44, y, width, 30}
		if open, _ := c.bound(n.text).hit(b, "details."+topic, fmt.Sprintf("Read %s %s · %s", topic, n.level, n.text), true); open {
			c.details = &noticeDetails{topic: topic, notice: n, list: layout.List{Axis: layout.Vertical}}
		}
		c.label(b, text, 13, col)
		if topic == "Audio" && c.chip(box{c.width - 136, y + 2, 79, 26}, "retry", "Retry", "Retry audio output", false, mint) {
			c.togglePlay()
		}
		if c.bound(n.text).iconButton(box{c.width - 46, y, 30, 30}, "dismiss."+topic, "Dismiss "+topic+" "+n.level.String(), closeIcon, true) {
			c.alerts.dismiss(topic)
		}
		y += 30
	}
	return y - start
}

type noticeDetails struct {
	notice
	topic  string
	list   layout.List
	scroll scrollState
}

// The one-line summary always opens the full original explanation. The
// window can keep receiving new notifications while the drummer reads.
func (c canvas) readNotice(height int) {
	d := c.details
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	h := min(290, height-48)
	b := box{(c.width - 660) / 2, (height - h) / 2, 660, h}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	x, y := b.x+24, b.y+12
	c.text(box{x, y, b.w - 92, 40}, d.topic+" · "+d.level.String(), 18, font.Bold, d.level.tint(), layout.W)
	c.expose("notice", box{x, y, b.w - 92, 40}, AccessItem{Role: "text", Label: d.topic + " " + d.text})
	text := box{x, y + 55, b.w - 48, h - 95}
	if d.scroll.pending {
		d.list.ScrollTo(0)
		d.list.Position.Offset = d.scroll.next
		d.scroll.pending = false
	}
	c.at(text, func(gtx layout.Context) {
		d.list.Layout(gtx, 1, func(ctx layout.Context, _ int) layout.Dimensions {
			inner := c
			inner.gtx = ctx
			dy := inner.paragraph(0, 0, text.w, d.text, 15, font.Normal, foreground)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, c.px(dy))}
		})
	})
	if height, pos := c.rect(text).Dy(), d.list.Position; pos.Length > height {
		bar := box{x + text.w + 6, text.y + 1, 8, text.h - 2}
		c.drawScrollbar(&d.scroll, bar, "Notice text", pos.Offset, height, pos.Length)
	}
	c.iconButton(box{b.x + b.w - 54, y + 4, 32, 32}, closeNoticeID, "Close notice", closeIcon, true)
}
