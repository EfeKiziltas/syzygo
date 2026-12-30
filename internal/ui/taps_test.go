package ui

import (
	"path/filepath"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) saveStarter(t *testing.T) document.Pattern {
	t.Helper()
	s := w.session
	s.Path = filepath.Join(t.TempDir(), "Ride.json")
	p := s.Editor.Pattern()
	if _, err := app.WriteFile(s.Path, p, s.Kit); err != nil {
		t.Fatal(err)
	}
	return p
}

// Queue both taps and Save before the same redraw. The first edit must
// be on disk. Undoing just the second edit should clear the edited mark.
func TestSaveBetweenTaps(t *testing.T) {
	for _, tc := range []struct {
		name    string
		second  string
		notes   string
		toolbar bool
	}{
		{"reverse order", "Track 1 step 1:", "gxx.x..", false},
		{"same pad", "Track 1 step 2:", "XXx.x..", true},
		{"mute", "Track 1 mute", "Xxx.x..", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := window(t, 1200, 820)
			s := w.session
			before := w.saveStarter(t)
			if tc.toolbar {
				w.focusButton(t, "play")
			} else {
				w.activate(t, "tempo")
			}
			tap := func(label string) {
				b := w.findLabel(t, label).Bounds
				p := b.Min.Add(b.Max).Div(2)
				w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
			}
			tap("Track 1 step 2:")
			if tc.toolbar {
				tap("Save pattern")
			} else {
				w.queueShortcut("S", key.ModShortcut)
			}
			tap(tc.second)
			w.frame()
			w.frame()
			w.finishFile(t)
			want := before.Clone()
			want.Tracks[0].Type("Xxx.x..")
			saved, err := storage.Load(s.Path, s.Kit)
			if err != nil || !saved.Equal(want) || !s.SavePoint().Equal(want) {
				t.Fatal("Save crossed a tap", err)
			}
			after := want.Clone()
			after.Tracks[0].Type(tc.notes)
			after.Tracks[0].Muted = tc.name == "mute"
			if !s.Dirty() || !s.Editor.Pattern().Equal(after) {
				t.Fatal("lost the second tap", s.Editor.Pattern().Tracks[0].Notation())
			}
			w.shortcut("Z", key.ModShortcut)
			if s.Dirty() || !s.Editor.Pattern().Equal(want) {
				t.Fatal("Undo did not return to the saved pattern")
			}
			w.shortcut("Z", key.ModShortcut)
			if !s.Dirty() || !s.Editor.Pattern().Equal(before) {
				t.Fatal("could not undo the first tap separately")
			}
		})
	}
}

func TestTapBetweenTypingAndUndo(t *testing.T) {
	w := window(t, 1200, 820)
	w.activate(t, "tempo")
	w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "97"}, key.SelectionEvent{Start: 2, End: 2})
	// Faster, Undo, Faster, Faster. The last two clicks start at 97.
	faster := func() { w.queueClick(345, 84, pointer.ButtonPrimary, 0) }
	faster()
	w.queueShortcut("Z", key.ModShortcut)
	faster()
	faster()
	w.frame()
	w.frame()
	for i, want := range []int{99, 98, 97, 100} {
		if i > 0 {
			w.shortcut("Z", key.ModShortcut)
		}
		if got := w.session.Editor.Pattern().BPM; got != want {
			t.Fatalf("tempo %d, want %d", got, want)
		}
	}
}

