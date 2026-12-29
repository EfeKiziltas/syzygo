// Package device connects a player to the default output. Open and Close
// are control operations, never called during rendering.
package device

import (
	"fmt"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
)

const frames = 256

// Info describes the selected output without exposing a device name or ID.
// The hardware buffer and delays are separate from the live queue timing.
type Info struct {
	Backend, Route string
	Channels       int
	Wireless       bool
	ClockJumps     []ClockJump
	Callbacks      CallbackTiming

	HasHardwareTiming                         bool
	BufferFrames, LatencyFrames, SafetyFrames int
}

// CallbackTiming describes direct Core Audio playback during the optional
// output check. Compare elapsed wall time with the period and with the
// time left until the first sample is due. These limits can differ.
type CallbackTiming struct {
	FirstNative         time.Duration // portion of FirstEntry before calling Go
	FirstEntry          time.Duration // portion of FirstSilent before mixing
	FirstSilent         time.Duration
	Buffers, OverPeriod uint64
	Longest             time.Duration
	LongestEntry        time.Duration // largest wait before mixing during playback
	LongestMix          time.Duration // largest mix and report interval, possibly a different buffer
	LateAtEntry         uint64
	LateDuringRender    uint64
	LateBeforeMix       uint64 // subset of LateDuringRender
}

// ClockJump describes a break between successive device sample timestamps.
// Delta is positive for skipped frames and negative for a repeated position.
type ClockJump struct {
	AfterFrames uint64
	Delta       int64
	Requested   bool
}

// A missing range means the driver will choose the nearest value or
// refuse the request. With a contradictory range use its default directly.
func requestFrames(low, high int) int {
	if low == 0 && high == 0 {
		return frames
	}
	if low < 1 || low > high {
		return 0
	}
	return min(max(frames, low), high)
}

// Negotiate on the control worker. The implementation opens a fresh
// stream on each attempt and disposes any partial stream on failure.
func tryBuffer(preferred, fallback int, start func(int) error) error {
	if preferred <= 0 || preferred == fallback {
		return start(fallback)
	}
	err := start(preferred)
	if err == nil {
		return nil
	}
	if err2 := start(fallback); err2 != nil {
		return fmt.Errorf("start %d-frame output: %w (device default: %w)", preferred, err, err2)
	}
	return nil
}

// Validate before allocating an interleaved buffer or starting callbacks.
func validateFormat(rate, channels, period int) error {
	switch {
	case !audio.ValidRate(rate):
		return fmt.Errorf("unsupported output sample rate %d Hz", rate)
	case channels < 1 || channels > 256:
		return fmt.Errorf("unsupported output channel count %d", channels)
	case period < 1 || period > 1<<20 || period*channels > 1<<22:
		return fmt.Errorf("unsupported output buffer of %d frames for %d channels", period, channels)
	}
	return nil
}
