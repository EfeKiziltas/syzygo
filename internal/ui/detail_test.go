package ui

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func (w *testWindow) findLabel(t *testing.T, prefix string) input.SemanticDesc {
	t.Helper()
	for _, n := range w.router.AppendSemantics(nil) {
		if strings.HasPrefix(n.Desc.Label, prefix) {
			return n.Desc
		}
	}
	t.Fatalf("no semantic label starting with %q", prefix)
	return input.SemanticDesc{}
}

func TestLastNumberUnderPointer(t *testing.T) {
	// A shared pointer tag must not cover the last number with
	// an unlabelled target. Check the edge outside the digits.
	const name = "Edit Track 4 volume"
	w := window(t, 820, 736)
	w.EnableAccess(true)
	w.frame()
	p := w.accessItem(t, "slider", name).Bounds.Min
	id, ok := w.router.SemanticAt(f32.Pt(float32(p.X+1), float32(p.Y+1)))
	for _, n := range w.router.AppendSemantics(nil) {
		if ok && n.ID == id && strings.HasPrefix(n.Desc.Label, name) {
			return
		}
	}
	t.Fatalf("no %q target at %v", name, p)
}

func TestOutputLatencyInHeader(t *testing.T) {
	for _, width := range []int{820, 930, 1000, 1200} {
		w := window(t, width, 736)
		w.EnableAccess(true)
		missing := func() {
			t.Helper()
			w.frame()
			for _, node := range w.access.items {
				if strings.Contains(node.Label, "Output latency") || strings.Contains(node.Hint, "ms latency") {
					t.Fatal("stale or guessed latency", node)
				}
			}
		}
		missing()
		p := w.session.Player
		p.ReportOutput(256, -1)
		missing()
		p.ReportOutput(256, 256)
		w.frame()
		item := w.accessItem(t, "text", "Output latency 5.3 ms")
		if item.CanPress || item.Bounds.Min.X < 140 || item.Bounds.Max.X > width/2-145 || item.Bounds.Max.Y > 48 {
			t.Fatal("overlapping or active timing label", item)
		}
		if width >= 1000 {
			w.findLabel(t, "Output latency 5.3 ms")
		} else {
			w.findLabel(t, "Latency 5.3 ms")
		}
		play := w.accessItem(t, "button", "Play")
		for _, s := range []string{"48000 Hz", "256 frames", "5.3 ms per buffer", "5.3 ms latency"} {
			if !strings.Contains(play.Hint, s) {
				t.Error("missing", s, play.Hint)
			}
		}
		w.TakeAccess()
		p.ReportOutput(256, 264)
		w.frame()
		if _, changed := w.TakeAccess(); changed {
			t.Fatal("republished timing at the frame rate")
		}
		w.now = w.now.Add(time.Second)
		w.frame()
		if w.accessItem(t, "text", "Output latency 5.5 ms").ID != item.ID {
			t.Fatal("replaced timing label")
		}
		p.ReportOutput(256, -1)
		missing()
		p.ReportOutput(256, 0)
		w.frame()
		w.accessItem(t, "text", "Output latency 0.0 ms")
		w.Output(errors.New("disconnected"))
		missing()
	}
}

func (w *testWindow) hoverLabel(t *testing.T, prefix string) {
	t.Helper()
	m := w.findLabel(t, prefix).Bounds
	point := m.Min.Add(m.Size().Div(2))
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: f32.Pt(float32(point.X), float32(point.Y))})
	w.frame()
	w.frame()
	w.now = w.now.Add(time.Second)
	w.frame()
}

func (w *testWindow) showInvalid(t *testing.T) {
	t.Helper()
	w.session.Editor.EditTrack(1, func(row *document.Track) { row.Type("x?x") })
	w.activate(t, "1/sound")
	w.hoverLabel(t, "Track 1 notation")
}

// A hint can share the control's label. Only the control can act.
func (w *testWindow) hintBounds(label string) image.Rectangle {
	for _, item := range w.router.AppendSemantics(nil) {
		if item.Desc.Label == label && item.Desc.Class == semantic.Unknown && item.Desc.Gestures == 0 {
			return item.Desc.Bounds
		}
	}
	return image.Rectangle{}
}

func TestHintsAtDialogBoundary(t *testing.T) {
	for _, size := range []image.Point{image.Pt(820, 480), image.Pt(1200, 820)} {
		w := window(t, size.X, size.Y)
		check := func(target, hint string, shortcut key.Name) {
			t.Helper()
			if w.hintBounds(hint).Empty() {
				t.Fatal("missing hint", target)
			}
			w.queueShortcut(shortcut, key.ModShortcut)
			w.frame()
			if w.dialog == nil || !w.hintBounds(hint).Empty() {
				t.Fatal("hint over first dialog frame", target)
			}
			w.shortcut(key.NameEscape, 0)
			w.hoverLabel(t, target)
			if w.hintBounds(hint).Empty() {
				t.Fatal("missing hint after Cancel", target)
			}
		}
		w.hoverLabel(t, "Track 2 step 4:")
		check("Track 2 step 4:", "Track 2 step 4: rest", "E")
		// With a bad draft, the error replaces the permanent key.
		w.showInvalid(t)
		check("Track 1 notation", music.NotationKey, "O")
	}
}