// A tap can finish before the next editor is drawn. Check a new
// field and a return to the same field after the tap.
func TestTapThenType(t *testing.T) {
	const notes, tempo = "Track 1 notation", "Master tempo"
	for _, field := range []string{notes, tempo} {
		for _, start := range []string{"button", "same field"} {
			t.Run(start+" to "+field, func(t *testing.T) {
				w := window(t, 1200, 820)
				s := w.session
				want := w.saveStarter(t).Clone()
				w.EnableAccess(true)
				w.activate(t, "1/sound")
				role := "editor"
				if start == "button" {
					w.focusButton(t, "1/mute")
					if field == tempo {
						role = "slider"
					}
				} else if field == tempo {
					w.activate(t, "tempo")
				} else {
					b := w.accessItem(t, role, field).Bounds
					w.click(b.Max.X-3, b.Min.Y+6, pointer.ButtonPrimary)
				}
				step := w.findLabel(t, "Track 1 step 1:").Bounds
				p := step.Min.Add(step.Max).Div(2)
				target := w.accessItem(t, role, field).Bounds
				span := w.router.EditorState().Selection.Range
				w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
				w.queueShortcut("S", key.ModShortcut)
				want.Tracks[0].Type("g.x.x..")
				live := want.Clone()
				pt := target.Min.Add(target.Max).Div(2)
				value := "97"
				if field == notes {
					pt.X, value = target.Max.X-3, "g"
					live.Tracks[0].Type("g.x.x..g")
				} else {
					live.BPM = 97
				}
				w.queueClick(pt.X, pt.Y, pointer.ButtonPrimary, 0)
				end := min(span.Start, span.End) + len(value)
				w.router.Queue(key.EditEvent{Range: span, Text: value}, key.SelectionEvent{Start: end, End: end})
				w.frame()
				w.frame()
				w.finishFile(t)
				disk, err := storage.Load(s.Path, s.Kit)
				if err != nil || !disk.Equal(want) || !s.SavePoint().Equal(want) {
					t.Error("Save did not capture the pad alone", err)
				}
				if !s.Dirty() || !s.Editor.Pattern().Equal(live) || !w.accessItem(t, "editor", field).Focused {
					t.Fatal("lost the typing or its focus")
				}
				w.shortcut("Z", key.ModShortcut)
				if s.Dirty() || !s.Editor.Pattern().Equal(want) {
					t.Fatal("Undo changed the pad")
				}
			})
		}
	}
}

func TestTypeThenTwoTaps(t *testing.T) {
	w := window(t, 1200, 820)
	w.EnableAccess(true)
	w.activate(t, "1/sound")
	b := w.accessItem(t, "editor", "Track 1 notation").Bounds
	at := f32.Pt(float32(b.Max.X-3), float32(b.Min.Y+6))
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: at, Buttons: pointer.ButtonPrimary})
	w.frame()
	span := w.router.EditorState().Selection.Range
	end := min(span.Start, span.End) + 1
	w.router.Queue(
		pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: at},
		key.EditEvent{Range: span, Text: "g"}, key.SelectionEvent{Start: end, End: end})
	b = w.findLabel(t, "Track 1 step 1:").Bounds
	p := b.Min.Add(b.Max).Div(2)
	w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
	w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
	w.frame()
	w.frame()
	for i, want := range []string{"..x.x..g", "g.x.x..g", "X.x.x..g", "X.x.x.."} {
		if i > 0 {
			w.shortcut("Z", key.ModShortcut)
		}
		if got := w.session.Editor.Pattern().Tracks[0].Notation(); got != want {
			t.Fatalf("after %d undos got %q, want %q", i, got, want)
		}
	}
}

func TestClickTypeThenFaster(t *testing.T) {
	w := window(t, 1200, 820)
	w.saveStarter(t)
	w.queueClick(225, 85, pointer.ButtonPrimary, 0)
	w.router.Queue(key.EditEvent{Text: "97"}, key.SelectionEvent{Start: 2, End: 2})
	w.queueShortcut("S", key.ModShortcut)
	w.queueClick(345, 84, pointer.ButtonPrimary, 0)
	w.frame()
	w.frame()
	w.finishFile(t)
	s := w.session
	if !s.Dirty() || s.SavePoint().BPM != 97 || s.Editor.Pattern().BPM != 98 {
		t.Fatal("wanted 97 saved and 98 in the editor", s.SavePoint().BPM, s.Editor.Pattern().BPM)
	}
	w.shortcut("Z", key.ModShortcut)
	if s.Dirty() || s.Editor.Pattern().BPM != 97 {
		t.Fatal("Undo changed the typed tempo")
	}
}

func TestCancelledDragReleasesFader(t *testing.T) {
	w := window(t, 1200, 820)
	w.router.Queue(pointer.Event{Source: pointer.Touch, Kind: pointer.Press, Position: f32.Pt(1030, 203), PointerID: 7})
	w.frame()
	if w.drag == nil {
		t.Fatal("no drag")
	}
	after := w.session.Editor.Pattern().Tracks[0].Volume
	w.router.Queue(pointer.Event{Kind: pointer.Cancel})
	w.frame()
	w.click(1090, 203, pointer.ButtonPrimary)
	if got := w.session.Editor.Pattern().Tracks[0].Volume; got != 90 {
		t.Fatalf("new drag left the volume at %d", got)
	}
	w.shortcut("Z", key.ModShortcut)
	if got := w.session.Editor.Pattern().Tracks[0].Volume; got != after {
		t.Fatalf("Undo after a cancelled drag gave %d, want %d", got, after)
	}
}

