package ui

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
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

func TestKnobAudition(t *testing.T) {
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
