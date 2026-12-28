//go:build linux && cgo

package device

/*
#cgo pkg-config: alsa
#include <alsa/asoundlib.h>
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"sync/atomic"
	"unsafe"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Device submits mono frames to ALSA from a dedicated writer. Blocking device
// IO happens after the mixer returns, away from the editor goroutine.
type Device struct {
	handle  *C.snd_pcm_t
	closing atomic.Bool
	done    chan struct{}
	status  atomic.Int32
}

func Open(p *player.Player) (*Device, error) {
	name := C.CString("default")
	defer C.free(unsafe.Pointer(name))
	d := &Device{done: make(chan struct{})}
	var pcm *C.snd_pcm_t
	if n := C.snd_pcm_open(&pcm, name, C.SND_PCM_STREAM_PLAYBACK, 0); n < 0 {
		return nil, alsaError(n)
	}
	d.handle = pcm
	if n := C.snd_pcm_set_params(pcm, C.SND_PCM_FORMAT_FLOAT_LE, C.SND_PCM_ACCESS_RW_INTERLEAVED, 1, audio.Rate, 1, 16000); n < 0 {
		C.snd_pcm_close(pcm)
		return nil, alsaError(n)
	}
	go d.run(p)
	return d, nil
}

func alsaError(code C.int) error {
	return fmt.Errorf("audio output: %s", C.GoString(C.snd_strerror(code)))
}

func (d *Device) run(p *player.Player) {
	defer close(d.done)
	var samples [frames]float32
	for !d.closing.Load() {
		p.Render(samples[:])
		sent := 0
		for sent < frames && !d.closing.Load() {
			n := C.snd_pcm_writei(d.handle, unsafe.Pointer(&samples[sent]), C.snd_pcm_uframes_t(frames-sent))
			if n < 0 {
				code := C.snd_pcm_recover(d.handle, C.int(n), 1)
				if code < 0 {
					d.status.Store(int32(code))
					return
				}
				continue
			}
			sent += int(n)
		}
	}
}

func (d *Device) Err() error {
	if code := d.status.Load(); code != 0 {
		return alsaError(C.int(code))
	}
	return nil
}

func (d *Device) Close() {
	d.closing.Store(true)
	<-d.done
	C.snd_pcm_drop(d.handle)
	C.snd_pcm_close(d.handle)
}
