package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestScrollThroughAllTracks(t *testing.T) {
	for _, size := range []image.Point{{820, 480}, {1000, 736}, {690, 410}} {
		t.Run(size.String(), func(t *testing.T) {
			w := window(t, size.X, size.Y)
			s := w.session
			w.EnableAccess(true)
			for len(s.Editor.Pattern().Tracks) < document.MaxTracks {
				s.Editor.Add(s.Kit)
			}
			s.Editor.EditTrack(4, func(row *document.Track) {
				row.SetCell(row.Cell.Resize(32))
				row.Grid = music.Quarter
			})
			w.inspector = 4
			before := s.Editor.Pattern()
			w.frame()
			w.frame()
			bar := func() AccessItem { return w.accessItem(t, "scrollbar", "Tracks and overview") }
			first := bar()
			if first.Min != 0 || first.Number != 0 || first.Max != 1 || first.CanPress || !first.Bounds.In(image.Rectangle{Max: w.size}) {
				t.Fatal(first)
			}
			seen := map[string]bool{}
			for range 60 {
				for _, item := range w.access.items {
					if item.Role == "slider" && strings.HasSuffix(item.Label, " position") || item.Label == "Track 4 notation" || item.Label == "Cycle overview" {
						seen[item.Label] = true
					}
				}
				last := bar()
				if last.Number == 1 {
					break
				}
				w.assisted(first.ID, "increment", "")
				if next := bar(); next.ID != first.ID || !next.Focused || next.Number <= last.Number {
					t.Fatal("stuck", last, next, w.list.Position)
				}
			}
			for i := 1; i <= document.MaxTracks; i++ {
				if !seen[fmt.Sprintf("Track %d position", i)] {
					t.Fatal("skipped track", i, seen)
				}
			}
			if !seen["Track 4 notation"] || !seen["Cycle overview"] || bar().Number != 1 || w.list.Position.BeforeEnd {
				t.Fatal("missed bottom or inspector", seen, bar(), w.list.Position)
			}
			w.assisted(first.ID, "decrement", "")
			if bar().Number >= 1 {
				t.Fatal("did not scroll up")
			}
			w.assisted(first.ID, "set", "0.5")
			if current := bar(); current.Number < .499 || current.Number > .501 {
				t.Fatal("wrong offset after a jump", current)
			}
			w.assisted(first.ID, "set", "0")
			if w.list.Position.First != 0 || w.list.Position.Offset != 0 || !before.Equal(s.Editor.Pattern()) {
				t.Fatal("lost start or edited the pattern", w.list.Position)
			}
		})
	}
}

func TestScrollRechecksTargets(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	bar := w.accessItem(t, "scrollbar", "Tracks and overview")
	top := w.accessItem(t, "button", "Track 1 step 1:")
	w.QueueAccess(AccessAction{ID: bar.ID, Action: "set", Value: "1"})
	w.assisted(top.ID, "press", "")
	if w.session.Dirty() || w.list.Position.BeforeEnd {
		t.Fatal("delayed press reached a hidden pad")
	}
	w.assisted(bar.ID, "decrement", "")
	w.assisted(top.ID, "press", "")
	if w.session.Dirty() || w.accessItem(t, "button", "Track 1 step 1:").ID == top.ID {
		t.Fatal("old reference worked after returning")
	}
	w.shortcut("O", key.ModShortcut)
	if w.dialog == nil || w.scroll != nil {
		t.Fatal("scrollbar still attached during file question")
	}
	pos := w.list.Position
	w.shortcut(key.NamePageDown, 0)
	w.assisted(bar.ID, "increment", "")
	w.shortcut(key.NameEscape, 0)
	if w.list.Position != pos || bar.ID == w.accessItem(t, "scrollbar", "Tracks and overview").ID {
		t.Fatal("covered scrollbar moved or returned")
	}
	w.size = image.Pt(1280, 1040)
	w.frame()
	if w.scroll != nil {
		t.Fatal("scrollbar when the window fits")
	}
}

func TestWheelMovesFocusOffClippedControls(t *testing.T) {
	for _, amount := range []float32{34, 89, 221} {
		w := window(t, 820, 480)
		w.EnableAccess(true)
		w.focusButton(t, "1/mute")
		w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
		w.frame()
		w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Scroll,
			Scroll: f32.Pt(0, amount), Position: f32.Pt(400, 370)})
		w.frame()
		w.frame()
		w.router.Queue(key.Event{Name: key.NameSpace, State: key.Release})
		w.frame()
		if amount == 34 {
			w.wantFocus(t, "1/mute")
			if !w.session.Editor.Pattern().Tracks[0].Muted {
				t.Fatal("lost press on a visible control")
			}
			continue
		}
		if !w.accessItem(t, "scrollbar", "Tracks and overview").Focused {
			t.Fatal("no visible focus after scrolling", w.nav.last.id)
		}
		w.shortcut(key.NameSpace, 0)
		if w.session.Dirty() || w.session.WantPlay {
			t.Fatal("Space acted on a hidden button or the transport", amount)
		}
	}
}

