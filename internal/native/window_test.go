package native

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

func TestCloseWithPendingPress(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	v := ui.New(s, func() {})
	defer v.Close()
	v.EnableAccess(true)
	w := &Window{editor: v, active: true}
	var ops op.Ops
	var router input.Router
	now := time.Unix(1, 0)
	frame := func() {
		w.BeforeFrame()
		ops.Reset()
		now = now.Add(time.Second / 60)
		v.Layout(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 736)), Now: now, Source: router.Source()})
		router.Frame(&ops)
	}
	frame()
	frame()
	items, _ := v.TakeAccess()
	for _, item := range items {
		if strings.HasPrefix(item.Label, "Track 1 mute") {
			w.pending = append(w.pending, message{access: ui.AccessAction{ID: item.ID, Action: "press"}})
		}
	}
	if len(w.pending) != 1 {
		t.Fatal("missing mute control")
	}
	// A native close can arrive before Gio hands us another frame.
	if w.requestClose() {
		t.Fatal("approved an unchecked close")
	}
	for range 4 {
		frame()
	}
	if v.CloseApproved || !v.Menu().Locked || !s.Editor.Pattern().Tracks[0].Muted {
		t.Fatal("close ignored the press before the next frame")
	}
}