// A button can be held through Save or released away from the target.
// Only a completed click before Save belongs in the file.
func TestSaveDuringPress(t *testing.T) {
	for _, trial := range []string{"drag out", "reader then drag out", "reader then cancel", "reader then hold", "reader then click"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1200, 820)
			s := w.session
			want := w.saveStarter(t).Clone()
			w.EnableAccess(true)
			w.frame()
			if trial != "drag out" {
				fader := w.accessItem(t, "slider", "Track 1 volume")
				w.readerText(AccessAction{ID: fader.ID, Action: "decrement"})
				want.Tracks[0].Volume--
			}
			b := w.accessItem(t, "checkbox", "Track 1 mute").Bounds
			pt := b.Min.Add(b.Max).Div(2)
			p := f32.Pt(float32(pt.X), float32(pt.Y))
			w.router.Queue(
				pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: p},
				pointer.Event{Source: pointer.Mouse, Kind: pointer.Press, Position: p, Buttons: pointer.ButtonPrimary})
			switch trial {
			case "drag out", "reader then drag out":
				if trial == "drag out" {
					w.frame() // the button is already held when Save arrives
				}
				away := p.Add(f32.Pt(56, 38))
				w.router.Queue(
					pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: away, Buttons: pointer.ButtonPrimary},
					pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: away})
			case "reader then cancel":
				w.router.Queue(pointer.Event{Kind: pointer.Cancel})
			case "reader then click":
				w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: p})
				want.Tracks[0].Muted = true
			}
			w.queueShortcut("S", key.ModShortcut)
			if trial == "reader then hold" {
				w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Release, Position: p})
			} else {
				w.queueClick(pt.X, pt.Y, pointer.ButtonPrimary, 0)
			}
			for range 6 {
				w.frame()
			}
			w.finishFile(t)
			saved, err := storage.Load(s.Path, s.Kit)
			if err != nil || !saved.Equal(want) || !s.SavePoint().Equal(want) {
				t.Fatal("Save crossed the release", err)
			}
			live := want.Clone()
			live.Tracks[0].Muted = !live.Tracks[0].Muted
			if !s.Dirty() || !s.Editor.Pattern().Equal(live) {
				t.Fatal("the new click should still be unsaved")
			}
			w.shortcut("Z", key.ModShortcut)
			if s.Dirty() || !s.Editor.Pattern().Equal(want) {
				t.Fatal("Undo did not reverse just that click")
			}
		})
	}
}

// The ride fader lies at y = 203 in the 1200 × 820 starter.
func (w *testWindow) rideVolume(kind pointer.Kind, x float32) {
	e := pointer.Event{Source: pointer.Mouse, Kind: kind, Position: f32.Pt(x, 203)}
	if kind != pointer.Release {
		e.Buttons = pointer.ButtonPrimary
	}
	w.router.Queue(e)
}

func TestSaveWhilstDragging(t *testing.T) {
	for _, start := range []string{"same redraw", "held", "already moving"} {
		t.Run(start, func(t *testing.T) {
			w := window(t, 1200, 820)
			s := w.session
			before := w.saveStarter(t)
			w.rideVolume(pointer.Press, 1030)
			if start == "already moving" {
				w.rideVolume(pointer.Move, 1016)
			}
			if start != "same redraw" {
				w.frame()
			}
			w.rideVolume(pointer.Move, 1090) // 90 percent
			w.queueShortcut("S", key.ModShortcut)
			w.rideVolume(pointer.Release, 1120) // beyond the fader
			w.frame()
			w.finishFile(t)
			want := before.Clone()
			want.Tracks[0].Volume = 90
			p, err := storage.Load(s.Path, s.Kit)
			if err != nil || !p.Equal(want) || !s.SavePoint().Equal(want) {
				t.Fatal("lost the position at Save", err)
			}
			if !s.Dirty() || s.Editor.Pattern().Tracks[0].Volume != 100 {
				t.Fatal("lost the release")
			}
			w.shortcut("Z", key.ModShortcut)
			if !s.Editor.Pattern().Equal(before) {
				t.Fatal("Save split one drag into two edits")
			}
		})
	}
}
