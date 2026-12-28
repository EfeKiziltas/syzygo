package ui

import (
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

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
