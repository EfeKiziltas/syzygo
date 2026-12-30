package ui

import (
	"image"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

type View struct {
	lab                               *labView
	access                            *accessState
	nativePanels                      bool
	panelSerial                       uint64
	menuEvents                        []MenuAction
	menuVersion, actionsSince         uint64
	menuBlocked, menuPlaying          bool
	playPressed                       bool
	session                           *app.Session
	home                              *app.Home
	alerts                            notices
	saveNotice                        saveNotice
	noticePage                        int
	details                           *noticeDetails
	discardRisk                       string
	discardHint                       string
	question                          uint64
	windowClose, quitHeld             bool
	light                             bool
	theme                             *material.Theme
	artwork                           artwork
	scorePage                         pageArt
	icons                             map[iconKey]*widget.Icon
	iconScale                         float32
	controls                          map[string]*control
	sliders                           map[string]*slider
	rows                              map[document.ID]*rowState
	list                              layout.List
	scroll                            *scrollState
	explanation                       conflictSize
	state                             player.State
	awaitingUntil                     time.Time
	output                            outputReadout
	inspector                         document.ID
	reveal                            document.ID
	order                             reorder
	nav                               navigation
	number                            *numberEdit
	textInput                         *textKeys
	edit                              editGesture
	drag                              *dragEdit
	released                          *dragHandle
	masterEQ, folded, focused, typing bool
	page                              int
	mark                              hoverArea
	tip                               hoverTip
	focusOverview                     bool
	follow                            bool
	peak                              float32
	peakAt                            time.Time
	pendingKnob                       *knobEdit
	ready                             bool
	changedOutput                     bool
	outputError                       error
	Retry                             bool
	dialog                            *dialog
	chooser                           *chooser
	shelf                             storage.Shelf
	supplied                          storage.Shelf
	shelfPath                         string
	shelfIssue                        string
	jobs                              chan fileResult
	working                           fileAction
	percent                           atomic.Int32
	busy                              bool
	closePending, confirmClose        bool
	openAfterSave                     string
	CloseApproved                     bool
	invalidate                        func()
}

func New(s *app.Session, invalidate func()) *View {
	s.OnSamples(invalidate)
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	v := &View{session: s, alerts: make(notices), theme: th, follow: true,
		controls: make(map[string]*control), sliders: make(map[string]*slider),
		rows: make(map[document.ID]*rowState), list: layout.List{Axis: layout.Vertical},
		jobs: make(chan fileResult, 1), invalidate: invalidate}
	v.SetLight(false)
	if list, err := storage.Supplied(); err != nil {
		v.alerts.post("Supplied instruments", failure, err.Error())
	} else {
		v.supplied = list
	}
	return v
}

func (v *View) Title() string {
	if v.lab == nil {
		return v.session.WindowTitle()
	}
	title := v.lab.work.Current.Row().Name()
	if v.lab.work.Unsaved() > 0 {
		title += " •"
	}
	return title + " — Sound Lab"
}

func (v *View) Connect(p *player.Player, autoplay bool) {
	if v.lab != nil {
		v.session.Player = p
	} else {
		v.session.Connect(p)
	}
	v.Output(nil)
	if autoplay && v.lab == nil && v.session.Offer == nil && !v.CloseApproved {
		v.session.WantPlay = true
	}
}

func (v *View) Stop() {
	v.cancelAuditions()
	if v.lab != nil {
		v.lab.audio.Stop()
	}
	v.session.Stop()
}

// Output is called on the window goroutine. Reconnecting always requires
// another Play, including when a device vanished during a count-in.
func (v *View) Output(err error) {
	v.output = outputReadout{}
	v.awaitingUntil = time.Time{}
	// Retire queued key and pointer releases from the previous stream.
	// A focused editor elsewhere in the window remains intact.
	if err == nil || v.ready {
		for id := range v.controls {
			if id == "play" || id == "retry" || strings.HasSuffix(id, "/listen") {
				delete(v.controls, id)
			}
		}
		v.changedOutput = true
		v.retireMenu()
	}
	v.ready = err == nil
	v.outputError = err
	if err == nil {
		delete(v.alerts, "Audio")
	} else {
		v.alerts.follow("Audio", failure, "Audio unavailable · "+err.Error())
	}
	v.session.Stop()
	if err != nil {
		v.session.Player = new(player.Player)
	}
	if v.lab != nil {
		if err == nil {
			v.lab.audio.Connect(v.session.Player)
		} else {
			v.lab.audio.Connect(nil)
			if v.chooser != nil && v.chooser.mode == labCompare {
				v.chooser = nil
			}
		}
	}
	v.cancelAuditions()
}

// DisplayedPlayback returns the report used for the last layout. The
// audio device may have moved on by the time the window presents it.
func (v *View) DisplayedPlayback() player.State { return v.state }

func (v *View) Layout(gtx layout.Context) layout.Dimensions {
	if v.CloseApproved {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	gtx = fitWindow(gtx)
	v.tip = hoverTip{}
	v.continueDrag(gtx)
	v.keepReaderKeys(gtx)
	v.artwork.begin()
	v.playPressed = false
	v.syncMenu()
	defer v.syncMenu()
	if v.lab != nil {
		return v.layoutLab(gtx)
	}
	v.order.suppressRepeat(gtx)
	v.finishJob(gtx)
	if v.home != nil {
		for topic, text := range v.home.Changes() {
			level := failure
			if topic == "Session" || topic == "Recovery" {
				level = caution
			}
			v.alerts.follow(topic, level, text)
		}
	}
	before := v.session.Editor.Pattern()
	size := gtx.Constraints.Max
	v.focused, v.typing = false, false
	v.state = v.session.Player.AudibleState()
	v.updatePeak(gtx.Now)
	c := canvas{View: v, gtx: gtx, filesReady: !v.busy, width: max(MinWidth, int(gtx.Metric.PxToDp(size.X)))}
	if v.modalOpen() {
		if v.drag != nil {
			v.endEdit()
		}
	} else {
		v.readInputs(gtx)
	}
	c = c.beginControls()
	commands := c.gtx
	c.gtx = c.patternInput()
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

	c.readInspector()
	v.session.RefreshScore()
	p := v.session.Editor.Pattern()
	g := c.geometry()
	h := max(1, size.Y-c.px(y))
	var heights [document.MaxTracks + 3]int
	c.fitFocusedRow(h, heights[:len(p.Tracks)+3])
	if v.reveal != 0 {
		c.showRow(p, g, h)
		v.reveal = 0
	}
	body := c.gtx
	body.Constraints = layout.Exact(image.Pt(size.X, h))
	pos := op.Offset(image.Pt(0, c.px(y))).Push(gtx.Ops)
	var plot cyclePlot
	beforeScroll := v.list.Position
	v.list.Layout(body, len(p.Tracks)+3, func(ctx layout.Context, i int) layout.Dimensions {
		row := canvas{View: v, gtx: ctx, width: c.width, slot: i}
		var height int
		switch i {
		case 0:
			height = row.columns(g)
		case len(p.Tracks) + 1:
			height = row.addTrack()
		case len(p.Tracks) + 2:
			height = row.overview(len(p.Tracks), &plot)
		default:
			height = row.track(g, p, i-1)
		}
		heights[i] = c.px(height)
		return layout.Dimensions{Size: image.Pt(size.X, heights[i])}
	})
	cursorVisible := false
	if plot.y != 0 {
		overview := c
		overview.slot = len(p.Tracks) + 2
		offset := rowTop(v.list.Position, heights[:], overview.slot)
		v.mark.scrollTo(c.px(y) + offset)
		cursorVisible = overview.drawPlot(plot, p, offset, h)
	}
	pos.Pop()
	c.reorderTracks(p, g, heights[:], c.px(y), size.Y)
	c.completeHeights(p, g, heights[:])
	c.scrollbar(y, heights[:len(p.Tracks)+3], "Tracks and overview")

	c.gtx = commands
	refresh := c.finishCommands(gtx, before)
	// Choosing a sound, applying a name or loading a recording can
	// change a clean pattern. Let those dialogs finish before Quit.
	editDialog := v.chooser != nil || v.dialog != nil && v.dialog.action == loadSample
	if !editDialog {
		v.closeInput(gtx)
	}
	c.prepareDialog(gtx)
	if v.session.Offer != nil {
		modal := c
		modal.gtx = gtx
		modal.recoveryDialog(c.dp(size.Y))
	} else if v.details != nil {
		modal := c
		modal.gtx = gtx
		modal.readNotice(c.dp(size.Y))
	} else if v.confirmClose {
		modal := c
		modal.gtx = gtx
		modal.bound(v.question).closeDialog(c.dp(size.Y))
	} else if v.chooser != nil {
		modal := c
		modal.gtx = gtx
		if v.busy && v.working == shelfChange {
			modal.gtx = gtx.Disabled()
		}
		modal.bound(v.chooser).choiceDialog(c.dp(size.Y))
	} else if v.dialog != nil {
		modal := c
		if !v.busy || v.waitingForSave() {
			modal.gtx = gtx
		}
		modal.bound(v.dialog).fileDialog(c.dp(size.Y))
	}
	c.drawTooltip(c.px(y), heights[:])
	v.navigate(gtx, c.px(y), heights[:len(p.Tracks)+3], beforeScroll)
	if v.access != nil {
		canvas{View: v, gtx: gtx, width: c.width}.finishAccess(c.px(y), heights[:], refresh)
	}
	v.finishScroll(heights[:len(p.Tracks)+3])
	v.finishInputs(gtx)
	if editDialog {
		v.closeInput(gtx)
	}
	if v.CloseApproved {
		v.session.Stop()
		return layout.Dimensions{Size: size}
	}
	v.afterFile()
	v.changedOutput = false
	v.settleKnob(gtx)
	v.retireControls()
	retry := v.session.FlushAt(gtx.Now)
	if text, changed := v.session.SampleNotice(); changed {
		v.alerts.post("Samples", caution, text)
		gtx.Execute(op.InvalidateCmd{})
	}
	if v.home != nil && !v.CloseApproved {
		v.home.Update(v.session)
	}
	if !v.session.Editor.Pattern().Equal(before) {
		if len(v.rows) > document.MaxTracks {
			for id := range v.rows {
				if !v.session.Editor.Retains(id) {
					delete(v.rows, id)
				}
			}
		}
		gtx.Execute(op.InvalidateCmd{})
	}
	if !retry.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: retry})
	} else {
		v.schedulePlayback(gtx, cursorVisible || masterMeterWidth(c.width) > 0)
	}
	return layout.Dimensions{Size: size}
}

