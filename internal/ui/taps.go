package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

type tapKind uint8

const (
	tapPad tapKind = iota + 1
	tapMute
	tapSolo
)

// A button and a quick second tap use the same edit. Keep the track ID
// and the step index, so a change of row cannot redirect a press.
type trackAction struct {
	id   document.ID
	kind tapKind
	step int
}

func (c canvas) trackButton(id string, a trackAction, click, clear bool) {
	c.controls[id].trackAction = a
	if click || clear {
		a.apply(c.session.Editor, clear)
	}
}

func (a trackAction) apply(e *document.Editor, clear bool) {
	if clear && a.kind != tapPad {
		return
	}
	e.EditTrack(a.id, func(t *document.Track) {
		switch a.kind {
		case tapMute:
			t.Muted = !t.Muted
		case tapSolo:
			t.Solo = !t.Solo
		case tapPad:
			if a.step >= len(t.Cell) {
				return
			}
			next := t.Cell.At(a.step).Next()
			if clear {
				next = music.Rest
			}
			t.SetCell(t.Cell.Set(a.step, next))
		}
	})
}

type stepButton struct {
	source setting
	delta  int
}

func (c canvas) bindSteps(minus, plus string, source setting) {
	c.controls[minus].step = stepButton{source, -1}
	c.controls[plus].step = stepButton{source, 1}
}

// A hit identifies a candidate only. Before editing, the original
// control must also report the click or drag.
type tapTarget struct {
	button     *control
	command    string
	slider     *slider
	adjustment int
}

func (v *View) tapAt(p pointer.Event) tapTarget {
	site := v.nav.at(p)
	if site.id == "play" {
		return tapTarget{command: site.id}
	}
	if s := v.sliders[site.id]; s != nil && &s.tag == site.tag && site.adjustment > 0 {
		return tapTarget{slider: s, adjustment: site.adjustment}
	}
	return v.buttonTap(site)
}

func (v *View) enabledButton(site focusSite) *control {
	w := v.controls[site.id]
	if w == nil || &w.Clickable != site.tag || !w.enabled {
		return nil
	}
	return w
}

func (v *View) buttonTap(site focusSite) tapTarget {
	w := v.enabledButton(site)
	if w == nil {
		return tapTarget{}
	}
	switch {
	case w.editsValue():
		return tapTarget{button: w}
	case site.id == "undo", site.id == "redo", site.id == "save" && v.session.Path != "":
		return tapTarget{button: w, command: site.id}
	}
	return tapTarget{}
}

// A tap can come between typing in two fields, or two visits to the
// same field. Close the first edit at the press. Return true when a
// number has already reopened, so the caller leaves its typing alone.
func (v *View) readTaps(gtx layout.Context, r *rowState) bool {
	previous := v.number
	if v.textFocused(gtx) {
		number := previous != nil && gtx.Focused(&previous.field)
		v.releaseFocus(gtx)
		if number {
			v.readNumber(gtx, leavingField|keysOnly)
		} else {
			v.readNotation(gtx, r, leavingField|keysOnly)
		}
	}
	field := v.finishTaps(gtx)
	if previous == nil || field != &previous.field || firstPointer(gtx, presses(fieldPress{field})).Kind != pointer.Press {
		return false
	}
	// The old editor is still on screen. The preceding action may
	// have changed its value or removed its owner.
	if n := previous.source.bind(v); n.set != nil {
		gtx.Execute(key.FocusCmd{Tag: fieldButton{}})
		canvas{View: v, gtx: gtx}.openNumber(previous.id, previous.source, n, nil)
	}
	return true
}

func (v *View) canReadTaps() bool {
	return v.lab == nil && v.nav.file.Name == "" && len(v.menuEvents) == 0 && !v.access.busy()
}

