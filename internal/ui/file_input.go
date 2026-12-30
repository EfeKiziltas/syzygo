package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
)

// A click can fall between two edits in the same frame. Keep the text
// up to the accepted press. The button still decides what to do with it.
type pathInput struct {
	buttons [2]*control
	pressed bool
	enter   bool
}

func (v *View) pathButtons() [2]*control {
	return [2]*control{v.controls["file.submit"], v.controls["file.saveFirst"]}
}

func (v *View) pathInput() *pathInput {
	d := v.dialog
	// Any edit retires a replacement decision. Let all those edits
	// through so the original button cannot overwrite a renamed file.
	if d.replace != nil || v.waitingForSave() {
		return nil
	}
	p := &pathInput{buttons: v.pathButtons(), enter: true}
	if d.action == openFile && v.session.Dirty() || d.action == svgFile && v.session.Score.Hidden != "" {
		p.enter = false
	}
	// The reader's composition marker has already separated earlier
	// typing into the field's batch. Leave later typing out of that batch.
	a := v.access
	if a != nil && len(a.pending) > 0 {
		cmd := a.pending[0]
		if cmd.afterText && cmd.Action == "press" && cmd.ID != 0 {
			for _, w := range p.buttons {
				if w != nil && a.ids[&w.Clickable] == cmd.ID {
					p.pressed = true
				}
			}
		}
	}
	return p
}

func fileRelease(w *control) pointer.Filter {
	return pointer.Filter{Target: &w.secondary, Kinds: pointer.Release}
}

func (p *pathInput) afterPress(gtx layout.Context, ev event.Event) bool {
	if p.pressed {
		return true
	}
	e, ok := ev.(pointer.Event)
	if !ok || e.Kind != pointer.Release {
		return false
	}
	// A release alone can end a cancelled drag. Require a real click,
	// then leave it with that same button for its normal binding check.
	for _, w := range p.buttons {
		if w != nil && w.Clicked(gtx) {
			w.Click()
			p.pressed = true
			break
		}
	}
	return true
}

// Register the releases on the first frame of each new button. Reader
// actions also need the position of a click in window coordinates.
func (c canvas) watchPath(b box) {
	for _, w := range c.pathButtons() {
		if w != nil {
			c.gtx.Event(fileRelease(w))
		}
	}
	if c.access == nil {
		return
	}
	defer clip.Rect(c.rect(b)).Push(c.gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(c.gtx.Ops).Pop()
	event.Op(c.gtx.Ops, savePress{})
	c.gtx.Event(tapEvents)
}
