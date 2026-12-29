package device

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Stream is the control side of an output. It is never called by the mixer.
type Stream interface {
	Err() error
	Close()
}

// Connection is delivered to the window after an attempt or a loss.
// A successful opening always owns a new, silent player.
type Connection struct {
	Player *player.Player
	Err    error
	stream Stream
}

// Monitor is driven by the window clock. One opener at a time may be in
// flight, including while a discarded device is being released.
type Monitor struct {
	open    func(*player.Player) (Stream, error)
	wake    func()
	pending chan Connection
	stop    chan struct{}
	lost    chan error // at most one failure, closed after the stream
	next    time.Time
	closed  atomic.Bool
}

func NewMonitor(open func(*player.Player) (Stream, error), wake func()) *Monitor {
	return &Monitor{open: open, wake: wake}
}

const checkInterval = 125 * time.Millisecond

// Poll returns a change once and the time of the next check. A zero time
// means the worker will wake the window itself.
func (m *Monitor) Poll(now time.Time, retry bool) (Connection, time.Time) {
	if m.closed.Load() {
		return Connection{}, time.Time{}
	}
	if m.pending != nil {
		select {
		case result := <-m.pending:
			m.pending = nil
			if result.Err != nil {
				m.next = now.Add(time.Second)
				return result, m.next
			}
			m.stop = make(chan struct{})
			m.lost = make(chan error, 1)
			waitForTiming := !result.Player.Timing().Measured
			go watch(result, waitForTiming, m.stop, m.lost, m.wake)
			return result, time.Time{}
		default:
			return Connection{}, time.Time{}
		}
	}
	if m.stop != nil {
		select {
		case err := <-m.lost:
			m.start(m.lost)
			m.stop, m.lost = nil, nil
			return Connection{Err: err}, time.Time{}
		default:
			return Connection{}, time.Time{}
		}
	}
	if !retry && now.Before(m.next) {
		return Connection{}, m.next
	}
	m.start(nil)
	return Connection{}, time.Time{}
}

// Check the device without forcing idle frames or calling into Gio from
// the audio callback. The first measured delay and a loss can each
// wake an idle window once.
func watch(c Connection, waitForTiming bool, stop <-chan struct{}, lost chan<- error, wake func()) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	// A minimised window might not draw another frame. Notify it of
	// the loss promptly, then release the stream here regardless.
	defer close(lost)
	defer c.stream.Close()
	var previous uint64
	var waiting time.Duration
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			err := c.stream.Err()
			if err == nil {
				if waitForTiming && c.Player.Timing().Measured {
					waitForTiming = false
					wake()
				}
				// A driver can still report "running" long after its
				// callbacks stop. Count observations, so a sleeping Mac
				// or a single delayed tick cannot cause a reconnection.
				n, expected := c.Player.OutputReports()
				if !expected || n != previous {
					previous, waiting = n, 0
					continue
				}
				waiting += checkInterval
				if waiting <= max(time.Second, 5*c.Player.Timing().Buffer()) {
					continue
				}
				err = errors.New("audio output stopped requesting buffers")
			}
			lost <- err
			wake()
			return
		}
	}
}

func (m *Monitor) start(previous <-chan error) {
	done := make(chan Connection, 1)
	m.pending = done
	go func() {
		if previous != nil {
			// Poll took the error. Wait for Close to finish before
			// touching the device again.
			<-previous
			if m.closed.Load() {
				close(done)
				return
			}
		}
		p := new(player.Player)
		d, err := m.open(p)
		if err != nil {
			p = nil
		}
		done <- Connection{Player: p, Err: err, stream: d}
		m.wake()
	}()
}

func (m *Monitor) Close() {
	if m.closed.Swap(true) {
		return
	}
	if m.stop != nil {
		close(m.stop)
		// The worker may already have sent a failure. Wait for the
		// channel to close even in that case.
		for range m.lost {
		}
	}
	if m.pending != nil {
		if result, opened := <-m.pending; opened && result.Err == nil {
			result.stream.Close()
		}
	}
}
