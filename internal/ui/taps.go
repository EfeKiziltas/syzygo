package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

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
	if s := v.sliders[site.id]; s != nil && &s.tag == site.tag && site.adjustment > 0 {
		return tapTarget{slider: s, adjustment: site.adjustment}
	}
	w := v.controls[site.id]
	if w == nil || &w.Clickable != site.tag || !w.enabled {
		return tapTarget{}
	}
	switch {
	case w.trackAction.kind != 0 || w.step.delta != 0:
		return tapTarget{button: w}
	case site.id == "undo", site.id == "redo", site.id == "save" && v.session.Path != "":
		return tapTarget{button: w, command: site.id}
	}
	return tapTarget{}
}

// Stop the previous field at the first tap. The notice already follows
// every press until release, independently of the markers for Save.
func (v *View) startTap(gtx layout.Context) bool {
	if v.lab != nil || v.nav.file.Name != "" || len(v.menuEvents) != 0 || v.access.busy() {
		return false
	}
	p := v.saveNotice.next(gtx)
	return p.Kind != 0 && v.tapAt(p) != (tapTarget{})
}

// Layout order can differ from click order. Finish a tap before the next
// press or command, leaving the trailing click for its usual widget.
// This also keeps two consecutive clicks on one button distinct.
func (v *View) finishTaps(gtx layout.Context) {
	var save event.Filter
	if v.session.Path != "" && !v.busy {
		save = namedSave
	}
	var press, pending pointer.Event
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: savePress{}, Kinds: pointer.Press | pointer.Release}, save, undoKey)
		if !ok {
			return
		}
		if k, ok := ev.(key.Event); ok && k.State != key.Press {
			continue
		}
		if pending.Kind != 0 {
			v.finishTap(gtx, pending)
			pending = pointer.Event{}
		}
		switch p := ev.(type) {
		case key.Event:
			if p.Name == "S" {
				v.save()
			} else {
				canvas{gtx: gtx, View: v}.command(MenuAction{Name: historyCommand(p)})
			}
		case pointer.Event:
			switch p.Kind {
			case pointer.Press:
				press = p
				if p.Buttons.Contain(pointer.ButtonSecondary) || v.tapAt(p).slider != nil {
					v.finishTap(gtx, p)
				}
			case pointer.Release:
				if press.Kind == 0 {
					pending = p
				} else if !press.Buttons.Contain(pointer.ButtonSecondary) {
					target := v.tapAt(press)
					if target.button != nil && target == v.tapAt(p) {
						pending = press
					}
				}
				press = pointer.Event{}
			case pointer.Cancel:
				press = pointer.Event{}
			}
		}
	}
}

func (v *View) finishTap(gtx layout.Context, press pointer.Event) {
	target := v.tapAt(press)
	if s := target.slider; s != nil {
		// readInputs has already finished a drag begun in a previous frame.
		if press.Kind == pointer.Release {
			return
		}
		n := v.nav.adjustments[target.adjustment-1]
		if s.source.field != 0 {
			n = s.source.bind(v)
		}
		if n.set != nil {
			v.trackDrag(gtx, &s.drag, n, s.span)
		}
		return
	}
	w := target.button
	if w == nil || press.Kind == pointer.Release && !w.Pressed() {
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
	v.endEdit()
	gtx.Execute(op.InvalidateCmd{})
	switch {
	case w.trackAction.kind != 0:
		w.trackAction.apply(v.session.Editor, secondary)
	case secondary:
		return
	case target.command != "":
		canvas{gtx: gtx, View: v}.command(MenuAction{Name: target.command})
	default:
		n := w.step.source.bind(v)
		n.add(w.step.delta)
	}
}
