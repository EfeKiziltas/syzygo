package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/lab"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

type labView struct {
	stopSince      uint64
	save           *labSave
	work           *lab.Session
	audio          *lab.Playback
	rival          lab.Comparison
	last, question lab.Target
}

// NewLab shares the maker, focus scopes and native bridge. There is no
// pattern history, personal shelf or session file outside this draft.
func NewLab(s *lab.Session, invalidate func()) *View {
	v := New(&app.Session{Kit: s.Kit, Editor: s.Current.Editor, Player: new(player.Player)}, invalidate)
	v.lab = &labView{work: s, audio: lab.NewPlayback(invalidate), last: s.Target()}
	return v
}

func (v *View) labMenu() MenuState {
	locked := v.modalOpen() || v.CloseApproved
	free := !locked && !v.busy
	text := v.typing && !v.confirmClose && v.details == nil
	return MenuState{SoundLab: true, Version: v.menuVersion, Locked: locked, Files: free, New: free,
		Undo: text || free && v.session.Editor.CanUndo(), Redo: text || free && v.session.Editor.CanRedo(),
		Playback: !locked && v.ready && (!v.busy || v.lab.audio.Playing()), Playing: v.lab.audio.Playing(), Text: text}
}

func (v *View) bindDraft() {
	s := v.lab.work
	v.endEdit()
	v.pendingKnob = nil
	v.session.Kit, v.session.Editor = s.Kit, s.Current.Editor
	v.list.Position = layout.Position{}
	v.scroll = nil
	v.menuVersion++
}

func (v *View) hearLabChange(before document.Track) {
	s := v.lab.work
	s.Observe()
	if !v.lab.audio.Playing() && s.Current.Row().Sound.Design != before.Sound.Design {
		v.lab.audio.Listen(s, s.Target())
	}
}

func (c canvas) labCommand(a MenuAction) {
	v := c.View
	s := v.lab.work
	if a.Name == "play" {
		if v.ready && !v.changedOutput && (!v.busy || v.lab.audio.Playing()) {
			v.pendingKnob = nil
			v.lab.audio.Toggle()
			v.session.WantPlay = v.lab.audio.Playing()
		}
	} else if !v.busy {
		switch a.Name {
		case "undo", "redo":
			if v.typing {
				return
			}
			v.endEdit()
			before := s.Current.Row()
			if a.Name == "undo" {
				s.Current.Editor.Undo()
			} else {
				s.Current.Editor.Redo()
			}
			v.hearLabChange(before)
		case "new":
			c.browse(newInstrument, s.Current.Row())
		case "open":
			c.browse(labOpen, s.Current.Row())
		case "save":
			c.askLabSave(false)
		}
	}
	c.gtx.Execute(op.InvalidateCmd{})
}

func (v *View) layoutLab(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	s := v.lab.work
	v.finishLabWrite()
	if v.CloseApproved {
		return layout.Dimensions{Size: size}
	}
	v.focused, v.typing = false, false
	v.state = v.session.Player.State()
	v.state.Position = v.state.AudiblePosition()
	c := canvas{View: v, gtx: gtx, width: max(MinWidth, int(gtx.Metric.PxToDp(size.X)))}
	clear(v.nav.sites)
	v.nav.sites = v.nav.sites[:0]
	v.nav.pointer = false
	v.nav.scope(v.modalOpen())
	if v.modalOpen() {
		c.gtx = gtx.Disabled()
		v.endEdit()
	} else if !v.busy {
		v.readInputs(gtx)
		s.Observe()
	}
	c.menuInput()
	if v.modalOpen() {
		c.gtx = gtx.Disabled()
	}
	c.fill(box{0, 0, c.width + 1, c.dp(size.Y) + 1}, 0, background)
	y := c.labHeader()
	y += c.labTransport(y)
	y += c.status(y) + 12
	body := c.gtx
	if v.busy || v.modalOpen() {
		body = body.Disabled()
	}
	body.Constraints = layout.Exact(image.Pt(size.X, max(1, size.Y-c.px(y))))
	pos := op.Offset(image.Pt(0, c.px(y))).Push(gtx.Ops)
	var heights [2]int
	v.list.Layout(body, 1, func(ctx layout.Context, _ int) layout.Dimensions {
		row := canvas{View: v, gtx: ctx, width: c.width, slot: 1}
		heights[1] = row.px(row.maker(0, s.Current.Row(), v.row(1), "lab/", "Sound Lab "))
		return layout.Dimensions{Size: image.Pt(size.X, heights[1])}
	})
	pos.Pop()
	c.scrollbar(y, heights[1:], "Sound controls")
	c.gtx = gtx
	if v.modalOpen() {
		v.nav.scope(true)
		v.access.reset()
		v.shield(gtx)
		switch {
		case v.details != nil:
			c.readNotice(c.dp(size.Y))
		case v.confirmClose:
			c.bound(v.question).labCloseDialog(c.dp(size.Y))
		case v.chooser != nil:
			c.bound(v.chooser).choiceDialog(c.dp(size.Y))
		}
	} else {
		c.shortcuts(gtx)
	}
	v.navigate(gtx, c.px(y), heights[:])
	c.finishAccess(c.px(y), heights[:])
	v.finishScroll(heights[1:])
	v.finishInputs(gtx)
	s.Observe()
	c.startLabWrite()
	// Drain dialog text and knob releases before deciding whether closing
	// would lose work, including a native Quit sent during the same frame.
	v.closeInput(gtx)
	if v.CloseApproved {
		return layout.Dimensions{Size: size}
	}
	if target := s.Target(); target != v.lab.last {
		v.lab.last = target
		v.menuVersion++
		gtx.Execute(op.InvalidateCmd{})
	}
	v.changedOutput = false
	if !v.modalOpen() && !v.busy {
		v.settleKnob(gtx)
	}
	v.retireControls()
	if err := v.lab.audio.Sync(s); err != nil {
		v.alerts.post("Audio", failure, err.Error())
		v.session.WantPlay = false
		gtx.Execute(op.InvalidateCmd{})
	}
	if v.session.WantPlay || v.busy {
		interval := time.Second / 20
		if v.session.WantPlay {
			interval = time.Second / 60
		}
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(interval)})
	}
	return layout.Dimensions{Size: size}
}

