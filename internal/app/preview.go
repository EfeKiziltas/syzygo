package app

import (
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
)

// A request stays with the intended row and sound until preparation finishes.
// It is discarded if the drummer changes the selection in the meantime.
type audition struct {
	target   document.SoundTarget
	row      document.Track
	explicit bool
}

type previews struct {
	tracks map[document.ID]audition
	click  bool
}

func (s *Session) Stop() {
	s.WantPlay = false
	s.Player.Stop()
	s.retryPlay = time.Time{}
	s.previews = previews{}
	s.samples.playing = false
}

// Listen asks for one accent. A second request for the same track in this
// frame (such as the end of a knob edit) cannot double it.
func (s *Session) Listen(row document.Track) {
	s.queueAccent(row, true)
}

func (s *Session) TestClick() {
	if !s.WantPlay && s.Practice.Enabled {
		s.previews.click = true
	}
}

// HearChange compares audio sources only. A rename, note, limb or technique
// change alone does not play a sound.
func (s *Session) HearChange(before document.Track) {
	if s.WantPlay {
		return
	}
	p := s.Editor.Pattern()
	i := p.Index(before.ID)
	if i < 0 {
		return
	}
	row := p.Tracks[i]
	if row.Recording() == before.Recording() && (row.Recording() != "" || row.Sound.Design == before.Sound.Design) {
		return
	}
	s.queueAccent(row, false)
}

func (s *Session) queueAccent(row document.Track, explicit bool) {
	p := s.Editor.Pattern()
	i := p.Index(row.ID)
	if i < 0 || !p.Audible(i) {
		return
	}
	if s.previews.tracks == nil {
		s.previews.tracks = make(map[document.ID]audition)
	}
	s.previews.tracks[row.ID] = audition{s.Editor.Target(row), row, explicit || s.previews.tracks[row.ID].explicit}
}

func (s *Session) audition(p document.Pattern) {
	q := s.previews
	s.previews = previews{}
	var lanes uint16
	for _, a := range q.tracks {
		if s.WantPlay && !a.explicit {
			continue
		}
		row, err := s.Editor.Selected(a.target)
		if err != nil || !sameSource(row, a.row) {
			continue
		}
		if i := p.Index(row.ID); i >= 0 && p.Audible(i) {
			lanes |= 1 << i
		}
	}
	click := q.click && !s.WantPlay && s.Practice.Enabled
	if lanes != 0 || click {
		s.Player.Preview(s.plan, lanes, click)
	}
}

func (s *Session) cancelObsolete(p document.Pattern) {
	var lanes uint16
	for i, old := range s.sent.Tracks {
		j := p.Index(old.ID)
		if j < 0 || !p.Audible(j) || !sameSource(p.Tracks[j], old) {
			lanes |= 1 << i
		}
	}
	s.Player.CancelPreviews(lanes, !s.Practice.Enabled || s.Practice.Sound != s.prepared.Sound)
}

func sameSource(a, b document.Track) bool {
	return a.Recording() == b.Recording() && a.Sound.Design == b.Sound.Design && a.Sound.Hat == b.Sound.Hat
}
