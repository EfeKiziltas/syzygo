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
	options, err := parseArgs(os.Args[1:])
	if err != nil {
		fatal(err)
	}
	if options.version {
		fmt.Println("Syzygo", buildinfo.Version())
		return
	}
	kit, err := instrument.Load()
	if err != nil {
		fatal(err)
	}
	// Opening the desktop starts AppKit on the main thread. The sound
	// check has no window and should not start it alongside Core Audio.
	if options.audioCheck {
		if err := checkAudio(kit); err != nil {
			fatal(err)
		}
		return
	}
	go func() {
		if err := run(options, kit); err != nil {
			fatal(err)
		}
		os.Exit(0)
	}()
	gio.Main()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

type launch struct {
	path       string
	autoplay   bool
	check      bool
	audioCheck bool
	version    bool
}

func parseArgs(args []string) (launch, error) {
	if len(args) == 1 {
		switch args[0] {
		case "--version":
			return launch{version: true}, nil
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

func run(options launch, kit instrument.Kit) error {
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