func TestScrollKeysAndPointer(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	bar := func() AccessItem { return w.accessItem(t, "scrollbar", "Tracks and overview") }
	w.focusButton(t, "1/mute")
	w.shortcut(key.NamePageDown, 0)
	if b := bar(); !b.Focused || b.Number == 0 {
		t.Fatal("page down", b)
	}
	w.shortcut(key.NameHome, 0)
	if bar().Number != 0 {
		t.Fatal("Home")
	}
	w.shortcut(key.NameDownArrow, 0)
	if w.list.Position.Offset != 32 {
		t.Fatal("Down", w.list.Position)
	}
	w.shortcut(key.NameEnd, 0)
	if w.list.Position.BeforeEnd || bar().Number != 1 {
		t.Fatal("End")
	}
	w.shortcut(key.NamePageUp, 0)
	if bar().Number != 0 {
		t.Fatal("Page up")
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut(key.NameSpace, 0)
	if bar().Focused || !w.session.WantPlay {
		t.Fatal("Escape did not return Space to the transport")
	}
	w.shortcut(key.NameSpace, 0)
	area := bar().Bounds
	x := area.Min.X + area.Dx()/2
	w.click(x, area.Max.Y-3, pointer.ButtonPrimary)
	if w.list.Position.BeforeEnd || bar().Number != 1 {
		t.Fatal("click", bar())
	}
	for _, e := range []pointer.Event{
		{Kind: pointer.Press, Position: f32.Pt(float32(x), float32(area.Max.Y-32)), Buttons: pointer.ButtonPrimary},
		{Kind: pointer.Move, Position: f32.Pt(float32(x), float32(area.Min.Y+20)), Buttons: pointer.ButtonPrimary},
		{Kind: pointer.Release, Position: f32.Pt(float32(x), float32(area.Min.Y+20))},
	} {
		e.Source = pointer.Mouse
		w.router.Queue(e)
		w.frame()
	}
	w.frame()
	if bar().Number != 0 || w.session.Dirty() || w.session.WantPlay {
		t.Fatal("drag", bar())
	}
}

func TestSoundLabScroll(t *testing.T) {
	w := labWindow(t)
	w.size = image.Pt(820, 480)
	w.EnableAccess(true)
	w.frame()
	w.frame()
	bar := w.accessItem(t, "scrollbar", "Sound controls")
	w.assisted(bar.ID, "increment", "")
	if w.list.Position.BeforeEnd || w.list.Position.Offset <= 0 {
		t.Fatal("bottom", w.list.Position)
	}
	w.assisted(bar.ID, "decrement", "")
	if w.list.Position.Offset != 0 || w.lab.work.Unsaved() != 0 {
		t.Fatal("scroll changed draft")
	}
}

func TestReadLongNotice(t *testing.T) {
	for _, name := range []string{"Editor", "Sound Lab"} {
		t.Run(name, func(t *testing.T) {
			var w *testWindow
			if name == "Editor" {
				w = window(t, 820, 480)
			} else {
				w = labWindow(t)
				w.size = image.Pt(820, 480)
			}
			w.EnableAccess(true)
			message := "Cannot write to " + strings.Repeat("Long folder name/", 140) + "Beat.wav"
			w.alerts.post("Export", failure, message)
			w.frame()
			w.frame()
			w.focusButton(t, "details.Export")
			before := w.list.Position
			w.shortcut(key.NameReturn, 0)
			w.frame()
			if got := w.accessItem(t, "text", "Export "); got.Label != "Export "+message {
				t.Fatal("reader lost part of the message", got)
			}
			bar := func() AccessItem { return w.accessItem(t, "scrollbar", "Notice text") }
			id := bar().ID
			w.shortcut(key.NamePageDown, 0)
			next := bar()
			if !next.Focused || next.Number <= 0 || next.Number >= 1 {
				t.Fatal("Page Down missed notice", next)
			}
			w.shortcut(key.NameEnd, 0)
			if bar().Number != 1 || w.details.list.Position.BeforeEnd {
				t.Fatal("missing end of notice")
			}
			w.assisted(id, "decrement", "")
			if b := bar(); !b.Focused || b.Number >= 1 || b.Number <= 0 {
				t.Fatal("could not scroll back", b)
			}
			w.assisted(id, "set", "0")
			if bar().Number != 0 || w.details.list.Position.Offset != 0 {
				t.Fatal("could not return to first line")
			}
			w.shortcut(key.NameEscape, 0)
			w.frame()
			w.wantFocus(t, "details.Export")
			w.assisted(id, "increment", "")
			if w.details != nil || w.list.Position.First != before.First || w.list.Position.Offset != before.Offset {
				t.Fatal("scrolled behind notice", before, w.list.Position)
			}
		})
	}
}
