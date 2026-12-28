//go:build darwin && cgo

package device

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreFoundation
#include <AudioToolbox/AudioToolbox.h>
#include <stdint.h>
OSStatus syzygoOpen(uintptr_t token, int frames, int rate, AudioQueueRef *queue);
*/
import "C"

import (
	"fmt"
	"runtime/cgo"
	"sync/atomic"
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Device owns one Core Audio queue. Only the integer token crosses into C.
type Device struct {
	queue  C.AudioQueueRef
	token  cgo.Handle
	player *player.Player
	status atomic.Int32
}

func Open(p *player.Player) (*Device, error) {
	d := &Device{player: p}
	d.token = cgo.NewHandle(d)
	var queue C.AudioQueueRef
	if n := C.syzygoOpen(C.uintptr_t(d.token), frames, audio.Rate, &queue); n != 0 {
		d.token.Delete()
		return nil, fmt.Errorf("open Core Audio output (status %d)", n)
	}
	d.queue = queue
	return d, nil
}

//export syzygoRender
func syzygoRender(token C.uintptr_t, data unsafe.Pointer, n C.int) {
	d := cgo.Handle(token).Value().(*Device)
	d.player.RenderChannels(unsafe.Slice((*float32)(data), int(n)*2), 2)
}

//export syzygoTiming
func syzygoTiming(token C.uintptr_t, frames, latency C.int) {
	cgo.Handle(token).Value().(*Device).player.ReportOutput(int(frames), int(latency))
}

//export syzygoOutputError
func syzygoOutputError(token C.uintptr_t, code C.int) {
	cgo.Handle(token).Value().(*Device).status.Store(int32(code))
}

func (d *Device) Err() error {
	if code := d.status.Load(); code != 0 {
		return fmt.Errorf("Core Audio output stopped (status %d)", code)
	}
	return nil
}

func (d *Device) Close() {
	// Synchronous disposal finishes callbacks before their token goes away.
	C.AudioQueueDispose(d.queue, 1)
	d.token.Delete()
}
