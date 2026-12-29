package ui

import (
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestReaderPracticeChoices(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	toggle := w.accessItem(t, "checkbox", "Metronome")
	if !strings.Contains(toggle.Hint, "count-in") {
		t.Fatal("missing metronome help", toggle)
	}
	w.assisted(toggle.ID, "press", "")
	for _, sound := range []string{"Click", "Wood block", "Beep"} {
		tone := w.accessItem(t, "button", "Change click sound · "+sound)
		w.assisted(tone.ID, "press", "")
	}
	while := w.accessItem(t, "checkbox", "Click while playing")
	if !while.Selected {
		t.Fatal("missing initial check")
	}
	w.assisted(while.ID, "press", "")
	for _, length := range []string{"1 bar", "2 bars", "Off"} {
		count := w.accessItem(t, "button", "Count-in length · "+length)
		if length == "Off" {
			note := w.accessItem(t, "text", "Without a count-in")
			if note.CanPress || w.controls["click.play"].enabled {
				t.Fatal("exposed a fixed setting")
			}
			w.assisted(while.ID, "press", "")
		}
		w.assisted(count.ID, "press", "")
	}
	restored := w.accessItem(t, "checkbox", "Click while playing")
	if restored.Selected || restored.ID == while.ID {
		t.Fatal("lost the choice for next time", restored)
	}
	w.assisted(while.ID, "press", "")
	if w.session.Practice.WhilePlaying {
		t.Fatal("old checkbox acted after returning")
	}
	w.assisted(restored.ID, "press", "")
	if !w.session.Practice.WhilePlaying || w.session.Dirty() {
		t.Fatal("fresh checkbox failed or dirtied pattern")
	}
}

func TestPracticeControls(t *testing.T) {
	w := window(t, 820, 480)
	p := &w.session.Practice
	if *p != music.DefaultPractice() || w.controls["click.tone"] != nil || p.Enabled {
		t.Fatal("not initially off")
	}
	w.activate(t, "metro")
	w.activate(t, "click.play")
	if p.WhilePlaying {
		t.Fatal("did not select count only")
	}
	for _, count := range []int{2, 0, 1} {
		w.activate(t, "click.count")
		if p.CountBars != count {
			t.Fatal(*p)
		}
		if count == 0 {
			w.activate(t, "click.play")
			if p.WhilePlaying {
				t.Fatal("lost the choice for next time")
			}
		}
	}
	for range 4 {
		w.activate(t, "click.bar/minus")
	}
	if p.BeatsPerBar != 1 {
		t.Fatal(*p)
	}
	for range 16 {
		w.activate(t, "click.bar/plus")
	}
	if p.BeatsPerBar != 16 {
		t.Fatal(*p)
	}
	before := *p
	w.activate(t, "metro")
	if p.Enabled || w.session.Dirty() {
		t.Fatal("switch changed pattern")
	}
	w.activate(t, "metro")
	if *p != before || w.session.Editor.CanUndo() {
		t.Fatal("lost settings or introduced undo entry")
	}
}
