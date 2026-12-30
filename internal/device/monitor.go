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
	var result Connection
	if m.pending != nil {
		select {
		case result = <-m.pending:
			m.pending = nil
			if result.Err != nil {
				m.stop, m.lost = nil, nil
				m.next = now.Add(time.Second)
				return result, m.next
			}
		default:
			return Connection{}, time.Time{}
		}
	}
	if m.stop != nil {
		// If the window was hidden during opening, the stream may
		// already be lost. Never install it ahead of the failure.
		select {
		case err := <-m.lost:
			m.start(m.lost)
			return Connection{Err: err}, time.Time{}
		default:
			return result, time.Time{}
		}
	}
	if !retry && now.Before(m.next) {
		return Connection{}, m.next
	}
	m.start(nil)
	return Connection{}, time.Time{}
}

// One worker owns the stream from opening to disposal. Even the first
// window frame after opening can be delayed indefinitely.
func (m *Monitor) start(previous <-chan error) {
	ready := make(chan Connection, 1)
	stop := make(chan struct{})
	lost := make(chan error, 1)
	m.pending, m.stop, m.lost = ready, stop, lost
	go func() {
		defer close(lost)
		if previous != nil {
			// Poll took the error. Wait for Close to finish before
			// touching the device again.
			<-previous
			if m.closed.Load() {
				return
			}
		}
		p := new(player.Player)
		d, err := m.open(p)
		if err == nil {
			// Priming can take long enough for the route to change.
			if err = d.Err(); err != nil {
				d.Close()
			}
		}
		if err != nil {
			ready <- Connection{Err: err}
			m.wake()
			return
		}
		defer d.Close()
		var firstDelay func()
		if !p.Timing().Measured {
			firstDelay = m.wake
		}
		ready <- Connection{Player: p}
		m.wake()
		if err := Watch(d, p, stop, firstDelay); err != nil {
			lost <- err
			m.wake()
		}
	}()
}

// Watch checks a live output on a worker until stop or a failure. The
// caller keeps the stream open until Watch returns. If supplied, firstDelay
// wakes the window once when the output delay becomes available.
func Watch(d Stream, p *player.Player, stop <-chan struct{}, firstDelay func()) error {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	var previous uint64
	var waiting time.Duration
	for {
		select {
		case <-stop:
			return nil
		case <-ticker.C:
			if err := d.Err(); err != nil {
				return err
			}
			if firstDelay != nil && p.Timing().Measured {
				firstDelay()
				firstDelay = nil
			}
			// A driver can still report "running" long after its
			// callbacks stop. Count observations, so a sleeping Mac
			// or a single delayed tick cannot cause a reconnection.
			n, expected := p.OutputReports()
			if !expected || n != previous {
				previous, waiting = n, 0
				continue
			}
			waiting += checkInterval
			if waiting > max(time.Second, 5*p.Timing().Buffer()) {
				return errors.New("audio output stopped requesting buffers")
			}
		}
	}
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
}
