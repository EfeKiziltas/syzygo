//go:build darwin && cgo

package device

/*
#cgo LDFLAGS: -framework AudioToolbox -framework AudioUnit -framework CoreFoundation -framework CoreAudio
#include "queue_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Device owns one output unit or its queue fallback. Only an integer
// token is retained by Core Audio.
type Device struct {
	unit      C.AudioUnit
	requested C.UInt32
	queue     C.AudioQueueRef
	pending   player.PendingBuffer // serial queue callbacks only
	clock     renderClock
	cost      callbackMeter
	format    C.SyzygoFormat
	token     cgo.Handle
	player    *player.Player
	status    atomic.Int32
}

// ErrNoDevice distinguishes a Mac without an output from a failed stream.
var ErrNoDevice = errors.New("no default Core Audio output")

func Open(p *player.Player) (*Device, error) {
	return openCoreAudio(p, true)
}

func defaultFormat() (C.SyzygoFormat, error) {
	var f C.SyzygoFormat
	if status := C.syzygoDefault(&f); status != 0 {
		if status == C.kAudioHardwareBadDeviceError && f.device == C.kAudioObjectUnknown {
			return f, ErrNoDevice
		}
		return f, fmt.Errorf("read default Core Audio output (status %d)", status)
	}
	return f, nil
}

func openCoreAudio(p *player.Player, direct bool) (*Device, error) {
	f, err := defaultFormat()
	if err != nil {
		return nil, err
	}
	d := &Device{player: p, format: f}
	rate := int(math.Round(float64(d.format.rate)))
	if err := p.Configure(rate); err != nil {
		return nil, err
	}
	d.token = cgo.NewHandle(d)
	preferred := requestFrames(int(d.format.limits.mMinimum), int(d.format.limits.mMaximum))
	period := int(d.format.period)
	var unitErr error
	if direct {
		unitErr = tryBuffer(preferred, period, d.startUnit)
		if unitErr == nil {
			return d, nil
		}
	}
	if err := tryBuffer(preferred, period, d.startQueue); err != nil {
		d.token.Delete()
		return nil, errors.Join(unitErr, err)
	}
	return d, nil
}

func (d *Device) startUnit(size int) error {
	if err := validateFormat(d.player.Rate(), int(d.format.channels), size); err != nil {
		return err
	}
	d.status.Store(0)
	d.clock = renderClock{}
	d.cost = callbackMeter{}
	var unit C.AudioUnit
	measure := C.bool(d.player.Measuring())
	if n := C.syzygoOpenUnit(C.uintptr_t(d.token), &d.format, C.UInt32(size), measure, &unit); n != 0 {
		return fmt.Errorf("start Core Audio output unit (status %d)", n)
	}
	// Keep the window disconnected while the opening worker waits for
	// the initial silent callbacks. The renderer never waits or signals
	// through a channel. A stalled unit gets the normal fallback path.
	period := time.Second * time.Duration(size) / time.Duration(d.player.Rate())
	deadline := time.Now().Add(min(3*time.Second, max(time.Second, 5*period)))
	for !d.clock.primed.Load() {
		if code := d.status.Load(); code != 0 || time.Now().After(deadline) {
			C.syzygoCloseUnit(unit, &d.format, C.UInt32(size))
			if code != 0 {
				return fmt.Errorf("prime Core Audio output (status %d)", code)
			}
			return errors.New("Core Audio output clock did not settle")
		}
		time.Sleep(time.Millisecond)
	}
	d.unit = unit
	d.requested = C.UInt32(size)
	return nil
}

func (d *Device) startQueue(size int) error {
	rate := d.player.Rate()
	if err := validateFormat(rate, int(d.format.channels), size); err != nil {
		return err
	}
	d.status.Store(0)
	var queue C.AudioQueueRef
	if n := C.syzygoOpen(C.uintptr_t(d.token), C.int(size), C.int(rate), C.int(d.format.channels), &queue); n != 0 {
		return fmt.Errorf("open %d-channel floating-point Core Audio queue at %d Hz (status %d)", d.format.channels, rate, n)
	}
	d.queue = queue
	return nil
}

// Info queries the current hardware settings on the control thread.
// The length of a render callback is reported separately by the player.
func (d *Device) Info() Info {
	f := C.syzygoOutputInfo(d.format.device)
	info := Info{
		Backend: "Core Audio queue", Route: "Default", Channels: int(d.format.channels),
		HasHardwareTiming: f.hardwareTiming != 0, BufferFrames: int(f.period),
		LatencyFrames: int(f.latency), SafetyFrames: int(f.safety),
	}
	if d.unit != nil {
		info.Backend = "Core Audio unit"
		info.ClockJumps = d.clock.changes()
		info.Callbacks = d.cost.timing()
	}
	switch f.transport {
	case C.kAudioDeviceTransportTypeBuiltIn:
		info.Route = "Built-in"
	case C.kAudioDeviceTransportTypeUSB:
		info.Route = "USB"
	case C.kAudioDeviceTransportTypeThunderbolt:
		info.Route = "Thunderbolt"
	case C.kAudioDeviceTransportTypeHDMI:
		info.Route = "HDMI"
	case C.kAudioDeviceTransportTypeBluetooth, C.kAudioDeviceTransportTypeBluetoothLE:
		info.Route, info.Wireless = "Bluetooth", true
	case C.kAudioDeviceTransportTypeAirPlay:
		info.Route, info.Wireless = "AirPlay", true
	case C.kAudioDeviceTransportTypeVirtual:
		info.Route = "Virtual"
	case C.kAudioDeviceTransportTypeAggregate:
		info.Route = "Aggregate"
	}
	return info
}

//export syzygoUnitRender
func syzygoUnitRender(token C.uintptr_t, data unsafe.Pointer, frames, channels C.UInt32, position C.double, ahead C.int64_t, started, native C.uint64_t) C.int {
	d := cgo.Handle(token).Value().(*Device)
	out := unsafe.Slice((*float32)(data), int(frames)*int(channels))
	return d.renderUnit(out, int(channels), float64(position), time.Duration(ahead), started, native)
}

// Core Audio can request more buffers before the control worker closes
// a failed unit. The native callback has checked the size of this buffer.
func (d *Device) renderUnit(out []float32, channels int, position float64, ahead time.Duration, started, native C.uint64_t) C.int {
	if channels != int(d.format.channels) || d.status.Load() != 0 {
		clear(out)
		return 0
	}
	first := d.clock.frames == 0
	var cost renderCost
	if d.player.Measuring() {
		cost.native = time.Duration(native)
		cost.entry = time.Duration(C.syzygoRenderElapsed(started))
	}
	buffer := d.player.PrepareChannels(out, channels)
	d.clock.report(d.player, buffer, position, ahead)
	if d.player.Measuring() && (first || d.player.MeasuringPlayback()) {
		// Include entry into Go and time descheduled. Read the clock
		// only for the diagnostic, never in the editor.
		cost.total = time.Duration(C.syzygoRenderElapsed(started))
		period := time.Second * time.Duration(buffer.Frames()) / time.Duration(d.player.Rate())
		d.cost.record(first, cost, period, ahead)
	}
	return 1
}

//export syzygoRender
func syzygoRender(token C.uintptr_t, data unsafe.Pointer, samples C.int) C.int {
	d := cgo.Handle(token).Value().(*Device)
	return C.int(d.prepareQueue(unsafe.Slice((*float32)(data), int(samples))))
}

// The queue can refuse a filled buffer. Keep its position private until
// enqueue succeeds and ignore further callbacks from a failed stream.
func (d *Device) prepareQueue(out []float32) int {
	if d.status.Load() != 0 {
		return 0
	}
	d.pending = d.player.PrepareChannels(out, int(d.format.channels))
	return d.pending.Frames()
}

//export syzygoTiming
func syzygoTiming(token C.uintptr_t, latency, jumped C.int) {
	d := cgo.Handle(token).Value().(*Device)
	d.submitQueue(int(latency), jumped != 0)
}

func (d *Device) submitQueue(latency int, jumped bool) {
	// The running-state listener can report a stop during enqueue.
	if d.status.Load() != 0 {
		return
	}
	if jumped {
		d.player.Underrun()
	}
	d.pending.Submit(latency)
}

//export syzygoOutputError
func syzygoOutputError(token C.uintptr_t, code C.int) {
	// A later "not running" notification must not hide the first error.
	cgo.Handle(token).Value().(*Device).status.CompareAndSwap(0, int32(code))
}

func (d *Device) sameRoute(current C.SyzygoFormat) bool {
	return bool(C.syzygoSameRoute(&d.format, &current))
}

func (d *Device) Err() error {
	if code := d.status.Load(); code != 0 {
		return fmt.Errorf("Core Audio output stopped (status %d)", code)
	}
	var current C.SyzygoFormat
	if status := C.syzygoRoute(&current); status != 0 {
		return fmt.Errorf("default Core Audio output unavailable (status %d)", status)
	}
	if !d.sameRoute(current) {
		return errors.New("audio output, channel count or sample rate changed")
	}
	if d.unit != nil {
		if status := C.syzygoUnitStatus(d.unit); status != 0 {
			return fmt.Errorf("Core Audio unit stopped (status %d)", status)
		}
	}
	return nil
}

func (d *Device) Close() {
	// Synchronous disposal finishes callbacks before their token goes away.
	if d.unit != nil {
		C.syzygoCloseUnit(d.unit, &d.format, d.requested)
	} else {
		C.AudioQueueDispose(d.queue, 1)
	}
	d.token.Delete()
}
