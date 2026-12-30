package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestOverviewDuringNativeEdit(t *testing.T) {
	w := window(t, 1000, 736)
	w.NativePanels(true)
	w.EnableAccess(true)
	release := key.Event{Name: "E", Modifiers: key.ModShortcut | key.ModAlt, State: key.Release}
	w.router.Queue(release)
	w.frame()
	if w.dialog != nil {
		t.Fatal("received a text command without a field")
	}
	w.activate(t, "1/sound")
	w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
	w.shortcut("A", key.ModShortcut)
	w.router.Queue(key.EditEvent{Range: w.router.EditorState().Selection.Range, Text: "g"},
		key.SelectionEvent{Start: 1, End: 1})
	w.router.Queue(release)
	w.router.Queue(key.EditEvent{Range: key.Range{Start: 1, End: 1}, Text: "x"},
		key.SelectionEvent{Start: 2, End: 2})
	w.frame()
	p, ok := w.TakePanel()
	if !ok || p.Extension != "svg" {
		t.Fatal("missing overview sheet", p)
	}
	w.AnswerPanel(p.ID, "", nil)
	for range 3 {
		w.frame()
	}
	field := w.accessItem(t, "editor", "Track 1 notation")
	if !field.Focused || field.Value != "g" || field.Selection != (TextRange{1, 1}) {
		t.Fatal("lost the note or caret after Cancel", field.Focused, field.Value, field.Selection)
	}
}

func TestExportOverview(t *testing.T) {
	w := window(t, 820, 480)
	w.folded = true
	w.shortcut("E", key.ModShortcut|key.ModAlt)
	if w.dialog == nil || w.dialog.action != svgFile || filepath.Base(w.dialog.path.Text()) != "overview.svg" {
		t.Fatal("overview shortcut")
	}
	w.shortcut(key.NameEscape, 0)
	w.shortcut("E", key.ModShortcut)
	if filepath.Base(w.dialog.path.Text()) != "pattern.mid" {
		t.Fatal("expected pattern.mid")
	}
	w.activate(t, "file.WAV")
	if filepath.Base(w.dialog.path.Text()) != "pattern.wav" {
		t.Fatal("expected pattern.wav")
	}
	w.activate(t, "file.SVG")
	if filepath.Base(w.dialog.path.Text()) != "overview.svg" {
		t.Fatal("expected overview.svg")
	}
	w.shortcut(key.NameEscape, 0)
	dir := t.TempDir()
	w.session.Path = filepath.Join(dir, "Çift & 7.v2.json")
	w.ask(svgFile)
	if w.dialog.path.Text() != filepath.Join(dir, "Çift & 7.v2.svg") {
		t.Fatal(w.dialog.path.Text())
	}
	file := filepath.Join(dir, "different.svg")
	w.dialog.path.SetText(file)
	w.submit()
	w.session.Editor.EditTrack(1, func(t *document.Track) { t.OwnBPM = 100 })
	w.session.Flush()
	w.finishFile(t)
	data, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(data), "Çift &amp; 7.v2") || !w.folded {
		t.Fatal("lost original title or score", err)
	}
	w.ask(svgFile)
	w.dialog.path.SetText(file)
	w.submit()
	if w.busy || w.dialog.message == "" {
		t.Fatal("unavailable export started")
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(data) {
		t.Fatal("existing score was damaged")
	}
	w.shortcut(key.NameEscape, 0)
	w.ask(midiFile)
	if w.dialog.action != midiFile {
		t.Fatal("lost the requested action")
	}
}

