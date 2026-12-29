package ui

import (
	"fmt"
	"image"
	"testing"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestStarterFits(t *testing.T) {
	w := window(t, 1000, 736)
	for _, light := range []bool{false, true} {
		w.SetLight(light)
		w.frame()
		if w.session.Practice.Enabled || w.list.Position.First != 0 || w.list.Position.Offset != 0 {
			t.Fatal("not at the top")
		}
		previous := 0
		for i, row := range w.session.Editor.Pattern().Tracks {
			b := w.findLabel(t, fmt.Sprintf("Track %d step %d:", i+1, len(row.Cell))).Bounds
			if b.Min.Y <= previous || b.Empty() || !b.In(image.Rectangle{Max: w.size}) {
				t.Fatal("starter row", i, b)
			}
			previous = b.Max.Y
		}
		add := w.findLabel(t, "Add track").Bounds
		if add.Min.Y <= previous || add.Empty() || !add.In(image.Rectangle{Max: w.size}) {
			t.Fatal("Add track", add)
		}
	}
}

func TestSmallWorkArea(t *testing.T) {
	for _, size := range []image.Point{{820, 480}, {700, 440}, {1024, 396}, {640, 600}} {
		w := window(t, size.X, size.Y)
		click := func(label string) {
			t.Helper()
			b := w.findLabel(t, label).Bounds
			if b.Empty() || !b.In(image.Rectangle{Max: w.size}) {
				t.Fatal(size, label, b)
			}
			centre := b.Min.Add(b.Size().Div(2))
			w.click(centre.X, centre.Y, pointer.ButtonPrimary)
		}
		click("Play")
		click("Master equalizer")
		click("Metronome")
		if !w.session.WantPlay || !w.masterEQ || !w.session.Practice.Enabled {
			t.Fatal("transport", size)
		}
		click("Track 1 settings")
		if w.inspector != 1 {
			t.Fatal("no room for track list", size)
		}
		click("Stop")
		if w.session.WantPlay {
			t.Fatal("Stop clipped", size)
		}
	}
	ctx := layout.Context{Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2.4}, Constraints: layout.Exact(image.Pt(1230, 720))}
	if m := fitWindow(ctx).Metric; m.PxPerDp != 1.5 || m.PxPerSp < 1.799 || m.PxPerSp > 1.801 {
		t.Fatal("lost font scale", m)
	}
}

func TestFocusWhenWindowShrinks(t *testing.T) {
	for _, tc := range []struct {
		id    string
		sheet bool
	}{{"1/listen", false}, {"15/solo", false}, {"nextConflict", false}, {"nextConflict", true}} {
		t.Run(fmt.Sprintf("%s/sheet=%t", tc.id, tc.sheet), func(t *testing.T) {
			id := tc.id
			w := window(t, 1300, 2260)
			w.EnableAccess(true)
			if id == "1/listen" {
				w.activate(t, "1/sound")
			} else {
				for range 12 {
					w.session.Editor.Add(w.session.Kit)
				}
				w.frame()
			}
			w.focusButton(t, id)
			before := w.access.ids[w.nav.last.tag]
			var panel PanelRequest
			if tc.sheet {
				w.NativePanels(true)
				w.shortcut("O", key.ModShortcut)
				var ok bool
				panel, ok = w.TakePanel()
				if !ok || !panel.Open {
					t.Fatal("no open sheet")
				}
			}
			w.size = image.Pt(820, 480)
			if tc.sheet {
				w.frame()
				w.AnswerPanel(panel.ID, "", nil)
			}
			for range 4 {
				w.frame()
			}
			w.wantFocus(t, id)
			if before == 0 || w.access.ids[w.nav.last.tag] == 0 {
				t.Fatal("reader lost the focused control")
			}
		})
	}
}

func TestRevealMeasuredInspector(t *testing.T) {
	w := window(t, 820, 480)
	w.session.Editor.EditTrack(1, func(t *document.Track) {
		t.SetCell(t.Cell.Resize(32))
		t.Grid = music.Quarter
	})
	w.frame()
	w.activate(t, "1/sound")
	if p := w.list.Position; p.First != 1 || p.Offset != 0 {
		t.Fatal("wrapped pads", p)
	}
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.SetCell(t.Cell.Resize(4)); t.Grid = music.Sixteenth })
	w.activate(t, "1/ownSound")
	w.list.Position.Offset = 35
	w.frame()
	w.activate(t, "1/make/copy")
	if p := w.list.Position; p.First != 1 || p.Offset != 0 {
		t.Fatal("copied maker", p)
	}
	w = window(t, 1000, 736)
	w.activate(t, "1/sound")
	if p := w.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatal("already visible inspector moved", p)
	}
	w.activate(t, "1/close")
	w.activate(t, "4/sound")
	w.frame()
	end := w.findLabel(t, "Track 4 Make my own").Bounds
	if end.Max.Y > w.size.Y || end.Min.Y < 0 || w.list.Position.Offset == 0 && w.list.Position.First == 0 {
		t.Fatal("bottom of last inspector", end, w.list.Position)
	}
}