// The notice follows each press and release independently of Save.
// Use it to stop typing at the first tap, including after a caret move.
func (v *View) startTap(gtx layout.Context, down, p pointer.Event) bool {
	// A button held across frames can be released over empty space.
	// Keep any following Save ahead of a fresh click on that button.
	if p.Kind == pointer.Release && down.Kind == pointer.Press && v.tapAt(down).button != nil {
		return true
	}
	if field, ok := v.nav.at(p).tag.(*widget.Editor); ok && gtx.Focused(field) {
		return v.tapAfterField(gtx)
	}
	return v.tapAt(p) != (tapTarget{})
}

func (v *View) tapAfterField(gtx layout.Context) bool {
	if !v.canReadTaps() {
		return false
	}
	if v.saveNotice.down.Kind == pointer.Press {
		v.saveNotice.next(gtx)
	}
	changed, p := v.nextChange(gtx, v.nav.focused(gtx), true)
	if changed {
		return false
	}
	if p.Kind != pointer.Press || v.tapAt(p) == (tapTarget{}) {
		return false
	}
	retireFieldTap(gtx)
	return true
}

// The field keeps its real click. Retire only the markers for
// that click, leaving subsequent taps and commands in order.
func retireFieldTap(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(tapEvents)
		if !ok || ev.(pointer.Event).Kind == pointer.Release {
			return
		}
	}
}

var tapEvents = pointer.Filter{Target: savePress{}, Kinds: pointer.Press | pointer.Release}

// Clickable.Clicked reads up to the next completed click, even past
// a cancelled press. Only ask after a release on the original button.
// For a press in an earlier frame the widget remembers whether it is held.
func (v *View) tapRelease(down, up pointer.Event) (focusSite, pointer.Event) {
	if up.Kind != pointer.Release {
		return focusSite{}, pointer.Event{}
	}
	site := v.nav.at(up)
	w := v.enabledButton(site)
	if w == nil {
		return focusSite{}, pointer.Event{}
	}
	if down.Kind == 0 && w.Pressed() {
		return site, up
	}
	if down.Kind == pointer.Press && down.PointerID == up.PointerID &&
		(down.Source != pointer.Mouse || down.Buttons == pointer.ButtonPrimary) && v.nav.at(down).tag == site.tag {
		return site, down
	}
	return focusSite{}, pointer.Event{}
}

// Layout order can differ from click order. Finish a tap before the next
// press or command, leaving the trailing click for its usual widget.
// Stop at the next field and return its editor if already on screen.
func (v *View) finishTaps(gtx layout.Context) *widget.Editor {
	var press, pending pointer.Event
	c := canvas{View: v, gtx: gtx}
	previous := v.nav.focused(gtx)
	filters := [6 + len(adjustmentKeys)]event.Filter{
		tapEvents, undoKey, saveKey, openKey, exportKey, overviewKey,
	}
	n := 2
	if !v.busy {
		n = 6
	}
	if previous.adjustment > 0 {
		n += copy(filters[n:], adjustmentKeys[:])
	}
	for {
		ev, ok := gtx.Event(filters[:n]...)
		if !ok {
			return nil
		}
		if k, ok := ev.(key.Event); ok {
			if isNudge(k.Name) {
				c.editKey(previous, k)
				continue
			}
			if !v.filePress(gtx, k) {
				continue
			}
		}
		if pending.Kind != 0 {
			v.finishTap(gtx, pending)
			pending = pointer.Event{}
		}
		switch p := ev.(type) {
		case key.Event:
			if v.asksPath(fileCommand(p)) {
				v.deferFileKey(gtx, previous, p)
				return nil
			}
			if p.Name == "S" {
				v.save()
			} else {
				c.command(MenuAction{Name: historyCommand(p)})
			}
		case pointer.Event:
			switch p.Kind {
			case pointer.Press:
				previous = focusSite{}
				site := v.nav.at(p)
				if e, ok := site.tag.(*widget.Editor); ok {
					return e
				}
				if site.opensField {
					v.fileClick(gtx, p)
					return nil
				}
				press = p
				if p.Buttons.Contain(pointer.ButtonSecondary) || v.tapAt(p).slider != nil {
					v.finishTap(gtx, p)
				}
			case pointer.Release:
				_, pending = v.tapRelease(press, p)
				press = pointer.Event{}
			case pointer.Cancel:
				press = pointer.Event{}
			}
		}
	}
}