// Finish local input, including a press and release between frames,
// before Undo, Save or Quit.
func (c canvas) finishCommands(gtx layout.Context, initial document.Pattern) bool {
	// A reader press can open the edit or press Apply. In either
	// case Save beside that press belongs to this edit, before the
	// change of dialog retires its menu.
	if a := c.access; c.canSaveEdit() && a != nil && a.committing && len(a.pending) > 0 {
		if cmd := a.pending[0]; cmd.menu.Name == "save" {
			a.dispatchMenu(c, 0, cmd)
		}
	}
	if !c.modalOpen() {
		if c.access != nil {
			// The controls above have now consumed the reader's last press.
			c.access.committing = false
		}
		c.shortcuts(c.nav.file, initial)
	}
	c.nav.file = key.Event{}
	c.nav.queuedFile = false
	if n := len(c.menuEvents); n != 0 || c.order.drop || c.order.keyMove != 0 {
		before := c.session.Editor.Pattern()
		c.finishMove(gtx)
		c.applyMenu(n)
		return !c.session.Editor.Pattern().Equal(before)
	}
	return false
}

// Register any new dialog immediately so the next keystroke reaches its field.
func (c canvas) prepareDialog(gtx layout.Context) {
	if !c.nav.modal && c.modalOpen() {
		if c.cancelModal() {
			if !c.nav.pointer {
				c.nav.restore = c.nav.last
			}
			return
		}
		// A sheet can close before the next layout. Retire presses
		// on the covered controls as soon as the sheet opens.
		clear(c.controls)
		clear(c.sliders)
	}
	if c.modalOpen() {
		c.nav.scope(true)
		c.access.reset()
		c.shield(gtx)
	}
}

