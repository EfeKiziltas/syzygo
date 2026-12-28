package app

import (
	"github.com/EfeKiziltas/syzygo/internal/document"
)

// sampleLoader runs at most one read at once. A request made during a read
// supersedes it, without queuing a backlog of obsolete patterns.
type sampleLoader struct {
	cache   sampleCache
	wake    func()
	pending chan recordings
	batch   recordings
	last    document.Pattern
	playing bool
	request refresh
	repeat  bool
	message string
	changed bool
}

// OnSamples sets the window wake-up for background preparation. Without a
// window the caller can drive preparation synchronously.
func (s *Session) OnSamples(invalidate func()) { s.samples.wake = invalidate }

// RefreshSamples asks the worker to check the sources again after an export.
func (s *Session) RefreshSamples() {
	s.samples.request = max(s.samples.request, playAgain)
}

// ReloadSample handles an explicit selection even when the path is unchanged.
func (s *Session) ReloadSample() { s.samples.request = reselect }

func (s *Session) Loading() bool { return s.samples.pending != nil }

func (s *Session) SampleNotice() (string, bool) {
	l := &s.samples
	changed := l.changed
	l.changed = false
	return l.message, changed
}

func (l *sampleLoader) publish(p document.Pattern, batch recordings, repeat bool) {
	l.batch = batch
	if message := batch.warning(p); repeat || message != l.message {
		l.changed = true
		l.message = message
	}
}

// Preparing the first hit happens before Play is sent. Stop is always
// processed immediately. A currently running plan keeps sounding during IO.
func (l *sampleLoader) prepare(p document.Pattern, playing bool, lib *Library) (ready, updated bool) {
	if playing && !l.playing {
		l.request = max(l.request, playAgain)
	}
	l.playing = playing
	if l.pending != nil {
		select {
		case batch := <-l.pending:
			l.pending = nil
			if l.request == checkChanges && sameInputs(l.last, p) {
				l.publish(p, batch, l.repeat)
				return true, true
			}
		default:
			return false, false
		}
	}
	why := l.request
	if why == checkChanges && sameInputs(p, l.last) {
		return true, false
	}
	l.last, l.request = p, checkChanges
	lib.retain(p)
	work := false
	for _, t := range p.Tracks {
		if t.Recording() != "" || lib != nil && (lib.fixed != nil || t.Made != nil) && lib.presets[t.Sound.Design] == nil {
			work = true
			break
		}
	}
	if !work {
		if len(l.batch) == 0 && len(l.cache.entries) == 0 {
			return true, false
		}
		clear(l.cache.entries)
		l.publish(p, nil, false)
		return true, true
	}
	if l.wake == nil {
		batch, _ := l.cache.collect(p, lib.sampleRate(), why, false)
		l.publish(p, batch, why != checkChanges)
		return true, true
	}
	done := make(chan recordings, 1)
	l.pending = done
	l.repeat = why != checkChanges
	wake := l.wake
	go func() {
		batch, _ := l.cache.collect(p, lib.sampleRate(), why, false)
		if lib != nil {
			for _, t := range p.Tracks {
				if batch[t.Recording()].sound == nil {
					lib.sound(t.Sound)
				}
			}
		}
		done <- batch
		wake()
	}()
	return false, false
}

// A gain, tempo, note, name or notation edit never invalidates a
// recording or the synthesis already under way for the selected design.
func sameInputs(a, b document.Pattern) bool {
	if len(a.Tracks) != len(b.Tracks) {
		return false
	}
	for i, t := range a.Tracks {
		other := b.Tracks[i]
		if t.Recording() != other.Recording() || t.Sound != other.Sound && t.Sound.Design != other.Sound.Design {
			return false
		}
	}
	return true
}