func (v *View) finishLabWrite() {
	text, err, ok := v.lab.work.Collect()
	if !ok {
		return
	}
	v.busy = false
	v.bindDraft()
	if err != nil {
		v.alerts.post("Instruments", failure, err.Error())
		v.closePending = false
		return
	}
	v.alerts.post("Instruments", information, text)
	if v.closePending {
		v.closePending = false
		v.RequestClose()
	}
}

func (c canvas) labProgress() string {
	checked, total := c.lab.work.Progress()
	msg := "Saving instrument…"
	if checked < total {
		msg = fmt.Sprintf("Checking sound %d of %d at six sample rates…", checked+1, total)
	}
	if c.closePending {
		msg += "   ·   Waiting to close"
	}
	return msg
}

func (v *View) closeLab() bool {
	v.lab.audio.Stop()
	v.session.WantPlay = false
	v.pendingKnob = nil
	v.chooser, v.details = nil, nil
	if v.lab.work.Unsaved() == 0 {
		v.CloseApproved = true
		return true
	}
	v.lab.question = v.lab.work.Target()
	v.question++
	v.confirmClose = true
	v.invalidate()
	return false
}

func (c canvas) labCloseDialog(height int) {
	c.fill(box{0, 0, c.width + 1, height + 1}, 0, alpha(scrim, 184))
	b := box{(c.width - 650) / 2, (height - 192) / 2, 650, 192}
	c.fill(b, 12, panel)
	c.stroke(b, 12, edge)
	count, parked := c.lab.work.Unsaved(), len(c.lab.work.Parked)
	title := "Discard this draft?"
	if count > 1 {
		title = fmt.Sprintf("Discard %d unsaved drafts?", count)
	}
	text := "Closing Sound Lab loses the unsaved changes to this instrument."
	if parked > 0 {
		text = fmt.Sprintf("Closing Sound Lab loses all unsaved changes, including the drafts in Open (%d parked).", parked)
	}
	c.text(box{b.x + 24, b.y + 12, b.w - 48, 42}, title, 20, font.Bold, foreground, layout.W)
	c.expose("lab question", box{b.x + 24, b.y + 12, b.w - 48, 97}, AccessItem{Role: "text", Label: title + " " + text})
	c.paragraph(b.x+24, b.y+60, b.w-48, text, 14, font.Normal, grey)
	keep := c.chip(box{b.x + b.w - 352, b.y + 133, 136, 35}, "quit.cancel", "Keep editing", "Keep editing", true, mint)
	discard := c.chip(box{b.x + b.w - 205, b.y + 133, 181, 35}, "quit.discard", "Discard and close", "Discard and close", false, warning)
	for {
		ev, ok := c.gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if k, ok := ev.(key.Event); ok && k.State == key.Press {
			keep = true
		}
	}
	if keep || discard {
		c.CloseApproved = discard && !keep && c.lab.question == c.lab.work.Target()
		c.confirmClose = false
		c.gtx.Execute(key.FocusCmd{})
		c.gtx.Execute(op.InvalidateCmd{})
	}
}
