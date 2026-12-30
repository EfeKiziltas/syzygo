package ui

import (
	"fmt"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/gpu/headless"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestDisplayedPlayback(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	t.Cleanup(w.Stop)
	s.WantPlay = true
	s.Flush()
	p := s.Player
	beat := make([]float32, 28800) // 100 BPM at 48 kHz
	p.Render(make([]float32, 604))
	p.ReportOutput(256, 604)
	for _, label := range []string{"Beat 1", "Beat 2", "Beat 3", "Beat 4", "Beat 5"} {
		before := p.AudibleState()
		w.frame()
		// The output can cross a boundary before a reader inspects
		// the frame. Both readings must describe the same beat.
		p.Render(beat)
		p.ReportOutput(256, 604)
		if got := w.DisplayedPlayback(); !got.Playing || got != before || got == p.AudibleState() {
			t.Fatal("lost the displayed clock", got.Position, before.Position)
		}
		w.accessItem(t, "text", label)
	}
}

// The running number crosses the bar line. Only the highlighted dot
// should return to its starting point. All 16 dots must be distinct.
func checkBarDots(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	s.Practice.Enabled = true
	s.Practice.BeatsPerBar, s.Practice.CountBars = 16, 0
	w.activate(t, "play")
	gpu, err := headless.NewWindow(w.size.X, w.size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer gpu.Release()
	img := image.NewRGBA(image.Rectangle{Max: w.size})
	beat := make([]float32, 28800)
	p := s.Player
	p.Render(beat[:256])
	seen := make(map[image.Point]int)
	for i := 1; i <= 17; i++ {
		p.ReportOutput(256, 256)
		w.frame()
		r := w.accessItem(t, "text", fmt.Sprintf("Beat %d", i)).Bounds
		if err := gpu.Frame(&w.ops); err != nil {
			t.Fatal(err)
		}
		if err := gpu.Screenshot(img); err != nil {
			t.Fatal(err)
		}
		var lit image.Rectangle
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				px := img.RGBAAt(x, y)
				// The mint dot is the only coloured mark in this row.
				if int(px.G)-int(px.R) > 60 {
					lit = lit.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		prev := seen[lit.Min]
		if lit.Empty() || lit.Dx() > 9 || lit.Dy() > 9 || i <= 16 && prev != 0 || i == 17 && prev != 1 {
			t.Fatal("wrong dot on beat", i, lit, prev)
		}
		seen[lit.Min] = i
		p.Render(beat)
	}
}

func TestAccessUpdatesDuringPlayback(t *testing.T) {
	w := window(t, 1200, 820)
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	t.Cleanup(w.Stop)
	full := func() {
		t.Helper()
		items := w.AccessItems()
		update, changed := w.TakeAccess()
		if !changed || update.Partial || !slices.Equal(update.Items, items) {
			t.Fatalf("want full layer of %d items, got %d, partial %v", len(items), len(update.Items), update.Partial)
		}
	}
	only := func(item AccessItem) {
		t.Helper()
		update, changed := w.TakeAccess()
		if !changed || !update.Partial || len(update.Items) != 1 || update.Items[0] != item {
			t.Fatalf("want only %q, got %d items, partial %v", item.Label, len(update.Items), update.Partial)
		}
	}
	w.frame()
	full()
	s.WantPlay = true
	s.Flush()
	render := func(n int) {
		s.Player.Render(make([]float32, n))
		s.Player.ReportOutput(256, 604)
		w.frame()
	}
	render(256)
	full() // Stop replaces Play.
	render(30000)
	w.frame() // Skip a publication. The last delivered beat is still 1.
	only(w.accessItem(t, "text", "Beat 2"))
	render(30000)
	only(w.accessItem(t, "text", "Beat 3"))
	w.frame()
	if _, changed := w.TakeAccess(); changed {
		t.Fatal("sent the same beat twice")
	}
	w.assisted(w.accessItem(t, "button", "Open pattern").ID, "focus", "")
	full()
	mute := w.accessItem(t, "checkbox", "Track 1 mute")
	w.assisted(mute.ID, "press", "")
	full() // Focus moved and Undo became available.
	w.assisted(mute.ID, "press", "")
	only(w.accessItem(t, "checkbox", "Track 1 mute"))

	w.NativePanels(true)
	w.menu("open")
	if len(w.AccessItems()) != 0 {
		t.Fatal("controls under the sheet")
	}
	full()
	panel, ok := w.TakePanel()
	if !ok {
		t.Fatal("missing Open sheet")
	}
	w.AnswerPanel(panel.ID, "", nil)
	w.frame()
	full()
	if w.accessItem(t, "checkbox", "Track 1 mute").ID == mute.ID {
		t.Fatal("reused a retired control")
	}
}

// Measure layout, input routing and preparation of the accessibility
// tree. Reuse a single playback report from the in-memory mixer.
// GPU drawing and audio rendering are outside the timed loop.
func BenchmarkEditorFrame(b *testing.B) {
	benchmarkFrame(b, false)
}

// Include Gio's path processing, drawing and a full readback. The
// readback makes each iteration wait for its own picture to finish.
func BenchmarkDrawFrame(b *testing.B) {
	if os.Getenv("SYZYGO_MEASURE_DRAWING") != "1" {
		b.Skip("set SYZYGO_MEASURE_DRAWING=1 with a graphics backend")
	}
	benchmarkFrame(b, true)
}

func (w *testWindow) renderer(b *testing.B) func() {
	b.Helper()
	gpu, err := headless.NewWindow(w.size.X, w.size.Y)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(gpu.Release)
	img := image.NewRGBA(image.Rectangle{Max: w.size})
	return func() {
		if err := gpu.Frame(&w.ops); err != nil {
			b.Fatal(err)
		}
		if err := gpu.Screenshot(img); err != nil {
			b.Fatal(err)
		}
	}
}

func benchmarkFrame(b *testing.B, draw bool) {
	kit, err := instrument.Load()
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		size   image.Point
		tracks int
		dense  bool
	}{
		{"Starter", image.Pt(1200, 820), 4, false},
		{"Compact", image.Pt(820, 480), 4, false},
		{"LongInspector", image.Pt(820, 480), 16, false},
		{"AllPads", image.Pt(2100, 1700), 16, true},
		{"Score", image.Pt(1000, 715), 16, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			s := app.New(kit)
			w := testWindow{size: tc.size, now: time.Unix(1, 0)}
			w.View = New(s, func() {})
			w.Output(nil)
			w.EnableAccess(true)
			for len(s.Editor.Pattern().Tracks) < tc.tracks {
				if !s.Editor.Add(kit) {
					b.Fatal("cannot extend the pattern")
				}
			}
			if tc.tracks > 4 {
				s.Editor.EditTrack(2, func(row *document.Track) { row.Select(kit[instrument.HiHat][2]) })
				if tc.dense {
					s.Editor.Change(fillAllPads)
				} else {
					w.inspector = 1
				}
			}
			if tc.name == "Score" {
				w.list.ScrollTo(tc.tracks + 2)
			}
			s.Attach(new(app.Library))
			b.Cleanup(w.Stop)
			s.WantPlay = true
			s.Flush()
			s.Player.Render(make([]float32, 42000))
			s.Player.ReportOutput(256, 608)
			render := func() {}
			if draw {
				render = w.renderer(b)
			}
			for range 4 {
				w.frame()
				w.TakeAccess()
				render()
			}
			if !s.Player.State().Playing || len(w.access.items) == 0 {
				b.Fatal("missing rendered state")
			}
			switch tc.name {
			case "Score":
				if w.list.Position.First == 0 || len(s.Score.Lanes) != tc.tracks || len(s.Score.Conflicts) == 0 {
					b.Fatal("missing dense score")
				}
			case "AllPads":
				pads := 0
				for _, item := range w.access.items {
					if item.Role == "button" && strings.Contains(item.Label, " · Change to ") {
						pads++
					}
				}
				if pads != tc.tracks*music.MaxSteps {
					b.Fatalf("only %d pads visible", pads)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				w.frame()
				if _, changed := w.TakeAccess(); changed {
					b.Fatal("unchanged controls republished")
				}
				render()
			}
		})
	}
}

// Eight steps per beat fit all 32 pads on a single line at this width.
func fillAllPads(p *document.Pattern) {
	for i := range p.Tracks {
		row := &p.Tracks[i]
		row.SetCell("Xg.xxxg..xxX...gXggXxx.gg..gx.gx")
		row.Grid = music.Grid{Steps: 8, Beats: 1, Tuplet: true}
		row.EQ = [3]int{4, 5, -2}
	}
}

func TestPadLabelsAfterShorteningAndMoving(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.frame()
	labels := &w.rows[1].labels
	track := w.session.Editor.Pattern().Tracks[0]
	if n := testing.AllocsPerRun(1000, func() {
		labels.update(1, track)
	}); n != 0 {
		t.Fatal("rebuilt the same track labels", n)
	}
	step := w.accessItem(t, "button", "Track 1 step 1: accent · Change to ghost")
	w.assisted(step.ID, "press", "")
	if w.accessItem(t, "button", "Track 1 step 1: ghost · Change to rest").ID != step.ID {
		t.Fatal("new step lost its identity")
	}
	e := w.session.Editor
	e.EditTrack(1, func(row *document.Track) { row.SetCell("g") })
	w.frame()
	w.assisted(w.accessItem(t, "slider", "Track 1 position").ID, "increment", "")
	e.EditTrack(1, func(row *document.Track) { row.SetCell("g.x.x..") })
	w.frame()
	w.frame()
	if w.accessItem(t, "button", "Track 2 step 1: ghost · Change to rest").ID != step.ID ||
		labels.pads[2].title != "Track 2 step 3: stroke" || labels.pads[2].target != "1/step2" {
		t.Fatal("wrong row or stale label", labels)
	}
	w.accessItem(t, "button", "Track 2 step 3: stroke · Change to accent")
	w.assisted(step.ID, "press", "")
	if p := e.Pattern(); p.Tracks[1].Cell != "..x.x.." || p.Tracks[0].ID == 1 {
		t.Fatal("step changed the wrong track")
	}
}

func TestControlLabelsAfterMovingAndUndo(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	e := w.session.Editor
	w.frame()

	controls := func(part string) []uint64 {
		t.Helper()
		return []uint64{
			w.accessItem(t, "button", part+"settings").ID,
			w.accessItem(t, "button", part+"step duration").ID,
			w.accessItem(t, "checkbox", part+"mute").ID,
			w.accessItem(t, "checkbox", part+"solo").ID,
			w.accessItem(t, "slider", part+"volume").ID,
			w.accessItem(t, "slider", "Edit "+part+"volume").ID,
			w.accessItem(t, "slider", part+"length").ID,
			w.accessItem(t, "button", "Increase "+part+"length").ID,
			w.accessItem(t, "button", "Decrease "+part+"length").ID,
		}
	}
	original := controls("Track 1 ")
	rate := w.accessItem(t, "button", "Track 1 step duration").Label
	e.EditTrack(1, func(row *document.Track) {
		row.OwnBPM = 97
		row.Grid = music.DefaultTuplet
		row.EQ[0] = 4
	})
	w.frame()
	w.assisted(w.accessItem(t, "slider", "Track 1 position").ID, "increment", "")
	if !slices.Equal(original, controls("Track 2 ")) {
		t.Fatal("the controls did not move with the track")
	}
	w.accessItem(t, "button", "Track 2 settings · EQ active")
	w.accessItem(t, "button", "Track 2 step duration · 5 steps over 4 beats · Repeats after 7 steps · Own tempo 97 BPM")
	w.assisted(w.accessItem(t, "button", "Increase Track 2 length").ID, "press", "")
	w.accessItem(t, "button", "Track 2 step duration · 5 steps over 4 beats · Repeats after 8 steps · Own tempo 97 BPM")
	labels := &w.rows[1].labels
	if row := e.Pattern().Tracks[1]; row.ID != 1 || len(row.Cell) != 8 || labels.repeats != "Repeats after 8 steps" {
		t.Fatal("wrong repeat length", row, labels.repeats)
	}
	for range 3 { // Undo the extra step, move and timing change.
		if !e.Undo() {
			t.Fatal("missing undo")
		}
		w.frame()
	}
	if !slices.Equal(original, controls("Track 1 ")) || labels.repeats != "" || labels.ownTempo != "" {
		t.Fatal("did not restore the original controls")
	}
	if w.accessItem(t, "button", "Track 1 settings").Label != "Track 1 settings" ||
		w.accessItem(t, "button", "Track 1 step duration").Label != rate {
		t.Fatal("settings or rate still describe the previous edit")
	}
}
