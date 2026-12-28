// Command render exports a pattern with no window or audio device.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func main() {
	input := flag.String("in", "", "path to a built-in kit pattern (default: starter groove)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: render [-in pattern.json] OUTPUT.wav|OUTPUT.mid|OUTPUT.svg|OUTPUT.json")
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := render(*input, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func render(input, path string) error {
	kit, err := instrument.Load()
	if err != nil {
		return err
	}
	p := document.Starter(kit)
	if input != "" {
		p, err = storage.Load(input, kit)
		if err != nil {
			return err
		}
	}
	_, err = app.WriteFrom(input, path, p, kit)
	return err
}
