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

func runInstallation(t *testing.T, check *installation) (*app.Session, error) {
	t.Helper()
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
	v.StartHome(filepath.Join(check.dir, "profile"), nil)
	defer func() {
		v.Stop()
		if err := v.Close(); err != nil {
			t.Error(err)
		}
	}()
	if check.step == "edit" {
		v.Connect(new(player.Player), false)
	}
	v.EnableAccess(true)
	v.NativePanels(true)
	var ops op.Ops
	var in input.Router
	// Give each stage its own stall guard. Under the race detector the
	// initial kit synthesis can otherwise consume most of the WAV budget.
	deadline := time.NewTimer(time.Minute)
	defer deadline.Stop()
	for !v.CloseApproved {
		ops.Reset()
		v.Layout(layout.Context{
			Ops: &ops, Source: in.Source(), Now: time.Now(),
			Constraints: layout.Exact(image.Pt(1024, 720)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		})
		in.Frame(&ops)
		before := check.step
		if err := check.advance(s, v); err != nil {
			return s, err
		}
		if check.step != before || v.CloseApproved {
			deadline.Reset(time.Minute)
			continue
		}
		// Workers wake the view on progress and completion. Respect Gio's
		// own scheduled frames for transport retries while waiting.
		var next <-chan time.Time
		if at, ok := in.WakeupTime(); ok {
			next = time.After(time.Until(at))
		}
		select {
		case <-deadline.C:
			t.Fatal("stalled at", check.stage())
		case <-wake:
		case <-next:
		}
	}
	return s, nil
}

// The archive jobs also run this sequence through the real native window.
func TestInstallation(t *testing.T) {
	dir := t.TempDir()
	profile := filepath.Join(dir, "profile")
	check := installation{dir: dir, step: "edit"}
	s, err := runInstallation(t, &check)
	if err != nil {
		t.Fatal(check.stage(), err)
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

// The isolated check has no one to answer a Replace question. A file
// arriving at its proposed path must stop the check without a timeout.
func TestInstallationExistingFile(t *testing.T) {
	check := installation{dir: t.TempDir(), step: "save"}
	path := filepath.Join(check.dir, "Trial.json")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := runInstallation(t, &check); err != errCheckDialog || check.stage() != "write json" {
		t.Fatal(check.stage(), err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Fatal(string(data), err)
	}
}
