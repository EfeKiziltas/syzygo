package ui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/io/key"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func (w *testWindow) menu(names ...string) {
	for _, name := range names {
		w.QueueMenu(MenuAction{Version: w.Menu().Version, Name: name})
	}
	w.frame()
	w.frame()
}

func TestLastEditBeforeEscape(t *testing.T) {
	w := window(t, 1000, 736)
	w.activate(t, "1/sound")
	w.router.Source().Execute(key.FocusCmd{})
	w.frame()
	w.controls["1/own"].Click()
	w.shortcut(key.NameEscape, 0)
	if w.inspector != 0 || w.session.Editor.Pattern().Tracks[0].OwnBPM != 100 {
		t.Fatal("closing track settings lost the tempo change")
	}
}

func TestMenuHistory(t *testing.T) {
	w := window(t, 1000, 736)
	e := w.session.Editor
	w.activate(t, "2/mute")
	w.activate(t, "2/solo")
	if !w.Menu().Undo || w.Menu().Redo {
		t.Fatal(w.Menu())
	}
	w.menu("undo", "undo", "redo", "redo", "undo")
	row := e.Pattern().Tracks[1]
	if !row.Muted || row.Solo || !w.Menu().Redo {
		t.Fatal("menu delivery out of order")
	}
	w.activate(t, "tempo")
	w.router.Queue(key.EditEvent{Range: key.Range{End: 3}, Text: "147"})
	w.menu("save")
	if e.Pattern().BPM != 147 || w.dialog == nil {
		t.Fatal("final digit arrived after Save")
	}
	w.shortcut(key.NameEscape, 0)
	w.menu("undo")
	if e.Pattern().BPM == 147 {
		t.Fatal("editing history not closed")
	}
}

func TestMenuQuestion(t *testing.T) {
	w := window(t, 1000, 736)
	w.focusButton(t, "2/mute")
	w.shortcut(key.NameSpace, 0)
	prev := w.Menu().Version
	w.menu("quit")
	m := w.Menu()
	if !m.Locked || m.New || m.Undo || m.Redo || m.Playback || m.Files || m.Save || m.Text {
		t.Fatal(m)
	}
	w.menu("undo", "play", "open", "new")
	w.shortcut(key.NameEscape, 0)
	if w.nav.last.id != "2/mute" {
		t.Fatal("cancel lost keyboard focus", w.nav.last)
	}
	for _, v := range []uint64{prev, m.Version} {
		w.QueueMenu(MenuAction{Version: v, Name: "undo"})
		w.QueueMenu(MenuAction{Version: v, Name: "save"})
	}
	w.frame()
	if !w.session.Dirty() || w.session.WantPlay || w.modalOpen() {
		t.Fatal("an ignored menu item replayed")
	}
	w.menu("open", "undo", "play")
	if w.dialog == nil || w.session.WantPlay || !w.session.Dirty() {
		t.Fatal("events escaped the new dialog")
	}
	w.shortcut(key.NameEscape, 0)
	work := w.session.Editor.Pattern()
	w.session.Offer = &work
	w.frame()
	w.menu("play", "undo")
	if !w.Menu().Locked || !w.session.Dirty() || w.session.WantPlay {
		t.Fatal("commands leaked through recovery")
	}
}

func TestMenuPlaybackAndLoss(t *testing.T) {
	w := window(t, 820, 480)
	s := w.session
	s.Attach(new(app.Library))
	w.menu("play")
	var buf [248]float32
	s.Player.Render(buf[:])
	first := s.Player.State()
	if !w.Menu().Playing || !first.Playing {
		t.Fatal("no menu Play")
	}
	w.menu("play")
	s.Player.Render(buf[:])
	if w.Menu().Playing || s.Player.State().Playing {
		t.Fatal("no menu Stop")
	}
	s.Editor.Change(func(p *document.Pattern) { p.BPM = 121 })
	w.menu("play")
	s.Player.Render(buf[:])
	if got := s.Player.State(); got.Plan.BPM != 121 || got.Position.Beat != 248*121.0/(60*48000) {
		t.Fatal("failed to rewind", got)
	}
	stale := MenuAction{Name: "play", Version: w.Menu().Version}
	w.QueueMenu(stale)
	w.Output(errors.New("disconnected"))
	w.Output(nil)
	w.frame()
	w.QueueMenu(stale)
	w.frame()
	if s.WantPlay {
		t.Fatal("old Play reached replacement")
	}
}

