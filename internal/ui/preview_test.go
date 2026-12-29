package ui

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

func (w *testWindow) expectSound(t *testing.T, want bool) {
	t.Helper()
	buf := make([]float32, 2048)
	w.session.Player.Render(buf)
	if heard := slices.ContainsFunc(buf, func(x float32) bool { return x != 0 }); heard != want || w.session.Player.State().Playing {
		t.Fatalf("got sound %t, wanted %t with stationary transport", heard, want)
	}
	w.session.Stop()
	if want {
		w.finishTail(t)
	}
}

// Keep one audition from disguising a second one. The kit sounds in
// these checks finish within four seconds on the simulated device.
func (w *testWindow) finishTail(t *testing.T) {
	t.Helper()
	p := w.session.Player
	var buf [2048]float32
	for i := 0; i < 4*p.Rate(); i += len(buf) {
		p.Render(buf[:])
	}
	if p.State().Playing || buf != [2048]float32{} {
		t.Fatal("still sounding after the last hit")
	}
}

func TestListenAndDisconnect(t *testing.T) {
	w := window(t, 1200, 1020)
	w.session.Attach(new(app.Library))
	w.activate(t, "2/sound")
	w.activate(t, "2/preset2")
	w.expectSound(t, true)
	w.activate(t, "2/preset2")
	w.expectSound(t, false)
	w.activate(t, "undo")
	w.expectSound(t, false)
	w.activate(t, "2/listen")
	w.expectSound(t, true)
	w.activate(t, "2/mute")
	w.activate(t, "2/listen")
	w.expectSound(t, false)
	w.activate(t, "2/mute")
	w.activate(t, "1/solo")
	w.activate(t, "2/listen")
	w.expectSound(t, false)
	w.activate(t, "1/solo")
	w.activate(t, "2/listen")
	w.Output(errors.New("disconnected"))
	w.frame()
	w.activate(t, "2/listen")
	w.Output(nil)
	w.frame()
	w.expectSound(t, false)
	w.activate(t, "2/listen")
	w.expectSound(t, true)
	w.activate(t, "metro")
	w.expectSound(t, false)
	for range 3 {
		w.activate(t, "click.tone")
		w.expectSound(t, true)
	}
}

func TestStopBeforePendingPreviews(t *testing.T) {
	for _, mode := range []string{"button", "menu", "output change"} {
		t.Run(mode, func(t *testing.T) {
			// A replacement player synthesises the kit on a worker.
			// Advance the notification deadline only when it is idle.
			synctest.Test(t, func(t *testing.T) { checkPendingPreviews(t, mode) })
		})
	}
}

func checkPendingPreviews(t *testing.T, mode string) {
	w := window(t, 1200, 1020)
	s := w.session
	s.Attach(new(app.Library))
	w.EnableAccess(true)
	w.activate(t, "metro")
	w.activate(t, "1/sound")
	if mode != "output change" {
		w.menu("play")
	}
	// Delay the first buffer until after Stop to exclude any
	// tails from earlier strokes.
	tone, sound := s.Practice.Sound, s.Editor.Pattern().Tracks[0].Sound
	w.QueueAccess(AccessAction{ID: w.accessItem(t, "slider", "Master tempo").ID, Action: "increment"})
	for _, name := range []string{"1/listen", "click.tone", "1/preset1"} {
		b := w.controls[name]
		if b == nil || w.access.ids[&b.Clickable] == 0 {
			t.Fatal("missing", name)
		}
		w.QueueAccess(AccessAction{ID: w.access.ids[&b.Clickable], Action: "press"})
	}
	switch mode {
	case "button":
		stop := AccessAction{ID: w.accessItem(t, "button", "Stop").ID, Action: "press"}
		w.QueueAccess(stop)
		w.QueueAccess(stop)
	case "menu":
		w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: "play"})
	case "output change":
		w.Connect(new(player.Player), false)
	}
	for frame := range 6 {
		w.frame()
		if w.Menu().Playing || s.Player.Requested() {
			t.Fatal("Stop delayed or replayed on frame", frame)
		}
	}
	p := s.Editor.Pattern()
	if p.BPM != 101 || s.Practice.Sound == tone || p.Tracks[0].Sound == sound {
		t.Fatal("lost a pending edit")
	}
	w.finishSamples(t)
	w.expectSound(t, false)
	w.assisted(w.accessItem(t, "button", "Track 1 Listen").ID, "press", "")
	w.finishSamples(t)
	w.expectSound(t, true)
}

func TestKnobAudition(t *testing.T) {
	// Advance the gesture clock explicitly. Slow synthesis under the
	// race detector must not consume the worker notification timeout.
	synctest.Test(t, checkKnobAudition)
}

func checkKnobAudition(t *testing.T) {
	w := window(t, 1200, 1020)
	w.session.Attach(new(app.Library))
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.finishSamples(t)
	w.activate(t, "1/make/note")
	w.activate(t, "choice/note/63")
	w.activate(t, "1/make/stroke")
	w.activate(t, "choice/other")
	w.expectSound(t, false)
	id := fmt.Sprintf("1/make/%d/seconds", w.session.Editor.Pattern().Tracks[0].Sound.ID)
	w.activate(t, id+"/value")
	w.inputChoice(t, "1.7")
	w.finishSamples(t)
	w.expectSound(t, true)
	w.activate(t, "1/make/listen")
	w.expectSound(t, true)
	tag := &w.sliders[id].tag
	w.router.Source().Execute(key.FocusCmd{Tag: tag})
	w.frame()
	for range 2 {
		w.shortcut(key.NameRightArrow, 0)
		w.finishSamples(t)
		if w.pendingKnob == nil {
			t.Fatal("missing settling timer")
		}
		w.now = w.now.Add(200 * time.Millisecond)
		w.frame()
		w.expectSound(t, false)
	}
	w.now = w.now.Add(200 * time.Millisecond)
	w.frame()
	w.expectSound(t, true)
	w.frame()
	w.expectSound(t, false)
	w.shortcut(key.NameLeftArrow, 0)
	w.router.Source().Execute(key.FocusCmd{})
	w.finishSamples(t)
	w.frame()
	w.expectSound(t, true)
	p := f32.Pt(220, 457)
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: p, Buttons: pointer.ButtonPrimary})
	w.frame()
	w.now = w.now.Add(time.Second)
	w.finishSamples(t)
	if w.pendingKnob == nil || !w.pendingKnob.control.Dragging() {
		t.Fatal("test missed the length slider")
	}
	w.expectSound(t, false)
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: p})
	w.frame()
	w.finishSamples(t)
	w.expectSound(t, true)
}