func TestHintAboveLastPad(t *testing.T) {
	for _, size := range []image.Point{image.Pt(620, 364), image.Pt(820, 480)} {
		w := window(t, size.X, size.Y)
		w.activate(t, "metro")
		const step = "Track 4 step 1:"
		pad := w.findLabel(t, step).Bounds
		w.hoverLabel(t, step)
		tip := w.hintBounds(step + " accent")
		if tip.Empty() || !tip.In(image.Rectangle{Max: w.size}) || tip.Max.Y > pad.Min.Y {
			t.Fatalf("tip %v should fit above pad %v", tip, pad)
		}
	}
}

func TestPresetHintInSoundLab(t *testing.T) {
	w := labWindow(t)
	w.activate(t, "lab/preset")
	w.activate(t, "choice/ride")
	w.hoverLabel(t, "Ride Bow · Bright")
	w.findLabel(t, "MIDI 51 · ")
}

func TestNotationHelpAndRepeat(t *testing.T) {
	for _, size := range []image.Point{image.Pt(820, 480), image.Pt(1000, 736)} {
		w := window(t, size.X, size.Y)
		w.showInvalid(t)
		hint := w.findLabel(t, music.NotationKey)
		field := w.findLabel(t, "Track 1 notation")
		issue := w.findLabel(t, "'?' is not a step.")
		if field.Description != "x?x" || !strings.Contains(issue.Label, "X accent, x stroke, g ghost or . rest") || hint.Bounds.Max.Y >= field.Bounds.Min.Y || issue.Bounds.Min.Y <= field.Bounds.Max.Y || issue.Bounds.Max.Y > size.Y {
			t.Fatal("notation key obscures error", size, hint, field, issue)
		}
		w.activate(t, "1/Tuplet")
		for _, label := range []string{"Track 1 tuplet steps", "Track 1 tuplet beats"} {
			w.hoverLabel(t, label)
			w.findLabel(t, spacingTip)
		}
		w.findLabel(t, "Repeats after 7 steps")
		w.numberText(t, "1/length/value", "1")
		w.findLabel(t, "Repeats after 1 step")
		if w.session.Editor.Pattern().Tracks[0].Grid != music.DefaultTuplet {
			t.Fatal("length changed grid")
		}
	}
}

func TestTupletWords(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.activate(t, "1/rate")
	w.activate(t, "1/Tuplet")
	w.numberText(t, "1/length/value", "1")
	// Leave the pointer in place while the keyboard changes each number.
	w.hoverLabel(t, "Track 1 step duration")
	for _, trial := range []struct{ steps, beats, stepWord, beatWord string }{
		{"1", "3", "step", "beats"},
		{"3", "1", "steps", "beat"},
		{"1", "1", "step", "beat"},
		{"32", "32", "steps", "beats"},
	} {
		w.numberText(t, "1/tsteps/value", trial.steps)
		w.numberText(t, "1/tbeats/value", trial.beats)
		w.findLabel(t, trial.stepWord+" over")
		w.findLabel(t, trial.beatWord+" ")
		w.findLabel(t, "Repeats after 1 step")
		for _, name := range []string{"Track 1 tuplet steps", "Track 1 tuplet beats"} {
			if help := w.accessItem(t, "slider", name).Hint; !strings.Contains(help, spacingTip) {
				t.Fatal(name, help)
			}
		}
		phrase := trial.steps + " " + trial.stepWord + " over " + trial.beats + " " + trial.beatWord
		rate := w.accessItem(t, "button", "Track 1 step duration · "+phrase+" · Repeats after 1 step")
		if bounds := w.hintBounds(rate.Label); bounds.Empty() || !bounds.In(image.Rectangle{Max: w.size}) {
			t.Fatal("missing or clipped tuplet hint", rate.Label, bounds)
		}
	}
}

func TestSemanticStateAndRecording(t *testing.T) {
	w := window(t, 820, 840)
	w.activate(t, "1/mute")
	w.activate(t, "metro")
	if mute := w.findLabel(t, "Track 1 mute"); !mute.Selected || mute.Class != semantic.CheckBox {
		t.Fatal(mute)
	}
	if metro := w.findLabel(t, "Metronome"); !metro.Selected || metro.Class != semantic.Switch {
		t.Fatal(metro)
	}
	if hit := w.findLabel(t, "Track 1 step 1:"); !hit.Selected || !strings.Contains(hit.Label, "Change to ghost") {
		t.Fatal(hit)
	}
	if rest := w.findLabel(t, "Track 1 step 2:"); rest.Selected || !strings.Contains(rest.Label, "Change to stroke") {
		t.Fatal(rest)
	}
	w.session.Editor.EditTrack(2, func(row *document.Track) { row.File = "/recordings/hat.wav" })
	w.activate(t, "2/sound")
	w.findLabel(t, "Hi-hat · Pedal · MIDI 44   ·   hat.wav")
	if !strings.Contains(w.findLabel(t, "Track 2 Hi-hat").Label, "MIDI 44") {
		t.Fatal("lost note")
	}
	w.session.Editor.Move(2, 0)
	w.frame()
	w.findLabel(t, "Track 1 Hi-hat · hat.wav")
	w.findLabel(t, "Track 2 mute")
	if !strings.Contains(w.session.Score.Labels[0], "Hi-hat · Pedal") {
		t.Fatal("wrong part in score")
	}
}
