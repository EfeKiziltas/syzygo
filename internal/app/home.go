package app

import (
	"sync"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// Home serialises local writes independently of the window, audio and
// export workers. Only explicit Discard and shutdown wait for a result.
type Home struct {
	work       chan checkpoint
	commands   chan localCommand
	last       checkpoint
	invalidate func()
	mu         sync.Mutex
	changes    map[string]string
}

type localAction uint8

const (
	reviewQuit localAction = iota
	discardDraft
	forceCopy
	stopHome
)

type localCommand struct {
	state    checkpoint
	action   localAction
	approved bool
	result   chan error
}

func StartHome(dir string, s *Session, invalidate func()) *Home {
	h := &Home{work: make(chan checkpoint, 1), commands: make(chan localCommand), invalidate: invalidate}
	writer := loadLocal(dir, s, h.report)
	go h.run(writer)
	h.Update(s)
	return h
}

func (h *Home) report(topic string, err error) {
	text := ""
	if err != nil {
		text = storage.Display(err.Error())
	}
	h.mu.Lock()
	if h.changes == nil {
		h.changes = make(map[string]string)
	}
	h.changes[topic] = text
	h.mu.Unlock()
	h.invalidate()
}

// Changes transfers independent status messages to the window. An empty
// value clears only the problem that was resolved.
func (h *Home) Changes() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	changes := h.changes
	h.changes = nil
	return changes
}

// Update has one producer. Retain the newest immutable state even while
// a slow disk has the worker occupied.
func (h *Home) Update(s *Session) {
	c := s.checkpoint()
	old := h.last
	if old.path == c.path && old.choice == c.choice && old.needCopy == c.needCopy && old.waiting == c.waiting && old.pattern.Equal(c.pattern) {
		return
	}
	h.last = c
	select {
	case <-h.work:
	default:
	}
	h.work <- c
}

func (h *Home) command(cmd localCommand) error {
	cmd.result = make(chan error, 1)
	h.commands <- cmd
	return <-cmd.result
}

// ReviewQuit is advisory. A cancelled question never writes the session.
func (h *Home) ReviewQuit(s *Session) error {
	return h.command(localCommand{state: s.checkpoint(), action: reviewQuit})
}

// Protect runs before a native dialog can block the window loop.
func (h *Home) Protect(s *Session) {
	_ = h.command(localCommand{state: s.checkpoint(), action: forceCopy})
}

func (h *Home) Discard(s *Session) error {
	return h.command(localCommand{state: s.checkpoint(), action: discardDraft})
}

func (h *Home) Close(s *Session, approved bool) error {
	return h.command(localCommand{state: s.checkpoint(), action: stopHome, approved: approved})
}

func (h *Home) run(w *localWriter) {
	var timer *time.Timer
	for {
		var due <-chan time.Time
		if next := w.next(); !next.IsZero() {
			if timer == nil {
				timer = time.NewTimer(time.Until(next))
			} else {
				timer.Reset(time.Until(next))
			}
			due = timer.C
		}
		select {
		case c := <-h.work:
			now := time.Now()
			w.update(c, now)
			w.advance(now, false)
		case <-due:
			w.advance(time.Now(), false)
		case cmd := <-h.commands:
			// A final state supersedes an earlier buffered edit.
			select {
			case <-h.work:
			default:
			}
			now := time.Now()
			w.update(cmd.state, now)
			switch cmd.action {
			case reviewQuit:
				cmd.result <- w.review(cmd.state)
			case discardDraft:
				cmd.result <- w.discard(cmd.state)
			case forceCopy:
				w.advance(now, true)
				cmd.result <- nil
			case stopHome:
				if timer != nil {
					timer.Stop()
				}
				var err error
				if cmd.approved && w.recovery.Owner() && !cmd.state.waiting {
					err = w.remember(cmd.state)
					if err == nil {
						w.wanted.needCopy = false
					}
				}
				w.advance(now, true)
				if release := w.recovery.Close(); err == nil {
					err = release
				}
				cmd.result <- err
				return
			}
		}
	}
}