func TestLimbNotice(t *testing.T) {
	w := window(t, 820, 480)
	defer w.Stop()
	w.EnableAccess(true)
	s := w.session
	clearNotice := func() {
		t.Helper()
		w.frame()
		w.frame()
		if w.controls["limbNotice"] != nil {
			t.Fatal("unexpected limb warning")
		}
	}
	clearNotice()
	w.folded = true
	s.Editor.EditTrack(2, func(row *document.Track) {
		row.Select(s.Kit[instrument.HiHat][2])
		row.Muted = true
	})
	w.frame()
	w.frame()
	b := w.accessItem(t, "button", "9 limb conflicts")
	if b.Hint != "Show the limb check in the overview" || !b.CanPress {
		t.Fatal(b)
	}
	w.assisted(b.ID, "press", "")
	w.wantFocus(t, "overview")
	w.accessItem(t, "text", "Beat 2 · Tracks 1, 2, 3 need more than two hands")
	w.shortcut("Z", key.ModShortcut)
	clearNotice()
	w.folded = true
	w.list.ScrollTo(0)
	w.assisted(b.ID, "press", "")
	if !w.folded {
		t.Fatal("cleared warning still active")
	}

	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 103 })
	w.frame()
	w.frame()
	w.hoverLabel(t, "Limbs not checked")
	if w.tip.text != b.Hint {
		t.Fatal(w.tip.text)
	}
	w.focusButton(t, "play")
	w.shortcut(key.NameTab, key.ModShift)
	w.wantFocus(t, "limbNotice")
	w.shortcut(key.NameSpace, 0)
	if w.folded || s.WantPlay || !w.accessItem(t, "button", "Cycle overview · A track has its own tempo").Focused {
		t.Fatal("Space should reveal the reason without playing")
	}
	w.shortcut("Z", key.ModShortcut)
	clearNotice()
	s.Editor.Change(func(p *document.Pattern) { p.Tracks = nil })
	clearNotice()
}

func TestConflictDetailsAndKeys(t *testing.T) {
	w := window(t, 1440, 900)
	s := w.session
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	w.frame()
	w.frame()
	w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: pointer.Move, Position: f32.Pt(274, 773)})
	w.frame()
	w.frame()
	if !strings.Contains(w.tip.text, "Track 1 step 5 (Ride · Bow)") || !strings.Contains(s.Advice.Steps, "Track 1 step 5 (Ride · Bow)") {
		t.Fatal("mismatched hover", w.tip.text, s.Advice.Steps)
	}
	w.activate(t, "overview")
	if !w.folded {
		t.Fatal("did not fold")
	}
	w.activate(t, "conflicts")
	if w.folded || s.Conflict != 0 || w.page != 0 {
		t.Fatal("did not reveal issue")
	}
	w.router.Source().Execute(key.FocusCmd{Tag: &w.controls["conflicts"].Clickable})
	w.frame()
	w.shortcut(key.NameLeftArrow, 0)
	if s.Conflict != 8 || w.page != 2 || !strings.Contains(s.Advice.Reason, "Beat 40") {
		t.Fatal("previous conflict key", s.Conflict, w.page, s.Advice)
	}
	w.shortcut(key.NameRightArrow, 0)
	if s.Conflict != 0 || w.page != 0 {
		t.Fatal("next conflict key", s.Conflict, w.page)
	}
	w.activate(t, "prevConflict")
	if s.Conflict != 8 || w.page != 2 {
		t.Fatal("previous did not show the page")
	}
	w.activate(t, "nextConflict")
	w.activate(t, "overview")
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][9]) })
	w.frame()
	if !w.folded || len(s.Score.Conflicts) != 0 || s.Advice.Reason != "" {
		t.Fatal("stale folded report")
	}
	s.Editor.Undo()
	w.frame()
	if !w.folded || s.Score.ConflictLabel != "9 conflicts" || s.Advice.Steps == "" {
		t.Fatal("undo behind folded overview")
	}
	w.activate(t, "cycle")
	if w.folded {
		t.Fatal("cycle link did not open overview")
	}
}

func TestOverviewSummary(t *testing.T) {
	w := window(t, 1200, 820)
	defer w.Stop()
	w.EnableAccess(true)
	check := func(want string) {
		t.Helper()
		w.frame()
		w.frame()
		w.hoverLabel(t, "Cycle overview")
		button := w.accessItem(t, "button", "Cycle overview")
		if button.Hint != want || w.tip.text != want {
			t.Fatalf("overview help %q, hover %q, want %q", button.Hint, w.tip.text, want)
		}
	}
	const starter = "42 beats, 4 tracks, 52 limb meetings, no limb conflicts."
	check(starter)
	w.activate(t, "overview")
	s := w.session
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	check("42 beats, 4 tracks, 52 limb meetings, 9 limb conflicts.")
	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 103 })
	check("")
	s.Editor.Undo()
	s.Editor.Undo()
	check(starter)
	if !w.folded {
		t.Fatal("reading the summary opened the chart")
	}
}

