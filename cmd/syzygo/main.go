// Command syzygo runs the desktop drum machine.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gio "gioui.org/app"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/buildinfo"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/native"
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
	path       string
	autoplay   bool
	check      bool
	audioCheck bool
}

func parseArgs(args []string) (launch, error) {
	if len(args) == 1 {
		switch args[0] {
		case "--check":
			return launch{check: true}, nil
		case "--check-audio":
			return launch{audioCheck: true}, nil
		}
	}
	var options launch
	usage := errors.New("usage: syzygo [--autoplay] [pattern.json] | --check | --check-audio | --version")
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
	if options.audioCheck {
		return checkAudio(kit)
	}
	s := app.New(kit)
	if options.check {
		return checkInstall(s)
	}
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
	w.Option(gio.Size(1200, 820))
	return native.New(w, view, kit).Run(options.autoplay)
}
