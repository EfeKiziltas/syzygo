package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// Stop and an output change take priority over edits still waiting for
// Gio. Keep the edits, but discard their requests to play a sound.
func (v *View) cancelAuditions() {
	v.pendingKnob = nil
	if a := v.access; a != nil {
		a.quiet = true
		for i := range a.pending {
			a.pending[i].quiet = true
		}
	}
}

func (v *View) canPreview() bool {
	stopping := v.playPressed && !v.session.WantPlay
	return v.ready && !v.changedOutput && !stopping && (v.access == nil || !v.access.quiet)
}

func (v *View) hearChange(before document.Track) {
	if v.lab != nil {
		v.hearLabChange(before)
		return
	}
	if v.canPreview() {
		v.session.HearChange(before)
	}
}

func (c canvas) listen(b box, t document.Track, id, name string, tint ink) {
	p := c.session.Editor.Pattern()
	i := p.Index(t.ID)
	available := i >= 0 && p.Audible(i) && c.ready
	hint := "Play one accent through this track’s mix"
	if !c.ready {
		hint = "Audio unavailable. Reconnect the output to listen."
	} else if !available {
		hint = "Unmute this track and include it in the solo mix to listen."
	}
	if hit, _ := c.hit(b, id+"listen", name+"Listen. "+hint, available); hit && c.canPreview() {
		if k := c.pendingKnob; k != nil && k.before.ID == t.ID {
			c.pendingKnob = nil
		}
		c.session.Listen(t)
	}
	if !available {
		tint = grey
	}
	c.fill(b, 6, alpha(tint, 30))
	c.centreLabel(b, "Listen", 14, tint)
	c.hint(b, id+"listen", hint)
}

// Compare the finished gesture with its starting sound. Moving a knob back
// to the original value or undoing it before it settles should be silent.
type knobEdit struct {
	before  document.Track
	target  document.SoundTarget
	control *slider
	due     time.Time
}

func (c canvas) queueKnob(t document.Track, id string) {
	if !c.canPreview() || c.session.WantPlay {
		return
	}
	s := c.sliders[id]
	if prev := c.pendingKnob; prev == nil || prev.control != s {
		c.pendingKnob = &knobEdit{before: t, target: c.session.Editor.Target(t), control: s}
	}
	c.pendingKnob.due = c.gtx.Now.Add(350 * time.Millisecond)
}

func (v *View) settleKnob(gtx layout.Context) {
	k := v.pendingKnob
	if k == nil {
		return
	}
	if _, err := v.session.Editor.Selected(k.target); err != nil || v.session.WantPlay || v.CloseApproved || !v.ready {
		v.pendingKnob = nil
		return
	}
	if k.control.Dragging() {
		return
	}
	if gtx.Focused(&k.control.tag) && gtx.Now.Before(k.due) {
		gtx.Execute(op.InvalidateCmd{At: k.due})
		return
	}
	v.pendingKnob = nil
	v.hearChange(k.before)
}
