package ui

import (
	"fmt"
	"testing"

	"gioui.org/io/key"
)

// A press and release can reach Gio either side of a frame boundary.
// The modifiers on the release need not match those on the press.
func (w *testWindow) keyPair(name key.Name, down, up key.Modifiers, together bool) {
	w.router.Queue(key.Event{Name: name, State: key.Press, Modifiers: down})
	if !together {
		w.frame()
	}
	w.router.Queue(key.Event{Name: name, State: key.Release, Modifiers: up})
	w.frame()
	w.frame()
}

func TestShortcutRelease(t *testing.T) {
	for _, together := range []bool{false, true} {
		t.Run(fmt.Sprintf("Space/together=%t", together), func(t *testing.T) {
			w := window(t, 1000, 736)
			w.keyPair(key.NameSpace, 0, key.ModShift, together)
			if !w.session.WantPlay {
				t.Fatal("missed Play")
			}
			w.shortcut(key.NameSpace, 0)
			if w.session.WantPlay {
				t.Fatal("missed Stop after releasing Space with Shift")
			}
		})
		for _, mods := range []key.Modifiers{key.ModShortcut, 0, key.ModShortcut | key.ModShift} {
			t.Run(fmt.Sprintf("Quit/together=%t/release=%v", together, mods), func(t *testing.T) {
				w := window(t, 1000, 736)
				w.activate(t, "1/mute")
				w.keyPair("Q", key.ModShortcut, mods, together)
				if !w.confirmClose {
					t.Fatal("missing Quit question")
				}
				w.shortcut(key.NameEscape, 0)
				if w.confirmClose {
					t.Fatal("could not cancel Quit")
				}
				w.shortcut("Q", key.ModShortcut)
				if !w.confirmClose {
					t.Fatal("missed second Quit")
				}
			})
		}
	}
}

// Use the same key on the handle, volume slider and volume number.
// Only the handle must suppress repeated presses whilst moving.
func TestArrowRelease(t *testing.T) {
	for _, control := range []string{"grip", "slider", "number"} {
		for _, release := range []string{"plain", "shift", "together", "tab", "blur", "modified press"} {
			t.Run(control+"/"+release, func(t *testing.T) {
				w := window(t, 1000, 736)
				focus := func() {
					switch control {
					case "grip":
						w.focusButton(t, "1/grip")
					case "slider":
						w.router.Source().Execute(key.FocusCmd{Tag: &w.sliders["1/volume"].tag})
						w.frame()
					case "number":
						w.focusButton(t, "1/volume/value")
					}
				}
				focus()
				switch release {
				case "plain":
					w.keyPair(key.NameDownArrow, 0, 0, false)
				case "shift", "together":
					w.keyPair(key.NameDownArrow, 0, key.ModShift, release == "together")
				case "tab", "blur":
					w.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Press})
					w.frame()
					if release == "tab" {
						w.shortcut(key.NameTab, 0)
						w.router.Queue(key.Event{Name: key.NameDownArrow, State: key.Release})
						w.frame()
						focus()
					} else {
						w.WindowBlur()
					}
				case "modified press":
					w.shortcut(key.NameDownArrow, key.ModShift)
					if w.session.Dirty() {
						t.Fatal("Shift and Down changed the pattern")
					}
					return
				}
				check := func(moves int) {
					t.Helper()
					p := w.session.Editor.Pattern()
					if control == "grip" {
						if p.Index(1) != moves {
							t.Fatalf("after %d moves, track at %d", moves, p.Index(1))
						}
					} else if p.Tracks[0].Volume != 80-moves {
						t.Fatalf("after %d nudges, volume %d", moves, p.Tracks[0].Volume)
					}
				}
				check(1)
				w.shortcut(key.NameDownArrow, 0)
				check(2)
				w.shortcut("Z", key.ModShortcut)
				check(1)
			})
		}
	}
}
