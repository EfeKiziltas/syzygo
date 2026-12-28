package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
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
