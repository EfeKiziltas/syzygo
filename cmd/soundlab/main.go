// Command soundlab edits the source kit and the instruments supplied
// with Syzygo. Changes take effect when the main app is rebuilt.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	gio "gioui.org/app"

	"github.com/EfeKiziltas/syzygo/internal/buildinfo"
	"github.com/EfeKiziltas/syzygo/internal/lab"
	"github.com/EfeKiziltas/syzygo/internal/native"
	"github.com/EfeKiziltas/syzygo/internal/ui"
)

func main() {
	assets := flag.String("assets", filepath.Join("internal", "instrument"), "folder containing kit.json and instruments.json")
	version := flag.Bool("version", false, "show build version and exit")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *version {
		fmt.Println("Sound Lab", buildinfo.Version())
		return
	}
	s, err := lab.Open(*assets)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Sound Lab:", err)
		fmt.Fprintln(os.Stderr, "Run from the Syzygo source folder or pass -assets DIR.")
		os.Exit(1)
	}
	go func() {
		w := new(gio.Window)
		v := ui.NewLab(s, w.Invalidate)
		w.Option(gio.Size(1080, 690))
		if err := native.New(w, v, s.Kit).Run(false); err != nil {
			fmt.Fprintln(os.Stderr, "Sound Lab:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	gio.Main()
}
