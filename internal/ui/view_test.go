package ui

import (
	"errors"
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Exercise Gio's event router, including clipping and focus, without a
// display or audio device. Each frame advances a deterministic clock.
type testWindow struct {
	*View
	router input.Router
	ops    op.Ops
	size   image.Point
	now    time.Time
	wake   chan struct{}
}

func window(t *testing.T, width, height int) *testWindow {
	t.Helper()
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	w := &testWindow{size: image.Pt(width, height), now: time.Unix(1, 0), wake: make(chan struct{}, 1)}
	w.View = New(app.New(kit), func() {
		select {
		case w.wake <- struct{}{}:
		default:
		}
	})
	w.Output(nil)
	w.frame()
	w.frame()
	return w
}

func (w *testWindow) frame() {
	w.frameAtScale(1)
}

func (w *testWindow) frameAtScale(scale float32) {
	w.ops.Reset()
	w.now = w.now.Add(time.Second / 60)
	w.Layout(layout.Context{Ops: &w.ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(w.size), Now: w.now, Source: w.router.Source()})
	w.router.Frame(&w.ops)
}

func (w *testWindow) click(x, y int, buttons pointer.Buttons) {
	w.queueClick(x, y, buttons, 0)
	w.frame()
	w.frame()
}

func (w *testWindow) queueClick(x, y int, buttons pointer.Buttons, mods key.Modifiers) {
	pos := f32.Pt(float32(x), float32(y))
	w.router.Queue(
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: pos},
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: pos, Buttons: buttons, Modifiers: mods},
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: pos, Modifiers: mods})
}

func (w *testWindow) queueShortcut(k key.Name, mods key.Modifiers) {
	w.router.Queue(key.Event{Name: k, Modifiers: mods, State: key.Press}, key.Event{Name: k, Modifiers: mods, State: key.Release})
}

func (w *testWindow) shortcut(k key.Name, mods key.Modifiers) {
	w.queueShortcut(k, mods)
	w.frame()
	w.frame()
}

func TestPlayEditUndo(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	s.Attach(new(app.Library))
	w.click(78, 87, pointer.ButtonPrimary)
	out := make([]float32, 256)
	s.Player.Render(out)
	start := s.Player.State()
	if !start.Playing {
		t.Fatal("Play did not start the audio")
	}
	w.click(279, 203, pointer.ButtonPrimary)
	s.Player.Render(out)
	if s.Editor.Pattern().Tracks[0].Cell != "g.x.x.." || s.Player.State().Plan.Parts[0].Cell != "g.x.x.." {
		t.Fatal("pad edit never reached the renderer", s.Editor.Pattern().Tracks[0].Cell)
	}
	w.click(1032, 24, pointer.ButtonPrimary)
	s.Player.Render(out)
	if s.Dirty() || s.Player.State().Plan.Parts[0].Cell != "X.x.x.." || s.Player.State().Position.Beat <= start.Position.Beat {
		t.Fatal("Undo failed to restore the pattern during playback")
	}
	w.click(279, 203, pointer.ButtonSecondary)
	if s.Editor.Pattern().Tracks[0].Cell != "..x.x.." {
		t.Fatal("secondary click did not clear the step")
	}
	w.click(78, 87, pointer.ButtonPrimary)
	s.Player.Render(out)
	if s.Player.State().Playing {
		t.Fatal("Stop had no effect")
	}
	// The first hit is still ringing. No new step or preview is due.
	var ref audio.Mixer
	ref.Start(start.Plan)
	want := make([]float32, len(out))
	for range 3 {
		ref.Render(want)
	}
	ref.Stop()
	ref.Render(want)
	if !slices.Equal(out, want) {
		t.Fatal("Stop changed the tail of the first hit")
	}
	w.finishTail(t)
}

func TestWindowSizesAndRecovery(t *testing.T) {
	w := window(t, 820, 480)
	for _, size := range []image.Point{{820, 480}, {1000, 736}, {1600, 970}} {
		w.size = size
		w.frame()
		w.frame()
		if w.controls["1/step0"] == nil || w.controls["play"] == nil {
			t.Fatal("missing controls", size)
		}
	}
	w.session.Editor.EditTrack(1, func(t *document.Track) {
		t.SetCell(t.Cell.Resize(music.MaxSteps))
		t.Grid = music.DefaultTuplet
		t.OwnBPM = 79
	})
	w.inspector = 1
	w.masterEQ = true
	w.session.Practice.Enabled = true
	w.size = image.Pt(820, 480)
	w.frame()
	if w.controls["1/step31"] == nil || w.session.Score.Hidden == "" {
		t.Fatal("extended tuplet or independent tempo missing")
	}
	w.session.WantPlay = true
	w.Output(errors.New("disconnected"))
	w.frame()
	if w.ready || w.session.WantPlay || w.controls["retry"] == nil {
		t.Fatal("no recovery action")
	}
	w.Output(nil)
	if w.session.WantPlay || !w.ready {
		t.Fatal("device replacement should be ready and silent")
	}
}

