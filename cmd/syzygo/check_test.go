package main

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// The archive jobs also run this sequence through the real native window.
func TestInstallation(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile")
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	wake := make(chan struct{}, 1)
	v := ui.New(s, func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	v.StartHome(profile, nil)
	t.Cleanup(func() {
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	})
	v.Connect(new(player.Player), false)
	v.EnableAccess(true)
	v.NativePanels(true)
	var ops op.Ops
	var in input.Router
	check := installation{dir: dir, step: "edit"}
	deadline := time.After(30 * time.Second)
	for !v.CloseApproved {
		ops.Reset()
		v.Layout(layout.Context{
			Ops: &ops, Source: in.Source(), Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1024, 720)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		})
		in.Frame(&ops)
		if err := check.advance(s, v); err != nil {
			t.Fatal(check.step, err)
		}
		select {
		case <-deadline:
			t.Fatal("stalled at", check.step)
		case <-wake:
		case <-time.After(5 * time.Millisecond):
		}
	}
	v.Stop()
	if err := v.Close(); err != nil {
		t.Fatal(err)
	}
	if err := checkResume(s, profile); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.Path); err != nil {
		t.Fatal(err)
	}
	if err := checkResume(s, profile); err == nil {
		t.Fatal("did not detect missing file")
	}
}
