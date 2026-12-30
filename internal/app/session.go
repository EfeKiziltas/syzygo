package app

import (
	"path/filepath"
	"slices"
	"time"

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
	alignment             alignmentText
	retryPlay             time.Time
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
	s.samples.request = max(s.samples.request, reopen)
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

// Stop bypasses preparation, including any outstanding Play retry.
func (s *Session) Stop() {
	s.WantPlay = false
	s.Player.Stop()
	s.retryPlay = time.Time{}
	s.previews = previews{}
	s.samples.playing = false
}

func (s *Session) Flush() { s.FlushAt(time.Now()) }

// FlushAt returns the next transport retry, or zero when none is due.
// Only preparation can hold up Play. Publication to the player accepts
// the whole mix in one operation, even when no buffer has run yet.
func (s *Session) FlushAt(now time.Time) time.Time {
	requested := s.Player.Requested()
	if !s.WantPlay && (requested || s.samples.playing) {
		s.Stop()
	}
	s.RefreshScore()
	if now.Before(s.retryPlay) || s.library == nil && s.samples.wake == nil {
		return s.retryPlay
	}
	p := s.Editor.Pattern()
	ready, loaded := s.samples.prepare(p, s.WantPlay, s.library)
	if !ready || s.library == nil {
		if s.WantPlay && !requested {
			// Retry on the next frame, then at most every 50 ms.
			// A later edit will be read afresh when the retry falls due.
			if s.retryPlay.IsZero() {
				s.Player.Stop()
				s.retryPlay = now
			} else {
				s.retryPlay = now.Add(50 * time.Millisecond)
			}
			s.previews = previews{}
		} else {
			s.cancelObsolete(p)
		}
		return s.retryPlay
	}
	previous := s.plan
	if previous == nil || loaded || p.BPM != s.sent.BPM || p.Master != s.sent.Master || s.prepared != s.Practice || !slices.Equal(p.Tracks, s.sent.Tracks) {
		s.plan = s.library.update(previous, s.sent, p, s.Practice, s.samples.batch)
		s.sent = p
		s.prepared = s.Practice
	}
	if s.WantPlay && !requested {
		s.afterPlay = false
		s.retryPlay = time.Time{}
		s.previews = previews{}
		s.Player.Play(s.plan)
		return time.Time{}
	}
	if previous != s.plan {
		s.Player.Update(s.plan)
	}
	s.audition(p)
	return time.Time{}
}

// Connect leaves any old player stopped. In-flight file reads and
// synthesised sounds at another rate cannot reach the replacement output.
func (s *Session) Connect(output *player.Player) {
	s.Stop()
	s.Player = output
	s.Attach(NewLibrary(output.Rate()))
}
