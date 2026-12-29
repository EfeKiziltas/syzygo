package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

const (
	frameInterval = time.Second / 60
	maximumWait   = time.Second / 4
)

// A moving score cursor or level meter needs regular frames. Otherwise
// wait for the next square or beat and the buffer that reports it.
// Gio keeps earlier deadlines for input, worker progress and notices.
func (v *View) schedulePlayback(gtx layout.Context, continuous bool) {
	s := v.session
	if !v.ready || !s.WantPlay && !v.state.Playing {
		v.awaitingUntil = time.Time{}
		return
	}
	wait := frameInterval
	if s.WantPlay != v.state.Playing || s.Player.Awaiting(v.state) {
		// Check promptly after Play, Stop or an edit. A delayed device
		// should not keep the editor drawing at 60 Hz indefinitely.
		if v.awaitingUntil.IsZero() {
			v.awaitingUntil = gtx.Now.Add(maximumWait)
		}
		if !gtx.Now.Before(v.awaitingUntil) {
			wait = maximumWait
		}
	} else {
		v.awaitingUntil = time.Time{}
		if !continuous {
			wait = nextMove(v.state)
		}
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(wait)})
}

func nextMove(s player.State) time.Duration {
	// A new track clock can take effect before the next pad. Wait for
	// its first audible report before predicting the next change.
	if s.ClockPending {
		return frameInterval
	}
	change := s.Position.UntilChange(s.Plan)
	return max(frameInterval, min(maximumWait, change+s.Timing.Buffer()))
}