var (
	undoKey     = key.Filter{Name: "Z", Required: key.ModShortcut, Optional: key.ModShift}
	openKey     = key.Filter{Name: "O", Required: key.ModShortcut}
	saveKey     = key.Filter{Name: "S", Required: key.ModShortcut, Optional: key.ModShift}
	exportKey   = key.Filter{Name: "E", Required: key.ModShortcut, Optional: key.ModShift}
	overviewKey = key.Filter{Name: "E", Required: key.ModShortcut | key.ModAlt}
)

func (c canvas) shortcuts(file key.Event, before document.Pattern) {
	// A file shortcut has already moved focus away from the editor.
	// Keep any earlier Save, then leave Escape and Undo for the dialog.
	var until key.FocusFilter
	if file.Name != "" {
		until.Target = fileInput{}
	}
	var tap pointer.Filter
	if c.lab == nil && file.Name == "" && !c.fileCommandReady() {
		tap = tapEvents
	}
	for {
		ev, ok := c.gtx.Event(
			until, tap,
			withRelease(nil, key.NameSpace),
			key.Filter{Name: key.NameEscape},
			undoKey,
			key.Filter{Name: "N", Required: key.ModShortcut},
			saveKey, openKey, exportKey, overviewKey,
		)
		if !ok {
			break
		}
		if f, ok := ev.(key.FocusEvent); ok && f.Focus {
			break
		}
		if p, ok := ev.(pointer.Event); ok && p.Kind != pointer.Cancel {
			tap.Target = nil
		}
		if k, ok := ev.(key.Event); ok {
			// A tap before Save must finish first. If Save came first,
			// keep the copy from before the controls read that tap.
			if tap.Target != nil && k.State == key.Press && k.Name == "S" && k.Modifiers == key.ModShortcut &&
				!c.busy && c.session.Path != "" && len(c.menuEvents) == 0 && !c.access.busy() {
				if _, later := c.gtx.Event(tap); later {
					c.savePattern(before)
					continue
				}
			}
			c.shortcut(k)
		}
	}
	if file.Name != "" {
		c.shortcut(file)
	}
}

