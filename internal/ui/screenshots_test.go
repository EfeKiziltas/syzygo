package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// TestScreenshots is opt-in. It sends the actual window operations to Gio's
// offscreen GPU backend, including the same fonts and layout as the app.
func TestScreenshots(t *testing.T) {
	dir := os.Getenv("SYZYGO_SCREENSHOTS")
	if dir == "" {
		t.Skip("set SYZYGO_SCREENSHOTS to an output directory")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Run("Track names", checkTrackHeadings)
	t.Run("Pad changes", checkPadChanges)
	t.Run("Drawing changes", checkDrawingChanges)
	t.Run("Score changes", checkScoreChanges)
	t.Run("Cycle length", checkCycleLength)
	t.Run("Beats per bar", checkBarDots)
	snap := func(name string, w *testWindow) {
		t.Helper()
		w.frame()
		w.frame()
		gpu, err := headless.NewWindow(w.size.X, w.size.Y)
		if err != nil {
			t.Fatal(err)
		}
		defer gpu.Release()
		if err := gpu.Frame(&w.ops); err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rectangle{Max: w.size})
		if err := gpu.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(file, img); err != nil {
			file.Close()
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	lab := labWindow(t)
	snap("sound-lab", lab)
	lab.activate(t, "lab/groove")
	lab.activate(t, "lab/kit")
	lab.activate(t, "choice/hi_hat")
	lab.activate(t, "choice/hi_hat/9")
	lab.activate(t, "lab/duplicate")
	lab.activate(t, "lab/open")
	lab.activate(t, "lab/open/hi_hat")
	lab.SetLight(true)
	snap("sound-lab-kit", lab)
	lab.activate(t, "lab/open")
	snap("sound-lab-open", lab)
	lab.shortcut(key.NameEscape, 0)
	lab.size = image.Pt(820, 480)
	snap("sound-lab-compact", lab)
	w := window(t, 1200, 820)
	snap("starter", w)
	w.session.Attach(new(app.Library))
	w.session.WantPlay = true
	w.session.Flush()
	w.session.Player.Render(make([]float32, 42000))
	w.session.Player.ReportOutput(256, 608)
	snap("playing", w)
	w.SetLight(true)
	snap("light", w)
	w.SetLight(false)
	w.size = image.Pt(1000, 736)
	snap("standard", w)
	w.size = image.Pt(820, 480)
	snap("narrow", w)
	wrapped := window(t, 820, 480)
	wrapped.session.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 103 })
	snap("cycle-wrap", wrapped)
	wrapped.SetLight(true)
	snap("light-cycle-wrap", wrapped)
	w.session.WantPlay = false
	w.size = image.Pt(1440, 900)
	snap("wide", w)
	w.inspector = 2
	snap("inspector", w)
	w.SetLight(true)
	snap("light-inspector", w)
	w.SetLight(false)
	hats := window(t, 820, 480)
	hats.activate(t, "2/sound")
	hats.focusButton(t, "2/preset4")
	snap("hats", hats)
	w.inspector = 0
	w.session.Editor.EditTrack(2, func(row *document.Track) { row.Select(w.session.Kit[instrument.HiHat][2]) })
	snap("conflicts", w)
	w.session.Editor.EditTrack(1, func(row *document.Track) {
		row.SetCell(row.Cell.Resize(32))
		row.Grid = music.DefaultTuplet
		row.OwnBPM = 87
	})
	w.inspector = 1
	w.masterEQ = true
	w.session.Practice.Enabled = true
	w.size = image.Pt(820, 980)
	snap("expanded", w)
	w.ask(wavFile)
	snap("export", w)

	w = window(t, 1200, 820)
	w.activate(t, "1/sound")
	w.activate(t, "1/ownSound")
	w.activate(t, "1/make/add")
	w.activate(t, "choice/ride/3")
	w.activate(t, "1/make/indigo")
	snap("maker", w)
	w.activate(t, "1/make/preset")
	snap("presets", w)
	w.chooser = nil
	w.size = image.Pt(820, 680)
	snap("maker-small", w)
	w.SetLight(true)
	snap("light-maker", w)
	w.SetLight(false)
	w.activate(t, "1/make/note")
	w.size = image.Pt(820, 480)
	snap("notes", w)

	w = window(t, 820, 480)
	w.showInvalid(t)
	snap("notation", w)
	w = window(t, 820, 480)
	w.session.Attach(new(app.Library))
	w.session.Editor.EditTrack(1, func(row *document.Track) {
		row.Grid = music.Grid{Steps: 32, Beats: 1, Tuplet: true}
		row.SetCell(".gXx.gXx.g")
	})
	w.activate(t, "play")
	w.session.Player.Render(make([]float32, 128))
	w.router.Source().Execute(key.FocusCmd{Tag: &w.controls["1/step0"].Clickable})
	snap("focus", w)
	w.SetLight(true)
	snap("light-focus", w)
	w = window(t, 820, 480)
	w.manyNotices()
	snap("notices", w)
}