func TestSameDisplayedCommandOnlyOnce(t *testing.T) {
	for _, other := range []string{"menu", "space", "button", "assisted"} {
		t.Run(other, func(t *testing.T) {
			w := window(t, 820, 480)
			s := w.session
			s.Attach(new(app.Library))
			w.EnableAccess(true)
			w.frame()
			var buffer [256]float32
			for _, label := range []string{"Play", "Stop"} {
				action := MenuAction{Name: "play", Version: w.Menu().Version}
				w.QueueMenu(action)
				switch other {
				case "menu":
					w.QueueMenu(action)
				case "space":
					w.router.Queue(key.Event{Name: key.NameSpace, State: key.Press}, key.Event{Name: key.NameSpace, State: key.Release})
				case "button":
					w.controls["play"].Click()
				case "assisted":
					w.QueueAccess(AccessAction{ID: w.accessItem(t, "button", label).ID, Action: "press"})
				}
				w.frame()
				if label == "Play" {
					w.accessItem(t, "button", "Stop")
				} else {
					w.accessItem(t, "button", "Play")
				}
				for range 2 {
					w.frame()
				}
				if got := s.Player.Requested(); got != (label == "Play") {
					t.Fatal("duplicate press reversed", label, got)
				}
				s.Player.Render(buffer[:])
				w.frame()
				w.QueueMenu(action)
				w.frame()
				if got := s.Player.Requested(); got != (label == "Play") {
					t.Fatal("late press reversed", label, got)
				}
			}
		})
	}
}

func TestMenuInstrumentCapacity(t *testing.T) {
	w := window(t, 820, 480)
	e := w.session.Editor
	add := func(slot int) {
		w.QueueMenu(MenuAction{Name: "new", Family: instrument.HiHat, Slot: slot, Version: w.Menu().Version})
		w.frame()
		w.frame()
	}
	add(222)
	if len(e.Pattern().Tracks) != 4 {
		t.Fatal("accepted out-of-date slot")
	}
	add(9)
	row := e.Pattern().Tracks[4]
	if row.Made == nil || row.Sound.Stroke != "hat_pedal" || row.Sound.Slot != 0 || !w.row(row.ID).making || w.list.Position.First < 4 {
		t.Fatal("new maker did not reveal the selected sound", w.list.Position)
	}
	for e.Add(w.session.Kit) {
	}
	add(3)
	if w.Menu().New || len(e.Pattern().Tracks) != 16 || e.Add(w.session.Kit) {
		t.Fatal("capacity")
	}
	e.Remove(row.ID)
	if !w.Menu().New {
		t.Fatal("menu remained disabled")
	}
	for len(e.Pattern().Tracks) > 0 {
		e.Remove(e.Pattern().Tracks[0].ID)
	}
	w.frame()
	w.frame()
	if w.controls["add"] == nil || !w.Menu().New {
		t.Fatal("empty editor cannot add")
	}
	add(10)
	if len(e.Pattern().Tracks) != 1 || e.Pattern().Tracks[0].Sound.Stroke != "hat_splash" {
		t.Fatal("could not restart in an empty editor")
	}
}