func TestConflictHintFollowsScroll(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	for s.Editor.Add(s.Kit) {
	}
	s.Editor.EditTrack(2, func(row *document.Track) { row.Select(s.Kit[instrument.HiHat][2]) })
	s.Editor.Change(fillAllPads)
	w.list.ScrollTo(len(s.Editor.Pattern().Tracks) + 2)
	w.frame()
	ride, kick := s.Score.Lanes[0][0].Mark, s.Score.Lanes[3][0].Mark
	if ride == "" || kick == "" || ride == kick {
		t.Fatal("expected separate ride and kick conflicts")
	}
	start := w.findLabel(t, ride).Bounds
	end := w.findLabel(t, kick).Bounds
	centre := start.Min.Add(start.Max).Div(2)
	point := f32.Pt(float32(centre.X), float32(centre.Y))
	distance := float32(end.Min.Y - start.Min.Y)
	for _, step := range []struct {
		kind pointer.Kind
		dy   float32
		want string
	}{
		{pointer.Move, 0, ride},
		{pointer.Scroll, distance, kick},
		{pointer.Scroll, -distance, ride},
	} {
		w.router.Queue(pointer.Event{Source: pointer.Mouse, Kind: step.kind, Position: point, Scroll: f32.Pt(0, step.dy)})
		w.frame()
		if w.tip.text != step.want {
			t.Fatalf("read %q at the pointer, want %q", w.tip.text, step.want)
		}
	}
}

func TestLimbControls(t *testing.T) {
	w := window(t, 1200, 1100)
	s := w.session
	s.Attach(new(app.Library))
	w.frame()
	if p := s.Editor.Pattern(); p.Tracks[3].Limb() != instrument.RightFoot || p.Tracks[1].Limb() != instrument.LeftFoot {
		t.Fatal("pedal defaults")
	}
	w.activate(t, "1/sound")
	w.activate(t, "1/limbRight hand")
	w.activate(t, "1/preset1")
	if s.Editor.Pattern().Tracks[0].Pin != instrument.RightHand {
		t.Fatal("compatible pin lost")
	}
	w.activate(t, "1/kick")
	if s.Editor.Pattern().Tracks[0].Pin != 0 {
		t.Fatal("incompatible hand pin")
	}
	w.activate(t, "undo")
	if s.Editor.Pattern().Tracks[0].Pin != instrument.RightHand {
		t.Fatal("undo lost hand pin")
	}
	w.activate(t, "play")
	var buf [64]float32
	s.Player.Render(buf[:])
	sound := s.Player.State().Plan.Parts[0].Sound
	w.activate(t, "1/limbLeft hand")
	s.Player.Render(buf[:])
	if !strings.Contains(s.Score.Labels[0], "LH") || s.Player.State().Plan.Parts[0].Sound != sound {
		t.Fatal("limb did not redraw or changed sound")
	}
	w.activate(t, "1/kick")
	w.activate(t, "1/limbLeft foot")
	if s.Editor.Pattern().Tracks[0].Limb() != instrument.LeftFoot {
		t.Fatal("manual foot")
	}
	w.activate(t, "1/limbAuto")
	if s.Editor.Pattern().Tracks[0].Limb() != instrument.RightFoot {
		t.Fatal("automatic foot")
	}
}

func TestCycleLink(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	s.Attach(new(app.Library))
	w.folded = true
	w.click(491, 97, pointer.ButtonPrimary)
	focused := func(id string) bool {
		btn := w.controls[id]
		return btn != nil && w.router.Source().Focused(&btn.Clickable)
	}
	if w.folded || w.list.Position.First == 0 || focused("cycle") || focused("overview") {
		t.Fatal("pointer should reveal without focusing", w.list.Position)
	}
	w.shortcut(key.NameSpace, 0)
	if !s.WantPlay {
		t.Fatal("pointer swallowed Space")
	}
	s.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 103 })
	w.folded = true
	w.list.ScrollTo(0)
	w.frame()
	button := &w.controls["cycle"].Clickable
	w.router.Source().Execute(key.FocusCmd{Tag: button})
	w.frame()
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press})
	w.frame()
	s.Player.Render(make([]float32, 256))
	w.frame()
	if !focused("cycle") || !w.folded || !s.Player.State().Playing {
		t.Fatal("focus or playback lost as the first beat arrived")
	}
	w.router.Queue(key.Event{Name: key.NameSpace, State: key.Release})
	w.frame()
	w.frame()
	if w.folded || !focused("overview") || s.Score.Hidden == "" || !s.WantPlay {
		t.Fatal("Space should focus explanation", w.folded, focused("overview"), s.Score.Hidden, s.WantPlay)
	}
	s.Editor.Undo()
	w.list.ScrollTo(0)
	w.frame()
	w.router.Source().Execute(key.FocusCmd{Tag: button})
	w.frame()
	w.shortcut(key.NameReturn, 0)
	if !focused("overview") || !s.WantPlay || w.list.Position.First == 0 || s.Score.Hidden != "" {
		t.Fatal("Return should focus score", w.list.Position)
	}
	for len(s.Editor.Pattern().Tracks) > 0 {
		s.Editor.Remove(s.Editor.Pattern().Tracks[0].ID)
	}
	w.frame()
	if title, _ := s.Realignment(); title != "Overview needs a track" {
		t.Fatal(title)
	}
	w.findLabel(t, "needs a track")
	w.folded = true
	w.router.Source().Execute(key.FocusCmd{})
	w.frame()
	w.activate(t, "cycle")
	if w.folded || !focused("overview") || !strings.Contains(s.Score.Hidden, "Add a track") {
		t.Fatal("activation should focus the empty score", w.folded, focused("overview"), s.Score.Hidden)
	}
}

