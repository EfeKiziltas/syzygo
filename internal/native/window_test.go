package native

import (
	"image"
	"os"
	"path/filepath"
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

func TestSavePanelApproval(t *testing.T) {
	dir := t.TempDir()
	path, other := filepath.Join(dir, "trial.mid"), filepath.Join(dir, "trial.midi")
	var window Window
	window.proposeSave(1, path)
	for _, file := range []string{path, other} {
		if err := os.WriteFile(file, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if window.panelAnswer(1, path).replace != nil {
		t.Fatal("approved a new arrival")
	}
	window.proposeSave(2, path)
	if window.panelAnswer(2, "").replace != nil || window.panelAnswer(2, path).replace != nil {
		t.Fatal("approval survived cancellation")
	}
	window.proposeSave(3, path)
	if window.panelAnswer(3, other).replace != nil {
		t.Fatal("approved a different extension")
	}
	window.proposeSave(4, path)
	window.proposeSave(4, other)
	if window.panelAnswer(3, other).replace != nil || window.panelAnswer(4, other).replace == nil || window.panelAnswer(4, other).replace != nil {
		t.Fatal("expected a single approval for the final proposal on this sheet")
	}
}

func TestDelayedSavePanelAnswer(t *testing.T) {
	t.Run("question open", func(t *testing.T) { changeWhileSaving(t, true) })
	t.Run("reply queued", func(t *testing.T) { changeWhileSaving(t, false) })
}

func changeWhileSaving(t *testing.T, beforeReply bool) {
	dir := t.TempDir()
	path, next := filepath.Join(dir, "trial.mid"), filepath.Join(dir, "new.mid")
	for _, file := range []string{path, next} {
		if err := os.WriteFile(file, []byte("same size"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var window Window
	window.proposeSave(1, path)
	var reply message
	if !beforeReply {
		reply = window.panelAnswer(1, path)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	if beforeReply {
		reply = window.panelAnswer(1, path)
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	job := app.FileJob{Path: reply.path, Replace: reply.replace, Kit: kit, Pattern: app.New(kit).Editor.Pattern()}
	if _, err := job.Run(); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatal("missed a different destination", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "same size" {
		t.Fatal("overwrote a new file", err)
	}
	window.proposeSave(2, path)
	job.Replace = window.panelAnswer(2, path).replace
	if _, err := job.Run(); err != nil {
		t.Fatal("new confirmation", err)
	}
}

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