func TestShortcutsAndFocus(t *testing.T) {
	w := window(t, 1200, 820)
	w.shortcut(key.NameSpace, 0)
	if !w.session.WantPlay {
		t.Fatal("Space did not request Play")
	}
	w.click(120, 203, pointer.ButtonPrimary)
	if w.inspector != 1 {
		t.Fatal("track inspector did not open")
	}
	w.shortcut("O", key.ModShortcut)
	if w.dialog == nil || w.dialog.action != openFile {
		t.Fatal("Open shortcut failed")
	}
	w.shortcut(key.NameSpace, 0)
	if !w.session.WantPlay {
		t.Fatal("file dialog activated transport")
	}
	w.shortcut(key.NameEscape, 0)
	if w.dialog != nil {
		t.Fatal("Escape did not dismiss dialog")
	}
}

func TestReleaseInAnotherWindow(t *testing.T) {
	w := window(t, 1000, 736)
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	w.frame()
	if !w.session.WantPlay {
		t.Fatal("Space did not start playback")
	}
	w.WindowBlur()
	w.shortcut(key.NameSpace, 0)
	if w.session.WantPlay {
		t.Fatal("lost the next Space after switching back")
	}
}

func TestHeldStopOnReplacement(t *testing.T) {
	w := window(t, 1000, 736)
	w.activate(t, "play")
	w.focusButton(t, "play")
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	w.frame()
	w.Output(errors.New("disconnected"))
	w.frame()
	w.Output(nil)
	w.frame()
	w.frame()
	w.wantFocus(t, "play")
	w.shortcut(key.NameSpace, 0)
	if w.session.WantPlay {
		t.Fatal("holding Stop started the new device")
	}
	w.shortcut(key.NameSpace, 0)
	if !w.session.WantPlay {
		t.Fatal("fresh Play ignored")
	}
}

func TestHeldPlayOnReplacement(t *testing.T) {
	w := window(t, 1000, 736)
	press := key.Event{Name: key.NameSpace, State: key.Press}
	w.router.Queue(press)
	w.frame()
	if !w.session.WantPlay {
		t.Fatal("initial Space")
	}
	w.Output(errors.New("disconnected"))
	w.frame()
	w.Output(nil)
	w.frame()
	w.router.Queue(press, press, key.Event{Name: key.NameSpace, State: key.Release})
	w.frame()
	if w.session.WantPlay {
		t.Fatal("held key restarted new device")
	}
	w.shortcut(key.NameSpace, 0)
	if !w.session.WantPlay {
		t.Fatal("fresh key ignored")
	}
	x := f32.Pt(60, 82)
	w.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Position: x, Buttons: pointer.ButtonPrimary})
	w.frame()
	w.Output(errors.New("disconnected"))
	w.Output(nil)
	w.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: x})
	w.frame()
	w.frame()
	if w.session.WantPlay {
		t.Fatal("old click reached replacement")
	}
	w.click(60, 82, pointer.ButtonPrimary)
	if !w.session.WantPlay {
		t.Fatal("fresh click missed")
	}
}

func TestIdlePlaybackAndDialogTiming(t *testing.T) {
	w := window(t, 1000, 736)
	s := w.session
	s.Attach(new(app.Library))
	for range 4 {
		w.frame()
	}
	if at, ok := w.router.WakeupTime(); ok {
		t.Fatal("idle window asked for redraw", at)
	}
	w.controls["1/mute"].Click()
	w.controls["1/solo"].Click()
	w.controls["play"].Click()
	w.frame()
	// Consume the immediate redraw for the edit, as Gio does each frame.
	w.router.WakeupTime()
	w.frame()
	if at, ok := w.router.WakeupTime(); !ok || !at.After(w.now) || at.Sub(w.now) > time.Second/30 {
		t.Fatal("unbounded or missing playback timer", at, w.now)
	}
	var buf [256]float32
	s.Player.Render(buf[:])
	for _, x := range buf {
		if x != 0 {
			t.Fatal("mute missed first buffer")
		}
	}
	if !s.Player.State().Playing {
		t.Fatal("play not accepted")
	}
	w.controls["play"].Click()
	w.controls["export"].Click()
	w.frame()
	if s.Player.State().Requested || w.dialog == nil {
		t.Fatal("Stop waited behind export")
	}
	s.Player.Render(buf[:])
	if s.Player.State().Playing {
		t.Fatal("audio continued in dialog")
	}
	w.shortcut(key.NameEscape, 0)
	w.controls["play"].Click()
	w.frame()
	if !s.Player.State().Requested {
		t.Fatal("play was not pending")
	}
	w.controls["play"].Click()
	w.controls["open"].Click()
	w.frame()
	s.Player.Render(buf[:])
	if s.Player.State().Playing || s.Player.State().Requested || w.dialog == nil {
		t.Fatal("waiting play survived cancellation")
	}
}
