package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func newSession(t *testing.T) *Session {
	t.Helper()
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(kit)
}
func setTempo(s *Session, bpm int) {
	s.Editor.Change(func(p *document.Pattern) { p.BPM = bpm })
}
func TestRecoveryDeadline(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t)
	var issue error
	h := loadLocal(dir, s, func(_ string, e error) { issue = e })
	defer h.recovery.Close()
	now := time.Unix(1, 0)
	path := filepath.Join(dir, "recovery.json")
	s.Editor.EditTrack(1, func(t *document.Track) { t.Type("X?") })
	h.update(s.checkpoint(), now)
	if !h.next().IsZero() {
		t.Fatal("draft alone scheduled a copy")
	}
	for i := range 5 {
		setTempo(s, 110+i)
		at := now.Add(time.Duration(i) * time.Second)
		h.update(s.checkpoint(), at)
		h.advance(at, false)
		if !h.next().Equal(now.Add(5 * time.Second)) {
			t.Fatal("deadline postponed", i, h.next())
		}
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("early copy", err)
		}
	}
	h.advance(now.Add(5*time.Second), false)
	p, err := storage.Load(path, s.Kit)
	if err != nil || p.BPM != 114 || p.Tracks[0].Error != "" || issue != nil || !h.next().IsZero() {
		t.Fatal(p, err, issue)
	}
	for s.Editor.Undo() {
	}
	h.update(s.checkpoint(), now.Add(6*time.Second))
	h.advance(now.Add(6*time.Second), false)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("obsolete copy", err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	setTempo(s, 180)
	h.update(s.checkpoint(), now.Add(7*time.Second))
	h.advance(now.Add(12*time.Second), false)
	if issue == nil || h.next() != now.Add(72*time.Second) {
		t.Fatal("missing failure and retry", issue, h.next())
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	setTempo(s, 141)
	h.update(s.checkpoint(), now.Add(40*time.Second))
	h.advance(now.Add(71*time.Second), false)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("retried too soon")
	}
	h.advance(now.Add(72*time.Second), false)
	if p, err := storage.Load(path, s.Kit); err != nil || p.BPM != 141 || issue != nil {
		t.Fatal("failed to retry", p, issue, err)
	}
	s.Saved(s.Editor.Pattern(), filepath.Join(dir, "song.json"))
	h.update(s.checkpoint(), now.Add(73*time.Second))
	h.advance(now.Add(73*time.Second), false)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("save left stale copy")
	}
}

