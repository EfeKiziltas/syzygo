// Command syzygo runs the desktop drum machine.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gio "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/buildinfo"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/native"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("Syzygo", buildinfo.Version())
		return
	}
	go func() {
		if err := run(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	gio.Main()
}

type launch struct {
	path     string
	autoplay bool
}

func parseArgs(args []string) (launch, error) {
	var options launch
	usage := errors.New("usage: syzygo [--autoplay] [pattern.json]")
	for _, arg := range args {
		switch {
		case arg == "--autoplay" && !options.autoplay:
			options.autoplay = true
		case arg == "" || strings.HasPrefix(arg, "-") || options.path != "":
			return launch{}, usage
		default:
			options.path = arg
		}
	}
	return options, nil
}

func run(args []string) error {
	options, err := parseArgs(args)
	if err != nil {
		return err
	}
	kit, err := instrument.Load()
	if err != nil {
		return err
	}
	s := app.New(kit)
	if options.path != "" {
		path, err := filepath.Abs(options.path)
		if err != nil {
			return err
		}
		p, err := storage.Load(path, kit)
		if err != nil {
			return err
		}
		s.Open(p, path)
	}
	w := new(gio.Window)
	view := ui.New(s, w.Invalidate)
	view.StartHome(storage.DataDir())
	platform := native.New(w, view, kit)
	title := s.WindowTitle()
	w.Option(gio.Title(title), gio.Size(1200, 820), gio.MinSize(ui.MinWidth, ui.MinHeight))
	monitor := device.NewMonitor(func(p *player.Player) (device.Stream, error) { return device.Open(p) }, w.Invalidate)
	autoplay := options.autoplay && s.Offer == nil
	var ops op.Ops
	minimised := false
	for {
		ev := w.Event()
		platform.Event(ev)
		switch e := ev.(type) {
		case gio.DestroyEvent:
			s.Player.Stop()
			monitor.Close()
			return errors.Join(e.Err, view.Close())
		case gio.ConfigEvent:
			minimised = e.Config.Mode == gio.Minimized
		case *gio.ClosingEvent:
			if !view.WindowClose() {
				e.Abort()
				if minimised {
					w.Option(gio.Windowed.Option())
				}
			}
		case gio.FrameEvent:
			gtx := gio.NewContext(&ops, e)
			change, next := monitor.Poll(gtx.Now, view.Retry)
			view.Retry = false
			if change.Err != nil {
				view.Output(change.Err)
				autoplay = false
			} else if change.Player != nil {
				s.Connect(change.Player)
				view.Output(nil)
				if autoplay && s.Offer == nil && !view.CloseApproved {
					s.WantPlay = true
				}
				autoplay = false
			}
			if !next.IsZero() {
				gtx.Execute(op.InvalidateCmd{At: next})
			}
			platform.BeforeFrame()
			view.Layout(gtx)
			e.Frame(gtx.Ops)
			platform.AfterFrame()
			if next := s.WindowTitle(); next != title {
				title = next
				w.Option(gio.Title(title))
			}
			if view.CloseApproved {
				w.Perform(system.ActionClose)
			}
		}
	}
}
