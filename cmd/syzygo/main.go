// Command syzygo runs the desktop drum machine.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	gio "gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/device"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

func main() {
	go func() {
		if err := run(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	gio.Main()
}

type output struct {
	library *app.Library
	device  *device.Device
	err     error
}

func run(args []string) error {
	if len(args) > 1 {
		return errors.New("usage: syzygo [pattern.json]")
	}
	kit, err := instrument.Load()
	if err != nil {
		return err
	}
	s := app.New(kit)
	if len(args) == 1 {
		path, err := filepath.Abs(args[0])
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
	title := s.WindowTitle()
	w.Option(gio.Title(title), gio.Size(1200, 820), gio.MinSize(820, 480))
	// One opening at a time. Never attach a second output to the same player.
	var pending chan output
	var active *device.Device
	connect := func(warm bool) {
		s.Player = new(player.Player)
		outputPlayer := s.Player
		ch := make(chan output, 1)
		pending = ch
		go func() {
			var library *app.Library
			if warm {
				library = new(app.Library)
				library.Warm(kit)
			}
			d, err := device.Open(outputPlayer)
			ch <- output{library, d, err}
			w.Invalidate()
		}()
	}
	connect(true)
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case gio.DestroyEvent:
			s.Player.Stop()
			if pending != nil {
				active = (<-pending).device
			}
			if active != nil {
				active.Close()
			}
			return errors.Join(e.Err, view.Close())
		case *gio.ClosingEvent:
			if !view.RequestClose() {
				e.Abort()
			}
		case gio.FrameEvent:
			select {
			case out := <-pending:
				pending = nil
				if out.library != nil {
					s.Attach(out.library)
				}
				active = out.device
				view.Output(out.err)
			default:
			}
			if active != nil {
				if err := active.Err(); err != nil {
					view.Output(err)
					active.Close()
					active = nil
				}
			}
			gtx := gio.NewContext(&ops, e)
			view.Layout(gtx)
			e.Frame(gtx.Ops)
			if next := s.WindowTitle(); next != title {
				title = next
				w.Option(gio.Title(title))
			}
			if view.Retry && pending == nil && active == nil {
				view.Retry = false
				connect(false)
			}
			if view.CloseApproved {
				w.Perform(system.ActionClose)
			}
		}
	}
}
