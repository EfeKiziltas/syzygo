package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

// localWriter owns the settings and recovery clocks on the file worker.
// A new edit replaces the snapshot, never the first outstanding deadline.
type localWriter struct {
	kit                 instrument.Kit
	recovery            *storage.Recovery
	settings, session   string
	settingsEnabled     bool
	saved, choice       Practice
	settingDue, copyDue time.Time
	held                *document.Pattern
	wanted              checkpoint
	report              func(topic string, err error)
}

type checkpoint struct {
	pattern           document.Pattern
	path              string
	choice            Practice
	needCopy, waiting bool
}

func (s *Session) checkpoint() checkpoint {
	p := s.Editor.Pattern()
	path := s.Path
	if s.Dirty() {
		path = ""
	}
	need := s.detached && !s.resumed || !p.SameNotes(s.saved)
	return checkpoint{pattern: p, path: path, choice: s.Practice, needCopy: need, waiting: s.Offer != nil}
}

func loadLocal(dir string, s *Session, report func(string, error)) *localWriter {
	h := &localWriter{kit: s.Kit, report: report, settings: filepath.Join(dir, "settings.json"), session: filepath.Join(dir, "last-session.json")}
	s.LocalDir = dir
	p, err := storage.ReadSettings(h.settings)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		s.Practice = p
		h.settingsEnabled = true
	} else {
		report("Settings", fmt.Errorf("keeping the original settings file. %w", err))
	}
	h.saved, h.choice = s.Practice, s.Practice
	h.recovery, h.held, err = storage.ClaimRecovery(dir, s.Kit)
	if err != nil {
		report("Recovery", err)
	}
	s.Offer = h.held
	if s.Path != "" {
		if storage.Reserved(dir, s.Path) {
			s.Restore(s.Editor.Pattern(), false)
			if h.held != nil && h.held.SameNotes(s.Editor.Pattern()) {
				// An explicit Open already accepted this copy.
				s.Offer = nil
			}
		}
	} else if h.recovery.Owner() {
		snap, err := storage.ReadSession(h.session, h.kit)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil:
			report("Session", fmt.Errorf("cannot resume the last session. %w", err))
		case snap.Path != "" && !storage.Reserved(dir, snap.Path):
			latest, err := storage.Load(snap.Path, h.kit)
			if err == nil {
				s.Open(latest, snap.Path)
			} else {
				s.Restore(snap.Pattern, true)
				report("Session", fmt.Errorf("opened the last snapshot as Untitled. %w", err))
			}
		case snap.Pattern.Equal(document.Starter(s.Kit)):
			s.Open(snap.Pattern, "")
		default:
			s.Restore(snap.Pattern, true)
		}
	}
	return h
}

func (h *localWriter) update(c checkpoint, now time.Time) {
	wasNeeded := h.wanted.needCopy
	h.wanted = c
	if c.choice != h.choice {
		h.choice = c.choice
		h.settingDue = time.Time{}
		if h.settingsEnabled && c.choice != h.saved {
			h.settingDue = now.Add(450 * time.Millisecond)
		}
	}
	if c.waiting || !h.recovery.Available() {
		h.copyDue = time.Time{}
		return
	}
	behind := c.needCopy && (h.held == nil || !h.held.SameNotes(c.pattern))
	switch {
	case !c.needCopy && h.held != nil:
		if h.copyDue.IsZero() || wasNeeded {
			h.copyDue = now
		}
	case !behind:
		h.copyDue = time.Time{}
	case h.copyDue.IsZero():
		h.copyDue = now.Add(5 * time.Second)
	}
}

func (h *localWriter) next() time.Time {
	if h.copyDue.IsZero() || !h.settingDue.IsZero() && h.settingDue.Before(h.copyDue) {
		return h.settingDue
	}
	return h.copyDue
}

func (h *localWriter) keep(wanted *document.Pattern) error {
	err := h.recovery.Keep(wanted)
	if err == nil {
		h.held = wanted
	}
	return err
}

func (h *localWriter) advance(now time.Time, force bool) {
	if h.settingsEnabled && (force && h.saved != h.choice || !h.settingDue.IsZero() && !h.settingDue.After(now)) {
		err := storage.SaveSettings(h.settings, h.choice)
		h.settingDue = time.Time{}
		if err == nil {
			h.saved = h.choice
		}
		h.report("Settings", err)
	}
	if h.wanted.waiting || !h.recovery.Available() {
		return
	}
	if !force && (h.copyDue.IsZero() || h.copyDue.After(now)) {
		return
	}
	var p *document.Pattern
	if h.wanted.needCopy {
		saved := h.wanted.pattern
		p = &saved
	}
	err := h.keep(p)
	h.copyDue = time.Time{}
	if err != nil {
		h.copyDue = now.Add(time.Minute)
	}
	h.report("Copy", err)
}

func (h *localWriter) remember(c checkpoint) error {
	if c.waiting {
		return nil
	}
	if !h.recovery.Owner() {
		return storage.ErrOtherWindow
	}
	snap := storage.Snapshot{Pattern: c.pattern, Path: c.path}
	if err := storage.SaveSession(h.session, snap, h.kit); err != nil {
		return err
	}
	if h.recovery.Available() {
		h.report("Copy", h.keep(nil))
	}
	return nil
}

// A quitWarning is the complete message shown in the confirmation window.
type quitWarning string

func (w quitWarning) Error() string { return string(w) }

// Keep the warning specific to the current pattern. Invalid text has no
// representation in a playable recovery file.
func discardWarning(c checkpoint, protected bool) error {
	draft := false
	for _, row := range c.pattern.Tracks {
		draft = draft || row.Error != ""
	}
	switch {
	case !c.needCopy && draft:
		return quitWarning("The session is unavailable. Unfinished text will be lost. There are no new playable changes.")
	case protected && draft:
		return quitWarning("Only playable changes can be recovered. Unfinished text will be lost.")
	case protected:
		return quitWarning("The session is unavailable. The playable changes can be recovered on launch.")
	case draft:
		return quitWarning("There is no current recovery copy. Unsaved playable changes and unfinished text will be lost.")
	default:
		return quitWarning("There is no current recovery copy. Unsaved playable changes will be lost.")
	}
}

func (h *localWriter) review(c checkpoint) error {
	if h.recovery.Owner() && storage.SessionWritable(h.session, h.kit) {
		return nil
	}
	return discardWarning(c, h.recovery.CanKeep(c.pattern))
}

// Recheck on Discard. If full resume is unavailable, try to make a
// playable copy now, then verify any read-only copy already on disk.
func (h *localWriter) discard(c checkpoint) error {
	if err := h.remember(c); err == nil {
		return nil
	}
	protected := h.recovery.Available() && (h.keep(&c.pattern) == nil || h.recovery.Current(c.pattern))
	return discardWarning(c, protected)
}
