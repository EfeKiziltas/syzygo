package ui

import (
	"image"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

type View struct {
	session                           *app.Session
	theme                             *material.Theme
	controls                          map[string]*control
	sliders                           map[string]*slider
	rows                              map[document.ID]*rowState
	list                              layout.List
	state                             player.State
	inspector                         document.ID
	reveal                            document.ID
	tempo                             *widget.Editor
	masterEQ, folded, focused, typing bool
	page                              int
	follow                            bool
	peak                              float32
	ready                             bool
	outputError                       error
	Retry                             bool
	notice                            string
	noticeUntil                       time.Time
	dialog                            *dialog
	jobs                              chan fileResult
	busy                              bool
	closePending, confirmClose        bool
	openAfterSave                     string
	saveRequested                     bool
	CloseApproved                     bool
	invalidate                        func()
}

func New(s *app.Session, invalidate func()) *View {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.Fg, th.Bg, th.ContrastBg, th.ContrastFg = white, background, mint, dark
	return &View{session: s, theme: th, follow: true,
		controls: make(map[string]*control), sliders: make(map[string]*slider),
		rows: make(map[document.ID]*rowState), list: layout.List{Axis: layout.Vertical},
		jobs: make(chan fileResult, 1), invalidate: invalidate}
}

// Output is called on the window goroutine. Reconnecting always requires
// another Play, including when a device vanished during a count-in.
func (v *View) Output(err error) {
	v.ready = err == nil
	v.outputError = err
	v.session.WantPlay = false
	v.session.Player.Stop()
}

func (v *View) Layout(gtx layout.Context) layout.Dimensions {
	if v.CloseApproved {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	v.finishJob(gtx)
	before := v.session.Editor.Pattern()
	size := gtx.Constraints.Max
	v.focused, v.typing = false, false
	v.state = v.session.Player.State()
	if v.session.WantPlay && v.state.Playing {
		v.peak = max(v.peak*.85, v.state.Peak)
	} else {
		v.peak = 0
	}
	c := canvas{View: v, gtx: gtx, width: max(820, int(gtx.Metric.PxToDp(size.X)))}
	if v.dialog != nil || v.confirmClose {
		c.gtx = gtx.Disabled()
	}
	c.fill(box{0, 0, c.width + 1, c.dp(size.Y) + 1}, 0, background)

	y := c.header()
	y += c.transport(y)
	if v.session.Practice.Enabled {
		y += c.practice(y)
	}
	if v.masterEQ {
		y += c.equalizer(y, 0)
	}
	y += c.status(y)

	v.session.RefreshScore()
	p := v.session.Editor.Pattern()
	g := c.geometry()
	h := max(1, size.Y-c.px(y))
	if v.reveal != 0 {
		if i := p.Index(v.reveal); i >= 0 && (v.list.Position.First != 0 || c.px(38+(i+1)*g.row+320) > h) {
			v.list.ScrollTo(i + 1)
		}
		v.reveal = 0
	}
	body := c.gtx
	body.Constraints = layout.Exact(image.Pt(size.X, h))
	pos := op.Offset(image.Pt(0, c.px(y))).Push(gtx.Ops)
	v.list.Layout(body, len(p.Tracks)+3, func(ctx layout.Context, i int) layout.Dimensions {
		row := canvas{View: v, gtx: ctx, width: c.width}
		var height int
		switch i {
		case 0:
			height = row.columns(g)
		case len(p.Tracks) + 1:
			height = row.addTrack()
		case len(p.Tracks) + 2:
			height = row.overview(p)
		default:
			height = row.track(g, p, i-1)
		}
		return layout.Dimensions{Size: image.Pt(size.X, c.px(height))}
	})
	pos.Pop()

	if v.confirmClose {
		modal := c
		modal.gtx = gtx
		modal.closeDialog(c.dp(size.Y))
	} else if v.dialog != nil {
		modal := c
		if !v.busy {
			modal.gtx = gtx
		}
		modal.fileDialog(c.dp(size.Y))
	} else {
		v.shortcuts(gtx)
	}
	if v.saveRequested {
		v.saveRequested = false
		v.save()
	}
	v.afterFile()
	v.session.Flush()
	if !v.session.Editor.Pattern().Equal(before) {
		gtx.Execute(op.InvalidateCmd{})
	}
	if v.session.WantPlay || (v.state.Playing && v.ready) {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second / 60)})
	}
	return layout.Dimensions{Size: size}
}

func (v *View) shortcuts(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameSpace},
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: "Z", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "S", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "O", Required: key.ModShortcut},
			key.Filter{Name: "Q", Required: key.ModShortcut},
			key.Filter{Name: "E", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "E", Required: key.ModShortcut | key.ModAlt},
		)
		if !ok {
			break
		}
		k, ok := ev.(key.Event)
		if !ok || k.State != key.Press {
			continue
		}
		switch k.Name {
		case key.NameEscape:
			if v.focused || v.typing {
				gtx.Execute(key.FocusCmd{})
			} else {
				v.inspector = 0
				v.masterEQ = false
			}
		case key.NameSpace:
			if !v.focused && !v.typing && v.ready {
				v.session.WantPlay = !v.session.WantPlay
			}
		case "Z":
			if !v.typing {
				if k.Modifiers.Contain(key.ModShift) {
					v.session.Editor.Redo()
				} else {
					v.session.Editor.Undo()
				}
			}
		case "O":
			v.ask(openFile)
		case "Q":
			v.CloseApproved = v.RequestClose()
		case "S":
			if k.Modifiers.Contain(key.ModShift) {
				v.ask(saveFile)
			} else {
				v.save()
			}
		case "E":
			if k.Modifiers.Contain(key.ModAlt) {
				v.ask(svgFile)
			} else if k.Modifiers.Contain(key.ModShift) {
				v.ask(wavFile)
			} else {
				v.ask(midiFile)
			}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (c canvas) status(y int) int {
	line := ""
	col := grey
	switch {
	case c.busy:
		line = "Working on the selected file…"
	case c.notice != "":
		if c.gtx.Now.Before(c.noticeUntil) {
			line = c.notice
			c.gtx.Execute(op.InvalidateCmd{At: c.noticeUntil})
		} else {
			c.notice = ""
		}
	case c.outputError != nil:
		line = "Audio unavailable. Editing and exports are still available."
		col = warning
	case !c.ready:
		line = "Preparing kit and audio output…"
	}
	if line == "" {
		return 0
	}
	c.fill(box{0, y, c.width, 34}, 0, panel)
	c.label(box{18, y, c.width - 130, 34}, line, 13, col)
	if c.notice != "" {
		if c.iconButton(box{c.width - 46, y + 2, 30, 30}, "notice", "Dismiss", closeIcon, true) {
			c.notice = ""
		}
	} else if c.outputError != nil && !c.busy {
		if c.chip(box{c.width - 106, y + 4, 88, 26}, "retry", "Retry", "Retry audio output", false, mint) {
			c.Retry = true
			c.outputError = nil
		}
		c.hint(box{c.width - 106, y + 4, 88, 26}, "retry", c.outputErrorText())
	}
	return 34
}

func (v *View) outputErrorText() string {
	if v.outputError != nil {
		return v.outputError.Error()
	}
	return ""
}