func TestRestartAndDraft(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.json")
	s := newSession(t)
	h := StartHome(dir, s, func() {})
	if _, err := WriteFile(path, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	s.Saved(s.Editor.Pattern(), path)
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
	other := s.Editor.Pattern()
	other.BPM = 151
	job := FileJob{Path: path, Pattern: other, Kit: s.Kit, Replace: allowReplace(t, path)}
	if _, err := job.Run(); err != nil {
		t.Fatal(err)
	}
	s = newSession(t)
	h = StartHome(dir, s, func() {})
	if s.Path != path || s.Editor.Pattern().BPM != 151 || s.Dirty() || s.Editor.CanUndo() || s.Editor.CanRedo() || s.WantPlay {
		t.Fatal("file not resumed from disk")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
	s = newSession(t)
	h = StartHome(dir, s, func() {})
	if s.Path != "" || s.Title() != "Untitled" || s.Editor.Pattern().BPM != 151 || h.Changes()["Session"] == "" {
		t.Fatal("missing-file fallback")
	}
	setTempo(s, 84)
	s.Editor.EditTrack(3, func(t *document.Track) { t.Type("gX?") })
	h.Update(s)
	if err := h.Discard(s); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
	s = newSession(t)
	h = StartHome(dir, s, func() {})
	if s.Path != "" || s.Offer != nil || s.AskOnQuit() || !s.Dirty() || s.Editor.CanUndo() || s.Editor.Pattern().BPM != 84 || s.Editor.Pattern().Tracks[2].Draft != "gX?" {
		t.Fatal("draft restart", s.Title())
	}
	s.Editor.EditTrack(3, func(t *document.Track) { t.Type("?") })
	if !s.AskOnQuit() || s.checkpoint().needCopy {
		t.Fatal("draft-only edit")
	}
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
}

func TestCrashAndDecision(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t)
	h := StartHome(dir, s, func() {})
	setTempo(s, 135)
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
	s = newSession(t)
	h = StartHome(dir, s, func() {})
	setTempo(s, 100)
	h.Update(s)
	if err := h.Close(s, false); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		s = newSession(t)
		h = StartHome(dir, s, func() {})
		if s.Offer == nil || s.Offer.BPM != 100 || s.Editor.Pattern().BPM != 135 {
			t.Fatal("lost offer or previous session", i)
		}
		switch i {
		case 0: // Closing an unanswered question leaves both files alone.
		case 1:
			s.AnswerRecovery(true)
			if !s.Dirty() || !s.AskOnQuit() || s.Path != "" || s.WantPlay || s.Editor.CanUndo() {
				t.Fatal("crash copy treated as a saved file")
			}
			h.Update(s)
		case 2:
			s.AnswerRecovery(false)
			h.Update(s)
		}
		if err := h.Close(s, i != 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "recovery.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("offer left behind")
	}
}

func TestPracticeSettles(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t)
	events := map[string]error{}
	h := loadLocal(dir, s, func(topic string, e error) { events[topic] = e })
	now := time.Unix(2, 0)
	s.Practice.Enabled = true
	s.Practice.Sound = 2
	h.update(s.checkpoint(), now)
	s.Practice.Volume = 31
	h.update(s.checkpoint(), now.Add(400*time.Millisecond))
	h.advance(now.Add(500*time.Millisecond), false)
	if _, err := os.Stat(h.settings); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("did not debounce")
	}
	h.advance(now.Add(time.Second), false)
	if p, err := storage.ReadSettings(h.settings); err != nil || p != s.Practice || !h.next().IsZero() || s.Dirty() || s.Editor.CanUndo() {
		t.Fatal(p, err)
	}
	second := newSession(t)
	h2 := loadLocal(dir, second, func(topic string, e error) { events[topic] = e })
	if h2.recovery.Owner() || !errors.Is(events["Recovery"], storage.ErrOtherWindow) || second.Practice != s.Practice {
		t.Fatal("lock or preferences")
	}
	second.Practice.Volume = 9
	h2.update(second.checkpoint(), now)
	h2.advance(now, true)
	h.advance(now, true)
	if p, err := storage.ReadSettings(h.settings); err != nil || p.Volume != 9 || s.Practice.Volume != 31 {
		t.Fatal("unchanged first window overwrote a newer setting", p, err)
	}
	h.recovery.Close()
	if err := os.WriteFile(h.settings, []byte(`{"version":8}`), 0600); err != nil {
		t.Fatal(err)
	}
	h = loadLocal(dir, s, func(topic string, e error) { events[topic] = e })
	defer h.recovery.Close()
	s.Practice.Volume = 0
	h.update(s.checkpoint(), now)
	h.advance(now, true)
	b, _ := os.ReadFile(h.settings)
	if h.settingsEnabled || events["Settings"] == nil || !strings.Contains(string(b), `"version":8`) {
		t.Fatal("overwrote incompatible settings")
	}
}

