package main

import (
	"crypto/sha256"
	"encoding/xml"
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
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

// The file panels return absolute paths, even with a relative TMPDIR.
func checkFolder() (string, error) {
	root, err := filepath.Abs(os.TempDir())
	if err != nil {
		return "", err
	}
	return os.MkdirTemp(root, "syzygo-check-")
}

// --check uses the installed editor, bundled sounds and normal file workers.
// Its only input is the sequence below. It never opens an audio device.
func checkInstall(s *app.Session) (err error) {
	dir, err := checkFolder()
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
	fmt.Println("MIDI and WAV matched Syzygy v2.1.0 at 101 BPM.")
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

// The two binary files are the complete exports from Syzygy v2.1.0
// after changing the starter tempo to 101 BPM, including the WAV tail.
var trialFiles = [...]struct{ command, ext, digest string }{
	{"saveAs", "json", ""},
	{"midi", "mid", "bd4dbc923e2e31ed2c5cf2fae4f8da01b673fe7bab9d185c87a9fb9067cb1f9e"},
	{"wav", "wav", "a620db5f46bc1bbe160e46ae6302abf11584500d0382db600b711111868f9b2e"},
	{"svg", "svg", ""},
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
		if err := c.verifyFile(s); err != nil {
			return err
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

func (c *installation) verifyFile(s *app.Session) error {
	f := trialFiles[c.file]
	path := filepath.Join(c.dir, "Trial."+f.ext)
	if f.ext == "json" {
		saved, err := storage.Load(path, s.Kit)
		if err != nil {
			return err
		}
		if s.Path != path || s.Dirty() || !saved.Equal(s.Editor.Pattern()) {
			return errors.New("saved pattern differs from the editor")
		}
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if f.ext == "svg" {
		var sheet struct {
			XMLName     xml.Name `xml:"svg"`
			Title       string   `xml:"title"`
			Description string   `xml:"desc"`
			Lines       []struct {
				Tracks []struct{} `xml:"g"`
			} `xml:"g"`
		}
		if err := xml.Unmarshal(data, &sheet); err != nil {
			return err
		}
		if sheet.Title != "Trial" || sheet.Description != "101 bpm, realigns every 42 beats" || len(sheet.Lines) != 3 {
			return errors.New("expected the three-line overview for Trial at 101 BPM")
		}
		for i, line := range sheet.Lines {
			if len(line.Tracks) != 4 {
				return fmt.Errorf("expected four tracks on overview line %d", i+1)
			}
		}
		return nil
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != f.digest {
		return fmt.Errorf("exported Trial.%s differs from Syzygy v2.1.0", f.ext)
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
