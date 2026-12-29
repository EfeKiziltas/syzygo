package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	gio "gioui.org/app"
	"gioui.org/io/input"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/native"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// --check uses the installed editor, bundled sounds and normal file workers.
// Its only input is the sequence below. It never opens an audio device.
func checkInstall(s *app.Session) (err error) {
	dir, err := os.MkdirTemp("", "syzygo-check-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()

	w := new(gio.Window)
	w.Option(gio.Title("Checking Syzygo"), gio.Size(1024, 720))
	v := ui.New(s, w.Invalidate)
	profile := filepath.Join(dir, "profile")
	v.StartHome(profile, nil)
	v.Connect(new(player.Player), false)
	v.EnableAccess(true)
	v.NativePanels(true)
	platform := native.New(w, v, s.Kit)
	check := installation{dir: dir, step: "edit"}
	err = check.run(s, v, platform)
	v.Stop()
	if err := errors.Join(err, v.Close()); err != nil {
		return err
	}
	if err := checkResume(s, profile); err != nil {
		return err
	}
	fmt.Printf("Verified %s/%s editor, tempo, silent playback, JSON, MIDI, WAV, SVG and resume\n", runtime.GOOS, runtime.GOARCH)
	return nil
}

func (c *installation) run(s *app.Session, v *ui.View, platform *native.Window) error {
	var ops op.Ops
	var isolated input.Router
	deadline := time.Now().Add(time.Minute)
	for {
		switch e := platform.NextEvent().(type) {
		case gio.DestroyEvent:
			if e.Err != nil {
				return e.Err
			}
			if !v.CloseApproved || c.step != "close" {
				return fmt.Errorf("installation check interrupted during %s", c.stage())
			}
			return nil
		case gio.FrameEvent:
			gtx := gio.NewContext(&ops, e)
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(30 * time.Millisecond)})
			// Ignore external input and native menu actions. Only this
			// check can supply a file name or press a control.
			gtx.Source = isolated.Source()
			v.Layout(gtx)
			e.Frame(&ops)
			if time.Now().After(deadline) {
				return fmt.Errorf("installation check stalled during %s", c.stage())
			}
			if err := c.advance(s, v); err != nil {
				return fmt.Errorf("installation check failed during %s: %w", c.stage(), err)
			}
			platform.AfterFrame()
		}
	}
}

type installation struct {
	dir, step string
	file      int
}

var errCheckDialog = errors.New("unexpected dialog after choosing the destination")

var trialFiles = [...]struct{ command, ext, signature string }{
	{"saveAs", "json", `"bpm"`},
	{"midi", "mid", "MThd"},
	{"wav", "wav", "WAVEfmt "},
	{"svg", "svg", "101 bpm, realigns every "},
}

func (c *installation) stage() string {
	switch c.step {
	case "save", "destination", "write":
		return c.step + " " + trialFiles[c.file].ext
	}
	return c.step
}

// advance runs on the window goroutine, after submitting each frame.
func (c *installation) advance(s *app.Session, v *ui.View) error {
	menu := v.Menu()
	command := func(name string) { v.QueueMenu(ui.MenuAction{Name: name, Version: menu.Version}) }
	switch c.step {
	case "edit":
		for _, item := range v.AccessItems() {
			if item.Role == "slider" && strings.HasPrefix(item.Label, "Master tempo") {
				v.QueueAccess(ui.AccessAction{ID: item.ID, Action: "increment"})
				c.step = "tempo"
				break
			}
		}
	case "tempo":
		if s.Editor.Pattern().BPM == 101 && menu.Undo && s.Dirty() {
			command("play")
			c.step = "play"
		}
	case "play":
		if !s.Player.State().Requested {
			return nil
		}
		var out [256]float32
		s.Player.Render(out[:])
		a := s.Player.State()
		s.Player.Render(out[:])
		b := s.Player.State()
		if !b.Playing || b.Position.Beat <= a.Position.Beat || max(a.Peak, b.Peak) <= 0 {
			return errors.New("expected sound and an advancing playhead")
		}
		c.step = "beat"
	case "beat":
		shown := v.DisplayedPlayback()
		if !shown.Playing || shown.Position != s.Player.AudibleState().Position ||
			!slices.ContainsFunc(v.AccessItems(), func(item ui.AccessItem) bool {
				return item.Role == "text" && item.Label == "Beat 1"
			}) {
			return errors.New("expected the editor to show the first beat")
		}
		command("play")
		c.step = "stop"
	case "stop":
		var out [256]float32
		s.Player.Render(out[:])
		if !s.WantPlay && !s.Player.State().Playing {
			c.step = "save"
		}
	case "save":
		if menu.Files {
			command(trialFiles[c.file].command)
			c.step = "destination"
		}
	case "destination":
		p, ok := v.TakePanel()
		if !ok || p.Open || p.Extension != trialFiles[c.file].ext {
			return fmt.Errorf("expected a %s destination", trialFiles[c.file].ext)
		}
		v.AnswerPanel(p.ID, filepath.Join(c.dir, "Trial."+p.Extension), nil)
		c.step = "write"
	case "write":
		if menu.Locked {
			return errCheckDialog
		}
		if !menu.Files {
			return nil
		}
		f := trialFiles[c.file]
		data, err := os.ReadFile(filepath.Join(c.dir, "Trial."+f.ext))
		if err != nil {
			return err
		}
		if len(data) < 44 || !bytes.Contains(data[:min(len(data), 512)], []byte(f.signature)) {
			return fmt.Errorf("invalid %s file", f.ext)
		}
		c.file++
		if c.file < len(trialFiles) {
			c.step = "save"
		} else {
			v.WindowClose()
			c.step = "close"
		}
	}
	return nil
}

func checkResume(s *app.Session, profile string) error {
	next := app.New(s.Kit)
	h := app.StartHome(profile, next, func() {})
	err := h.Close(next, true)
	if s.Path == "" || next.Path != s.Path || next.Dirty() || next.Offer != nil || !next.Editor.Pattern().Equal(s.Editor.Pattern()) {
		return errors.Join(errors.New("failed to resume saved pattern"), err)
	}
	return err
}