func (v *View) finishTap(gtx layout.Context, press pointer.Event) {
	target := v.tapAt(press)
	if target.command == "play" {
		canvas{View: v, gtx: gtx}.playClick()
		return
	}
	if s := target.slider; s != nil {
		n := v.nav.adjustments[target.adjustment-1].bind(canvas{View: v, gtx: gtx})
		if n.set != nil {
			v.trackDrag(gtx, &s.drag, n, s.span)
		}
		return
	}
	w := target.button
	if w == nil {
		return
	}
	secondary := press.Buttons.Contain(pointer.ButtonSecondary)
	if !secondary && !w.Clicked(gtx) {
		return
	}
	if press.Kind == pointer.Press {
		// Retire the matching press too. A right click uses this alone.
		_, ok := gtx.Event(presses(&w.secondary))
		if secondary && !ok {
			return
		}
	}
	v.pointerFocus(gtx)
	gtx.Execute(op.InvalidateCmd{})
	target.apply(canvas{gtx: gtx, View: v}, secondary)
}

func (w *control) editsValue() bool {
	return w != nil && (w.trackAction.kind != 0 || w.step.delta != 0)
}

// A click on the toolbar always acts on the pattern. Gio can still
// report text focus until the next layout.
func (target tapTarget) apply(c canvas, secondary bool) {
	if target.command != "" {
		if secondary {
			return
		}
		if target.command == "save" {
			c.endEdit()
			c.save()
		} else {
			c.patternHistory(target.command)
		}
		return
	}
	w := target.button
	c.endEdit()
	if w.trackAction.kind != 0 {
		w.trackAction.apply(c.session.Editor, secondary)
	} else if !secondary {
		n := w.step.source.bind(c.View)
		n.add(w.step.delta)
	}
}

// Recognise the release on the original file button. The first
// complete click owns the sheet, regardless of toolbar layout.
func (v *View) fileClick(gtx layout.Context, p pointer.Event) bool {
	site := v.nav.at(p)
	if !site.opensField || !v.asksPath(site.id) || !v.canReadTaps() {
		return false
	}
	var down pointer.Event
	if p.Kind == pointer.Press {
		down = p
	}
	for {
		ev, ok := gtx.Event(tapEvents)
		if !ok {
			return false
		}
		next := ev.(pointer.Event)
		if next.Kind == pointer.Press {
			down = next
			continue
		}
		hit, click := v.tapRelease(down, next)
		down = pointer.Event{}
		if click.Kind == 0 || hit.tag != site.tag {
			continue
		}
		if !v.controls[site.id].Clicked(gtx) {
			return false
		}
		v.menuEvents = append(v.menuEvents, MenuAction{Name: site.id, Version: v.menuVersion, pointer: true})
		return true
	}
}

// A reader edit can delay the sheet for another frame. Retire
// clicks on controls the sheet is about to cover. Keep Stop live.
func (v *View) coveredTap(gtx layout.Context, down *pointer.Event, p pointer.Event) {
	if p.Kind == pointer.Press {
		*down = p
		site := v.nav.at(p)
		if s := v.sliders[site.id]; s != nil && &s.tag == site.tag {
			gtx.Event(presses(&s.drag))
		} else if w := v.enabledButton(site); w != nil && !(site.id == "play" && v.session.WantPlay) {
			gtx.Event(presses(&w.secondary))
			if site.adjustment != 0 {
				gtx.Event(presses(&w.drag))
			}
		}
		return
	}
	site, click := v.tapRelease(*down, p)
	*down = pointer.Event{}
	if click.Kind != 0 && !(site.id == "play" && v.session.WantPlay) {
		v.controls[site.id].Clicked(gtx)
	}
}
