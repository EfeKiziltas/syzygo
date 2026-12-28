package app

import (
	"path/filepath"

	"github.com/EfeKiziltas/syzygo/internal/analysis"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Session lives on the window goroutine. Controls request playback, then
// Flush submits the complete pattern once all edits for a frame have landed.
type Session struct {
	Kit      instrument.Kit
	Editor   *document.Editor
	Practice Practice
	Score    analysis.Score
	Player   *player.Player
	WantPlay bool
	Path     string
	Conflict int
	Advice   analysis.Advice
	LocalDir string
	Offer    *document.Pattern

	saved, analysed, sent document.Pattern
	prepared              Practice
	library               *Library
	plan                  *audio.Plan
	samples               sampleLoader
	previews              previews
	detached, resumed     bool
	afterPlay             bool
}

func New(kit instrument.Kit) *Session {
	s := &Session{Kit: kit, Player: new(player.Player), Practice: DefaultPractice()}
	s.Open(document.Starter(kit), "")
	return s
}

func (s *Session) Open(pattern document.Pattern, path string) {
	s.Stop()
	s.Editor = document.New(pattern)
	s.saved = pattern
	s.detached, s.resumed = false, false
	s.afterPlay = false
	s.Path = path
	s.samples.request = reopen
	s.Conflict = 0
	s.analysed = document.Pattern{}
	s.Flush()
}

func (s *Session) Title() string {
	if s.Path == "" {
		if s.detached {
			return "Untitled"
		}
		return "Starter groove"
	}
	return storage.Display(storage.Stem(s.Path))
}

func (s *Session) WindowTitle() string {
	name := "Untitled"
	if s.Path != "" {
		name = storage.Display(filepath.Base(s.Path))
	}
	if s.Dirty() {
		name += " •"
	}
	return name + " — Syzygo"
}

func (s *Session) SavePoint() document.Pattern { return s.saved }

func (s *Session) Dirty() bool { return s.detached || !s.Editor.Pattern().Equal(s.saved) }

// An unchanged draft restored after an explicit Discard has already been
// acknowledged. A crash copy always requires a fresh decision.
func (s *Session) AskOnQuit() bool {
	return s.Dirty() && !(s.resumed && s.Editor.Pattern().Equal(s.saved))
}

func (s *Session) Restore(pattern document.Pattern, resumed bool) {
	s.Open(pattern, "")
	s.detached, s.resumed = true, resumed
}

func (s *Session) AnswerRecovery(restore bool) {
	if s.Offer == nil {
		return
	}
	if restore {
		s.Restore(*s.Offer, false)
	}
	s.Offer = nil
}

// Saved records the playable snapshot actually written, even if the user
// continued editing while the file was being encoded.
func (s *Session) Saved(p document.Pattern, path string) {
	s.detached, s.resumed = false, false
	s.saved = p.Clone()
	for i := range s.saved.Tracks {
		t := &s.saved.Tracks[i]
		t.SetCell(t.Cell)
	}
	s.Path = path
}

func (s *Session) SelectConflict(i int) {
	n := len(s.Score.Conflicts)
	if n == 0 {
		s.Advice = analysis.Advice{}
		s.Conflict = 0
		return
	}
	selected := (i%n + n) % n
	if selected == s.Conflict && s.Advice.Reason != "" {
		return
	}
	s.Conflict = selected
	s.Advice = s.Score.Advice(s.Editor.Pattern(), s.Kit, s.Conflict)
}

func (s *Session) Attach(lib *Library) {
	s.library = lib
	s.samples.last = document.Pattern{}
	s.plan = nil
}

func (s *Session) RefreshScore() {
	p := s.Editor.Pattern()
	if !analysis.SameScore(p, s.analysed) {
		s.checkAlignment(s.analysed, p)
		s.Score = analysis.Build(p)
		s.analysed = p
		s.Advice = analysis.Advice{}
		s.SelectConflict(min(s.Conflict, len(s.Score.Conflicts)-1))
	}
}

func (s *Session) Flush() {
	p := s.Editor.Pattern()
	s.RefreshScore()
	requested := s.Player.State().Requested
	if !s.WantPlay && (requested || s.samples.playing) {
		s.Stop()
	}
	if s.library == nil && s.samples.wake == nil {
		return
	}
	ready, loaded := s.samples.prepare(p, s.WantPlay, s.library)
	if !ready || s.library == nil {
		if s.WantPlay && !requested {
			s.Player.Stop()
			s.previews = previews{}
		} else {
			s.cancelObsolete(p)
		}
		return
	}
	if loaded {
		s.plan = nil
	}
	update := s.plan == nil || !p.Equal(s.sent) || s.prepared != s.Practice
	if update {
		s.plan = s.library.plan(p, s.Practice, s.samples.batch)
		s.sent = p
		s.prepared = s.Practice
	}
	if s.WantPlay && !requested {
		s.afterPlay = false
		s.previews = previews{}
		s.Player.Play(s.plan)
		return
	}
	if update {
		s.Player.Update(s.plan)
	}
	s.audition(p)
}

// Warm prepares the small fixed catalogue before it is handed to the UI.
// Every subsequent tab, pad and mixer edit only references these samples.
func (l *Library) Warm(k instrument.Kit) {
	l.fixed = make(map[instrument.Design]bool)
	for _, f := range instrument.Families {
		for _, p := range k[f] {
			l.sound(p)
			l.fixed[p.Design] = true
		}
	}
}
