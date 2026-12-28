// Command render exports a pattern with no window or audio device.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func main() {
	flag.Usage = func() { fmt.Fprintln(os.Stderr, "Usage: render OUTPUT.wav|OUTPUT.mid") }
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := render(flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func render(path string) error {
	kit, err := instrument.Load()
	if err != nil {
		return err
	}
	p := document.Starter(kit)
	return storage.WriteNew(path, func(w io.Writer) error {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mid", ".midi":
			return export.MIDI(w, p)
		case ".wav":
			var library app.Library
			plan := library.Prepare(p, app.DefaultPractice())
			_, err := export.WAV(w, plan, p.ExportSpan())
			return err
		default:
			return fmt.Errorf("choose a .wav or .mid destination")
		}
	})
}
