package ui

import (
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// The reader and the toolbar can both act while Gio is still
// displaying the previous field. Save belongs between those edits.
func TestReaderAndToolbar(t *testing.T) {
	for _, trial := range []string{"save first", "save last", "mute waiting", "save between", "undo first", "undo last"} {
		t.Run(trial, func(t *testing.T) {
			w := window(t, 1200, 1020)
			s := w.session
			want := w.saveStarter(t).Clone()
			w.EnableAccess(true)
			// Give Undo an earlier step whilst the ghost is still waiting.
			w.activate(t, "Faster")
			want.BPM++
			w.activate(t, "1/sound")
			w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
			w.shortcut("A", key.ModShortcut)
			w.typeBeforeRedraw()("g")
			vol := w.accessItem(t, "slider", "Track 1 volume")
			lower := func() { w.readerText(AccessAction{ID: vol.ID, Action: "decrement"}) }
			tap := func(label string) {
				b := w.findLabel(t, label).Bounds
				p := b.Min.Add(b.Max).Div(2)
				w.queueClick(p.X, p.Y, pointer.ButtonPrimary, 0)
			}
			if trial != "undo first" {
				want.Tracks[0].Type("g")
			}
			if trial != "save first" && trial != "undo last" {
				want.Tracks[0].Volume--
			}
			switch trial {
			case "save first":
				tap("Save pattern")
				lower()
			case "save last", "mute waiting":
				lower()
				tap("Track 1 mute")
				if trial == "mute waiting" {
					w.frame()
				}
				tap("Save pattern")
				want.Tracks[0].Muted = true
			case "save between":
				lower()
				tap("Save pattern")
				tap("Track 1 mute")
			case "undo first":
				tap("Undo")
				lower()
				tap("Save pattern")
			case "undo last":
				lower()
				tap("Undo")
				tap("Save pattern")
			}
			for range 8 {
				w.frame()
			}
			w.finishFile(t)
			p, err := storage.Load(s.Path, s.Kit)
			if err != nil || !p.Equal(want) || !s.SavePoint().Equal(want) {
				t.Fatal("toolbar saved the wrong edit", err)
			}
			live := want.Clone()
			switch trial {
			case "save first":
				live.Tracks[0].Volume--
			case "save between":
				live.Tracks[0].Muted = true
			}
			if !s.Editor.Pattern().Equal(live) || s.Dirty() == live.Equal(want) {
				t.Fatal("lost the live pattern or edited mark")
			}
			if s.Dirty() {
				w.shortcut("Z", key.ModShortcut)
				if s.Dirty() || !s.Editor.Pattern().Equal(want) {
					t.Fatal("Undo did not return to the saved pattern")
				}
			}
		})
	}
}
