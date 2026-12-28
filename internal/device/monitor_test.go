package device

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

type testStream struct {
	failed atomic.Bool
	closes int
}

func (d *testStream) Err() error {
	if d.failed.Load() {
		return errors.New("device unplugged")
	}
	return nil
}
func (d *testStream) Close() { d.closes++ }

func TestMonitor(t *testing.T) {
	wake := make(chan struct{}, 1)
	a, b := new(testStream), new(testStream)
	attempt := 0
	m := NewMonitor(func(p *player.Player) (Stream, error) {
		attempt++
		switch attempt {
		case 1:
			return nil, errors.New("output unavailable")
		case 2:
			return a, nil
		default:
			return b, nil
		}
	}, func() { wake <- struct{}{} })
	now := time.Unix(100, 0)
	wait := func() Connection {
		t.Helper()
		select {
		case <-wake:
		case <-time.After(4 * time.Second):
			t.Fatal("monitor asleep")
		}
		c, _ := m.Poll(now, false)
		return c
	}
	if c, next := m.Poll(now, false); c.Player != nil || !next.IsZero() {
		t.Fatal("first attempt")
	}
	if c := wait(); c.Err == nil || c.Player != nil {
		t.Fatal("lost startup error")
	}
	if _, next := m.Poll(now.Add(999*time.Millisecond), false); !next.Equal(now.Add(time.Second)) || attempt != 1 {
		t.Fatal("early retry")
	}
	now = now.Add(time.Second)
	m.Poll(now, false)
	c := wait()
	if c.Player == nil || c.Player.State().Requested || c.Err != nil {
		t.Fatal("output did not start silent")
	}
	c.Player.Play(&audio.Plan{Rate: audio.Rate, BPM: 121})
	if _, next := m.Poll(now, false); !next.IsZero() {
		t.Fatal("idle device triggered a repaint")
	}
	a.failed.Store(true)
	if status := wait(); status.Err == nil || status.Player != nil {
		t.Fatal("loss not reported")
	}
	other := wait()
	if a.closes != 1 || other.Player == nil || other.Player == c.Player || other.Player.State().Requested {
		t.Fatal("obsolete device not retired or playback resumed")
	}
	m.Close()
	m.Close()
	if b.closes != 1 || attempt != 3 {
		t.Fatal("wrong number of attempts", attempt, b.closes)
	}
}

func TestCloseDuringOpen(t *testing.T) {
	d := new(testStream)
	gate := make(chan struct{})
	m := NewMonitor(func(*player.Player) (Stream, error) { <-gate; return d, nil }, func() {})
	now := time.Now()
	for range 20 {
		m.Poll(now, true)
	}
	close(gate)
	m.Close()
	if d.closes != 1 {
		t.Fatal("leaked or repeated open")
	}
}
