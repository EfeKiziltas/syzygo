//go:build darwin && cgo

package device

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreFoundation -framework CoreAudio
#include "queue_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"sync/atomic"
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Device owns one Core Audio queue. Only the integer token crosses into C.
type Device struct {
	queue  C.AudioQueueRef
	format C.SyzygoFormat
	token  cgo.Handle
	player *player.Player
	status atomic.Int32
}

var errNoDevice = errors.New("no default Core Audio output")

func Open(p *player.Player) (*Device, error) {
	d := &Device{player: p}
	if status := C.syzygoDefault(&d.format); status != 0 {
		if status == C.kAudioHardwareBadDeviceError && d.format.device == C.kAudioObjectUnknown {
			return nil, errNoDevice
		}
		return nil, fmt.Errorf("read default Core Audio output (status %d)", status)
	}
	rate := int(math.Round(float64(d.format.rate)))
	if err := p.Configure(rate); err != nil {
		return nil, err
	}
	d.token = cgo.NewHandle(d)
	preferred := requestFrames(int(d.format.limits.mMinimum), int(d.format.limits.mMaximum))
	err := tryBuffer(preferred, int(d.format.period), func(size int) error {
		if err := validateFormat(rate, int(d.format.channels), size); err != nil {
			return err
		}
		d.status.Store(0)
		var queue C.AudioQueueRef
		if n := C.syzygoOpen(C.uintptr_t(d.token), C.int(size), C.int(rate), C.int(d.format.channels), &queue); n != 0 {
			return fmt.Errorf("open %d-channel floating-point Core Audio output at %d Hz (status %d)", d.format.channels, rate, n)
		}
		d.queue = queue
		return nil
	})
	if err != nil {
		d.token.Delete()
		return nil, err
	}
	return d, nil
}

func (d *Device) Info() Info {
	f := d.format
	info := Info{
		Route: "Core Audio default", Channels: int(f.channels),
		HasHardwareTiming: f.hardwareTiming != 0, BufferFrames: int(f.period),
		LatencyFrames: int(f.latency), SafetyFrames: int(f.safety),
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

//export syzygoRender
func syzygoRender(token C.uintptr_t, data unsafe.Pointer, samples C.int) C.int {
	d := cgo.Handle(token).Value().(*Device)
	channels := int(d.format.channels)
	d.player.RenderChannels(unsafe.Slice((*float32)(data), int(samples)), channels)
	return C.int(int(samples) / channels)
}

//export syzygoTiming
func syzygoTiming(token C.uintptr_t, frames, latency C.int, jumped C.int) {
	p := cgo.Handle(token).Value().(*Device).player
	if jumped != 0 {
		p.Underrun()
	}
	p.ReportOutput(int(frames), int(latency))
}

//export syzygoOutputError
func syzygoOutputError(token C.uintptr_t, code C.int) {
	cgo.Handle(token).Value().(*Device).status.Store(int32(code))
}

func (d *Device) Err() error {
	if code := d.status.Load(); code != 0 {
		return fmt.Errorf("Core Audio output stopped (status %d)", code)
	}
	var current C.SyzygoFormat
	if status := C.syzygoRoute(&current); status != 0 {
		return fmt.Errorf("default Core Audio output unavailable (status %d)", status)
	}
	if current.device != d.format.device || current.rate != d.format.rate {
		return errors.New("default audio device or sample rate changed")
	}
	return nil
}

func (d *Device) Close() {
	// Synchronous disposal finishes callbacks before their token goes away.
	C.AudioQueueDispose(d.queue, 1)
	d.token.Delete()
}