func TestPanelPathsAndStaleAnswers(t *testing.T) {
	w := window(t, 1000, 736)
	w.NativePanels(true)
	w.menu("save")
	first, ok := w.TakePanel()
	if !ok || first.Open || first.Filename != "pattern.json" {
		t.Fatal(first)
	}
	if _, ok := w.TakePanel(); ok {
		t.Fatal("sheet opened twice")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "My groove.json")
	w.AnswerPanel(first.ID, file, nil)
	w.finishFile(t)
	if w.session.Path != file {
		t.Fatal("new pattern not named")
	}
	w.activate(t, "2/mute")
	w.menu("save")
	if _, ok := w.TakePanel(); ok {
		t.Fatal("Save asked again for the name")
	}
	w.finishFile(t)
	saved, err := storage.Load(file, w.session.Kit)
	if err != nil || !saved.Tracks[1].Muted {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, ext string
		open      bool
	}{{"open", "json", true}, {"saveAs", "json", false}, {"wav", "wav", false}, {"midi", "mid", false}, {"svg", "svg", false}} {
		w.menu(tc.name)
		sheet, ok := w.TakePanel()
		if !ok || sheet.Open != tc.open || sheet.Folder != dir || sheet.Extension != tc.ext || !tc.open && sheet.Filename != "My groove."+tc.ext {
			t.Fatal(tc, sheet)
		}
		w.AnswerPanel(first.ID, "", nil)
		if w.dialog == nil {
			t.Fatal("late cancellation affected a new panel")
		}
		w.AnswerPanel(sheet.ID, "", nil)
		w.frame()
		if w.modalOpen() || w.busy {
			t.Fatal("Cancel")
		}
	}
	w.activate(t, "export")
	if _, ok := w.TakePanel(); ok {
		t.Fatal("Export skipped format choice")
	}
	w.activate(t, "file.SVG")
	req, ok := w.TakePanel()
	if !ok || req.Extension != "svg" {
		t.Fatal(req)
	}
	svg := filepath.Join(dir, req.Filename)
	if err := os.WriteFile(svg, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	confirmed, err := storage.Replacement(svg)
	if err != nil || confirmed == nil {
		t.Fatal("expected replacement", err)
	}
	w.AnswerPanel(req.ID, svg, confirmed)
	w.finishFile(t)
	if b, err := os.ReadFile(svg); err != nil || len(b) < 200 {
		t.Fatal("explicit replacement", err)
	}
	w.activate(t, "1/mute")
	w.menu("open")
	req, _ = w.TakePanel()
	w.AnswerPanel(req.ID, file, nil)
	w.frame()
	if w.dialog == nil || w.busy || !w.session.Dirty() || w.Menu().Undo {
		t.Fatal("opening discarded changes or enabled commands")
	}
	w.activate(t, "file.cancel")
	if !w.session.Dirty() {
		t.Fatal("cancelled Open lost edits")
	}
}

func TestPanelRecordingAndReopen(t *testing.T) {
	dir := t.TempDir()
	pattern, wav := filepath.Join(dir, "Beat 7.json"), filepath.Join(dir, "Ride – take 2.wav")
	writeRecording(t, wav)
	w := window(t, 1000, 736)
	w.NativePanels(true)
	w.EnableAccess(true)
	s := w.session
	s.Attach(new(app.Library))
	w.menu("saveAs")
	save, ok := w.TakePanel()
	if !ok {
		t.Fatal("no save sheet")
	}
	w.AnswerPanel(save.ID, pattern, nil)
	w.finishFile(t)
	before := s.Editor.Pattern()
	press := func(name string) {
		t.Helper()
		w.assisted(w.accessItem(t, "button", name).ID, "press", "")
	}
	press("Track 1 settings")
	press("Track 1 load WAV")
	record, ok := w.TakePanel()
	if !ok || !record.Open || record.Title != "Load WAV" || record.Extension != "wav" || record.Folder != dir || record.Filename != "" {
		t.Fatal("recording sheet", record)
	}
	w.AnswerPanel(record.ID, wav, nil)
	w.frame()
	w.finishSamples(t)
	if row := s.Editor.Pattern().Tracks[0]; row.File != wav || row.Sound != before.Tracks[0].Sound || w.alerts.text("Samples") != "" {
		t.Fatal("no recording or wrong technique", row, w.alerts)
	}
	press("Close track settings")
	for _, action := range []string{"Cancel", "Discard and open"} {
		w.menu("open")
		open, ok := w.TakePanel()
		if !ok || !open.Open || open.Extension != "json" || open.Folder != dir {
			t.Fatal("open sheet", open)
		}
		w.AnswerPanel(open.ID, pattern, nil)
		w.frame()
		if path := w.accessItem(t, "editor", "File path"); path.Value != pattern || !w.Menu().Locked || !s.Dirty() || s.Editor.Pattern().Tracks[0].File != wav {
			t.Fatal("no explicit decision", path)
		}
		w.accessItem(t, "text", "Opening a pattern discards")
		w.accessItem(t, "button", "Save before opening")
		press(action)
		w.finishFile(t)
	}
	if s.Dirty() || !s.Editor.Pattern().Equal(before) || w.inspector != 0 {
		t.Fatal("failed to restore the saved pattern")
	}
}

func TestDestinationAppearsAfterPanel(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.NativePanels(true)
	w.menu("midi")
	req, ok := w.TakePanel()
	if !ok || req.Extension != "mid" {
		t.Fatal("MIDI sheet", req)
	}
	path := filepath.Join(t.TempDir(), req.Filename)
	occupied := []byte("another writer")
	if err := os.WriteFile(path, occupied, 0600); err != nil {
		t.Fatal(err)
	}
	w.AnswerPanel(req.ID, path, nil)
	w.finishFile(t)
	w.frame()
	w.accessItem(t, "text", "Name taken.")
	if contents, err := os.ReadFile(path); err != nil || string(contents) != string(occupied) || !w.Menu().Locked {
		t.Fatal("replacement before confirmation", err)
	}
	w.assisted(w.accessItem(t, "button", "Replace").ID, "press", "")
	w.finishFile(t)
	if b, err := os.ReadFile(path); err != nil || len(b) < 4 || string(b[:4]) != "MThd" || !w.Menu().Files || w.session.Dirty() {
		t.Fatal("failed to replace the MIDI", err)
	}
}

func TestCancelRenamedReplacementNotice(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.NativePanels(true)
	w.menu("midi")
	req, ok := w.TakePanel()
	if !ok {
		t.Fatal("no MIDI sheet")
	}
	dir := t.TempDir()
	path, renamed := filepath.Join(dir, "Trial.mid"), filepath.Join(dir, "Étoile.mid")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	w.AnswerPanel(req.ID, path, nil)
	w.finishFile(t)
	w.accessItem(t, "button", "Replace")
	w.assisted(w.accessItem(t, "editor", "File path").ID, "set", renamed)
	w.accessItem(t, "button", "Export")
	w.shortcut(key.NameEscape, 0)
	if w.dialog != nil || w.busy || w.alerts.text("Export") != "" {
		t.Fatal("cancelling a replacement left an export error", w.alerts)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatal("original changed", err)
	}
	if _, err := os.Stat(renamed); !os.IsNotExist(err) {
		t.Fatal("cancelled export wrote the new file", err)
	}
}

func TestFileChangesDuringReplaceQuestion(t *testing.T) {
	w := window(t, 1000, 736)
	w.EnableAccess(true)
	w.NativePanels(true)
	w.menu("midi")
	req, ok := w.TakePanel()
	if !ok {
		t.Fatal("no MIDI sheet")
	}
	path := filepath.Join(t.TempDir(), req.Filename)
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("earlier work")
	w.AnswerPanel(req.ID, path, nil)
	w.finishFile(t)
	w.frame()
	earlier := w.accessItem(t, "button", "Replace")
	const next = "another writer changed the file"
	write(next)
	w.assisted(earlier.ID, "press", "")
	w.finishFile(t)
	w.frame()
	w.accessItem(t, "text", "the destination has changed")
	if w.alerts.text("Export") == "" {
		t.Fatal("missing failure for a changed destination")
	}
	w.assisted(w.accessItem(t, "button", "Export").ID, "press", "")
	w.finishFile(t)
	w.frame()
	fresh := w.accessItem(t, "button", "Replace")
	w.assisted(earlier.ID, "press", "")
	if content, err := os.ReadFile(path); err != nil || string(content) != next || w.busy || fresh.ID == earlier.ID {
		t.Fatal("previous confirmation affected the new file", err)
	}
	w.assisted(fresh.ID, "press", "")
	w.finishFile(t)
	if content, err := os.ReadFile(path); err != nil || len(content) < 4 || string(content[:4]) != "MThd" {
		t.Fatal("fresh confirmation failed", err)
	}
}