func TestWrappedCycleLink(t *testing.T) {
	for _, light := range []bool{false, true} {
		w := window(t, 820, 480)
		w.SetLight(light)
		w.EnableAccess(true)
		w.session.Editor.EditTrack(1, func(row *document.Track) { row.OwnBPM = 103 })
		w.frame()
		w.frame()
		link := w.accessItem(t, "link", "Show the overview")
		metro := w.accessItem(t, "checkbox", "Metronome")
		if link.Bounds.Dy() != 32 || link.Bounds.Min.X <= metro.Bounds.Max.X || link.Hint != "Show the overview" {
			t.Fatal("expected a separate two-line link", link, metro)
		}
		w.focusButton(t, "metro")
		w.shortcut(key.NameTab, 0)
		w.wantFocus(t, "cycle")
		w.shortcut(key.NameTab, 0)
		if w.nav.last.id != "master.gain" {
			t.Fatal("expected Master volume after the link", w.nav.last.id)
		}
		w.shortcut(key.NameTab, key.ModShift)
		w.wantFocus(t, "cycle")
		for _, dy := range []int{8, 24} {
			w.folded = true
			w.click(link.Bounds.Min.X+5, link.Bounds.Min.Y+dy, pointer.ButtonPrimary)
			if w.folded || w.session.Practice.Enabled {
				t.Fatal("line did not activate link independently of metronome", dy)
			}
		}
		w.click(metro.Bounds.Max.X-4, metro.Bounds.Min.Y+18, pointer.ButtonPrimary)
		if !w.session.Practice.Enabled {
			t.Fatal("metronome not clickable")
		}
	}
}

func TestPageFollowsAudibleBeat(t *testing.T) {
	w := window(t, 1200, 820)
	s := w.session
	s.Attach(new(app.Library))
	w.activate(t, "play")
	s.Player.ReportOutput(256, 512)
	s.Player.Render(make([]float32, 14*28800+128))
	w.frame()
	if s.Player.State().Position.Beat <= 14 || w.state.Position.Beat >= 14 || w.page != 0 {
		t.Fatal("advanced before audio reached the speaker", w.page, w.state.Position)
	}
	s.Player.Render(make([]float32, 512))
	w.frame()
	if w.page != 1 || !w.follow {
		t.Fatal("did not follow output")
	}
	w.activate(t, "prevPage")
	if w.follow || w.page != 0 {
		t.Fatal("manual page was lost")
	}
	w.activate(t, "follow")
	if !w.follow || w.page != 1 {
		t.Fatal("follow did not resume")
	}
	w.activate(t, "overview")
	s.Editor.EditTrack(1, func(t *document.Track) { t.Muted = true })
	s.Player.Render(make([]float32, 1024))
	w.frame()
	if !w.folded || !s.Player.State().Playing || s.Editor.Pattern().Audible(0) || len(s.Score.Meetings) != 52 {
		t.Fatal("folding or muting altered written analysis or playback")
	}
	w.activate(t, "overview")
	if w.folded || !s.Player.State().Playing || w.page != 1 {
		t.Fatal("reopening lost page or playback")
	}
}