func historyCommand(k key.Event) string {
	if k.Modifiers.Contain(key.ModShift) {
		return "redo"
	}
	return "undo"
}

func fileCommand(k key.Event) string {
	switch k.Name {
	case "O":
		return "open"
	case "S":
		if k.Modifiers.Contain(key.ModShift) {
			return "saveAs"
		}
		return "save"
	case "E":
		if k.Modifiers.Contain(key.ModAlt) {
			return "svg"
		}
		if k.Modifiers.Contain(key.ModShift) {
			return "wav"
		}
		return "midi"
	}
	return ""
}

func (v *View) spacePressed(k key.Event) bool {
	was := v.nav.space.down
	v.nav.space.down = k.State == key.Press
	return !was && v.nav.space.down && !v.changedOutput && k.Modifiers == 0
}

func (c canvas) shortcut(k key.Event) {
	v := c.View
	gtx := c.gtx
	if k.Name == key.NameSpace && !v.spacePressed(k) {
		return
	}
	if k.State != key.Press {
		return
	}
	var action string
	switch k.Name {
	case key.NameEscape:
		if v.order.from != 0 {
			v.order.cancel()
		} else {
			action = "escape"
		}
	case key.NameSpace:
		if !v.focused && !v.typing {
			action = "play"
		}
	case "Z":
		if !v.typing {
			action = historyCommand(k)
		}
	case "N":
		if v.lab != nil {
			action = "new"
		}
	default:
		action = fileCommand(k)
	}
	if action != "" {
		v.queueCommand(MenuAction{Name: action, Version: v.menuVersion})
	}
	gtx.Execute(op.InvalidateCmd{})
}
