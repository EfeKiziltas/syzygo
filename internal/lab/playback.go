package lab

import (
	"errors"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Only changes which affect the audio or backing need preparation. Both
// the editable instrument's technique and the comparison affect the band.
type soundKey struct {
	design    instrument.Design
	hat       instrument.Hat
	own, part instrument.Family
	groove    bool
	hand      bool
	catalogue uint64
	rate      int
}

func (s *Session) soundKey(rate int) soundKey {
	heard, own := s.Heard(), s.Current.Row().Sound
	k := soundKey{design: heard.Design, hat: heard.Hat, rate: rate}
	if s.Groove {
		k.groove, k.own, k.part, k.hand, k.catalogue = true, own.Family, s.Side.Family, own.Limb.Hand(), s.catalogue
	}
	return k
}

type request struct {
	key     soundKey
	pattern document.Pattern
	place   int
}

type reply struct {
	key   soundKey
	plan  *audio.Plan
	place int
	err   error
}

// Playback owns a single latest request in each direction. The window
// makes all transport decisions, including after synthesis has finished.
type Playback struct {
	output                 *player.Player
	wake                   func()
	requests               chan request
	replies                chan reply
	done                   chan struct{}
	pending                soundKey
	current                reply
	selection              Target
	preview                Target
	want, started, stopped bool
}

func NewPlayback(wake func()) *Playback {
	p := &Playback{wake: wake, requests: make(chan request, 1), replies: make(chan reply, 1), done: make(chan struct{})}
	go p.prepare()
	return p
}

func (p *Playback) prepare() {
	defer close(p.done)
	var cache app.ComparisonLibrary
	for req := range p.requests {
		result := render(&cache, req)
		select {
		case <-p.replies:
		default:
		}
		p.replies <- result
		if p.wake != nil {
			p.wake()
		}
	}
}

func render(cache *app.ComparisonLibrary, r request) (result reply) {
	result.key, result.place = r.key, r.place
	defer func() {
		if recover() != nil {
			*cache = app.ComparisonLibrary{}
			result.err = errors.New("could not prepare this sound. Choose a sound and try again")
		}
	}()
	result.plan = cache.Prepare(r.pattern, r.place, r.key.rate)
	return result
}

func (p *Playback) Close() {
	p.Stop()
	close(p.requests)
	<-p.done
}

func (p *Playback) Connect(output *player.Player) {
	p.Stop()
	p.output = output
	p.stopped = false
	if output == nil || p.current.key.rate != output.Rate() {
		p.current = reply{}
	}
}

func (p *Playback) Playing() bool { return p.want }

func (p *Playback) Toggle() {
	if p.want {
		p.Stop()
		return
	}
	if p.output != nil && !p.stopped {
		p.want = true
		p.preview = Target{}
	}
}

func (p *Playback) Stop() {
	if p.output != nil {
		p.output.Stop()
	}
	p.preview, p.pending = Target{}, soundKey{}
	p.want, p.started, p.stopped = false, false, true
	select {
	case <-p.requests:
	default:
	}
}

func (p *Playback) Listen(s *Session, target Target) bool {
	if p.output == nil || p.stopped || s.Target() != target {
		return false
	}
	p.preview = target
	return true
}

// Sync runs once after all edits in a frame. A pending Play follows the
// newest sound. A delayed Listen is valid for just one selection.
func (p *Playback) Sync(s *Session) error {
	p.stopped = false
	if p.output == nil {
		return nil
	}
	selection := s.Target()
	if p.selection != selection {
		p.output.CancelPreviews(^uint16(0), false)
		p.selection = selection
	}
	if p.preview != selection {
		p.preview = Target{}
	}
	key := s.soundKey(p.output.Rate())
	select {
	case r := <-p.replies:
		if p.pending == r.key {
			p.pending = soundKey{}
			if key == r.key {
				if r.err != nil {
					p.Stop()
					return r.err
				}
				p.current = r
				if p.started {
					p.output.Update(r.plan)
				}
			}
		}
	default:
	}
	if !p.want && p.preview == (Target{}) {
		return nil
	}
	if p.current.key != key {
		if key != p.pending {
			p.output.CancelPreviews(^uint16(0), false)
			pattern, place := s.Pattern()
			select {
			case <-p.requests:
			default:
			}
			p.requests <- request{key, pattern, place}
			p.pending = key
		}
		return nil
	}
	if p.want && !p.started {
		p.output.Play(p.current.plan)
		p.started = true
		p.preview = Target{}
	}
	if p.preview != (Target{}) {
		p.output.Preview(p.current.plan, 1<<p.current.place, false)
		p.preview = Target{}
	}
	return nil
}