func TestPracticeWriteRetry(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t)
	var errorsSeen int
	h := loadLocal(dir, s, func(topic string, err error) {
		if topic == "Settings" && err != nil {
			errorsSeen++
		}
	})
	defer h.recovery.Close()
	now := time.Unix(1, 0)
	for _, final := range []bool{false, true} {
		if err := os.Mkdir(h.settings, 0700); err != nil {
			t.Fatal(err)
		}
		before := errorsSeen
		s.Practice.Volume = 22
		h.update(s.checkpoint(), now)
		h.advance(now.Add(time.Second), false)
		h.advance(now.Add(time.Hour), false)
		if errorsSeen != before+1 || !h.next().IsZero() {
			t.Fatal("expected one warning, no polling", errorsSeen)
		}
		if err := os.Remove(h.settings); err != nil {
			t.Fatal(err)
		}
		if !final {
			s.Practice.Volume = 30
			h.update(s.checkpoint(), now)
		}
		h.advance(now.Add(time.Second), final)
		if got, err := storage.ReadSettings(h.settings); err != nil || got != s.Practice {
			t.Fatal("retry", got, err)
		}
		if err := os.Remove(h.settings); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExplicitRecoveryOpen(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t)
	path := filepath.Join(dir, "recovery.json")
	if _, err := WriteFile(path, s.Editor.Pattern(), s.Kit); err != nil {
		t.Fatal(err)
	}
	s.Open(s.Editor.Pattern(), path)
	h := StartHome(dir, s, func() {})
	if s.Path != "" || s.Offer != nil || !s.AskOnQuit() || !s.Dirty() {
		t.Fatal("explicit recovery file was treated as saved")
	}
	if err := h.Close(s, false); err != nil {
		t.Fatal(err)
	}
	s = newSession(t)
	h = StartHome(dir, s, func() {})
	if s.Offer == nil {
		t.Fatal("lost offer identical to starter")
	}
	s.AnswerRecovery(true)
	if !s.AskOnQuit() || !s.Dirty() {
		t.Fatal("lost edit mark")
	}
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
}

func TestReviewQuitRechecksStorage(t *testing.T) {
	dir := t.TempDir()
	s := newSession(t)
	h := StartHome(dir, s, func() {})
	defer h.Close(s, false)
	setTempo(s, 67)
	h.Protect(s)
	session := filepath.Join(dir, "last-session.json")
	recovery := filepath.Join(dir, "recovery.json")
	if err := os.Mkdir(session, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(recovery, 0400); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		for _, action := range []func(*Session) error{h.ReviewQuit, h.Discard} {
			err := action(s)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("want %q got %v", want, err)
			}
		}
	}
	check("playable changes can be recovered")
	s.Editor.EditTrack(1, func(t *document.Track) { t.Type("?") })
	check("Unfinished text will be lost")
	setTempo(s, 68)
	check("Unsaved playable changes and unfinished text will be lost")
	p, err := storage.Load(recovery, s.Kit)
	if err != nil || p.BPM != 67 {
		t.Fatal("lost original", err)
	}
	if err := os.Remove(session); err != nil {
		t.Fatal(err)
	}
	if err := h.ReviewQuit(s); err != nil {
		t.Fatal("storage now available", err)
	}
	if _, err := os.Stat(session); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a question wrote the session")
	}
	if err := os.Chmod(recovery, 0600); err != nil {
		t.Fatal(err)
	}
	if err := h.Discard(s); err != nil {
		t.Fatal(err)
	}
	snap, err := storage.ReadSession(session, s.Kit)
	if err != nil || snap.Pattern.BPM != 68 || snap.Pattern.Tracks[0].Draft != "?" {
		t.Fatal("lost draft after storage returned", err)
	}
}

func TestRecoveryWhileWindowIdle(t *testing.T) {
	if testing.Short() {
		t.Skip("real five-second timer")
	}
	dir := t.TempDir()
	s := newSession(t)
	wake := make(chan struct{}, 1)
	h := StartHome(dir, s, func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	setTempo(s, 123)
	h.Update(s)
	path := filepath.Join(dir, "recovery.json")
	// No further calls from a UI frame. The worker must wake independently.
	select {
	case <-wake:
	case <-time.After(12 * time.Second):
		t.Fatal("no recovery while idle")
	}
	if p, err := storage.Load(path, s.Kit); err != nil || p.BPM != 123 {
		t.Fatal("idle copy", err)
	}
	setTempo(s, 130)
	if err := h.Close(s, false); err != nil {
		t.Fatal(err)
	}
	if p, err := storage.Load(path, s.Kit); err != nil || p.BPM != 130 {
		t.Fatal("system quit copy", err)
	}
}
