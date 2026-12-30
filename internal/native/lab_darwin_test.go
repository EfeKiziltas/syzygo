//go:build darwin && cgo && !ios && appkitcheck

package native

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	gio "gioui.org/app"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/lab"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

func TestAppKitSoundLab(t *testing.T) {
	if !inAppKit(t) {
		return
	}
	dir := t.TempDir()
	kit, err := os.ReadFile(filepath.Join("..", "instrument", "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	kitFile := filepath.Join(dir, "kit.json")
	list := filepath.Join(dir, "instruments.json")
	if err = os.WriteFile(kitFile, kit, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(list, []byte(`{"version":1,"instruments":[]}`), 0600); err != nil {
		t.Fatal(err)
	}

	s, err := lab.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := new(player.Player)
	w := new(gio.Window)
	v := ui.NewLab(s, w.Invalidate)
	v.Connect(p, false)
	d := showWindow(t, w, v, s.Kit)
	for _, trial := range []struct{ action, via, value string }{
		{"lab type name", "click", "r"},
		{"lab type length", "click", "1.25"},
		{"lab type name", "press", "r"},
		{"lab type length", "press", "1.25"},
	} {
		d.check(trial.action, trial.via)
		d.wait("first edit in Sound Lab", func() bool {
			for _, item := range v.AccessItems() {
				if item.Role == "editor" && item.Focused {
					end := len(trial.value)
					return item.Value == trial.value && item.Selection == (ui.TextRange{Start: end, End: end})
				}
			}
			return false
		})
		d.perform("escape")
		d.wait("cancel Sound Lab edit", func() bool { return !v.Menu().Locked && !s.Current.Dirty() })
		if trial.via == "press" {
			if trial.action == "lab type name" {
				d.check("focus", "Sound Lab rename sound Bright")
			} else {
				d.check("focus", "Sound Lab Bright Length ")
			}
		}
	}
	d.perform("lab new")
	d.check("press", "Kick")
	d.check("press", "Kick "+s.Kit[instrument.Kick][0].Label)
	d.wait("new kick", func() bool { return !v.Menu().Locked && v.Title() == "My Kick — Sound Lab" })

	d.perform("play")
	d.wait("kick playback", p.Requested)
	var buf, want [1024]float32
	p.Render(buf[:])
	a := p.State()
	if !a.Playing || a.Peak == 0 || a.Position.Beat <= 0 || len(a.Plan.Parts) != 1 {
		t.Fatal("expected the kick in the in-memory output")
	}
	// Alone begins with an accent. Only that hit may ring after Stop.
	var kick audio.Mixer
	kick.Start(a.Plan)
	kick.Preview(1, false)
	kick.RenderPreviews(want[:])
	if buf != want {
		t.Fatal("playback did not start with one kick")
	}
	d.perform("save")
	d.perform("stop")
	d.wait("saved kick", func() bool { return !p.Requested() && v.Menu().Files && len(s.Supplied) == 1 })
	for i := 0; i < 2*p.Rate(); i += len(buf) {
		p.Render(buf[:])
		kick.RenderPreviews(want[:])
		if p.State().Playing || buf != want {
			t.Fatalf("Stop changed the kick or allowed another hit at frame %d", i+len(buf))
		}
	}
	if buf != [1024]float32{} {
		t.Fatal("expected silence after the kick")
	}
	got, err := storage.ReadSupplied(list)
	if err != nil || len(got) != 1 || !got[0].Equal(s.Current.Row().Made) {
		t.Fatalf("wrong instrument on disk: %v", err)
	}

	d.check("press", "Sound Lab duplicate sound")
	d.wait("unsaved sound", func() bool { return s.Current.Dirty() && len(s.Current.Row().Made.Sounds) == 2 })
	draft := s.Current
	d.perform("open")
	d.check("press", "Open Ride from the kit")
	d.wait("parked draft", func() bool { return s.Current.Family == instrument.Ride && len(s.Parked) == 1 })
	d.perform("open")
	d.check("press", "Open My Kick  ·  Draft 1  ·  "+draft.Row().Sound.Name)
	d.wait("resumed kick", func() bool { return s.Current == draft && len(s.Parked) == 0 && s.Current.Row().Sound.Slot == 1 })

	d.perform("lab quit")
	d.wait("discard question", func() bool { return v.Menu().Locked })
	d.perform("lab locked")
	d.check("press", "Keep editing")
	d.wait("kept draft", func() bool { return v.Menu().Undo && s.Unsaved() == 1 })
	d.perform("undo")
	d.wait("undo duplicate", func() bool { return s.Unsaved() == 0 })
	d.close()

	if data, err := os.ReadFile(kitFile); err != nil || !bytes.Equal(kit, data) {
		t.Fatalf("editing a supplied instrument changed the kit: %v", err)
	}
}
