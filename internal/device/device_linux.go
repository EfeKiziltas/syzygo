//go:build linux && cgo

package device

/*
#cgo pkg-config: alsa
#include <alsa/asoundlib.h>
#include <stdlib.h>
#include <errno.h>
static long frames_queued(snd_pcm_t *pcm) {
    snd_pcm_sframes_t delay;
    return snd_pcm_delay(pcm, &delay) < 0 ? -1 : delay;
}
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
	handle   *C.snd_pcm_t
	closing  atomic.Bool
	done     chan struct{}
	status   atomic.Int32
	channels int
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
	// set_params targets four periods. Try the requested block size
	// first, then let a less flexible driver choose a larger buffer.
	var code C.int
	for _, channels := range []int{2, 1} {
		for _, usec := range []int{4 * frames * 1_000_000 / audio.Rate, 50000} {
			code = C.snd_pcm_set_params(pcm, C.SND_PCM_FORMAT_FLOAT_LE, C.SND_PCM_ACCESS_RW_INTERLEAVED, C.uint(channels), audio.Rate, 1, C.uint(usec))
			if code >= 0 {
				d.channels = channels
				go d.run(p)
				return d, nil
			}
		}
	}
	C.snd_pcm_close(pcm)
	return nil, fmt.Errorf("open 48 kHz mono or stereo floating-point output: %w", alsaError(code))
}

func alsaError(code C.int) error {
	return fmt.Errorf("audio output: %s", C.GoString(C.snd_strerror(code)))
}

func (d *Device) run(p *player.Player) {
	defer close(d.done)
	var samples [2 * frames]float32
	for !d.closing.Load() {
		p.RenderChannels(samples[:frames*d.channels], d.channels)
		sent := 0
		for sent < frames && !d.closing.Load() {
			n := C.snd_pcm_writei(d.handle, unsafe.Pointer(&samples[sent*d.channels]), C.snd_pcm_uframes_t(frames-sent))
			if d.closing.Load() {
				return
			}
			if n < 0 {
				if n == -C.EPIPE {
					p.Underrun()
				}
				code := C.snd_pcm_recover(d.handle, C.int(n), 1)
				if code < 0 {
					d.status.Store(int32(code))
					return
				}
				continue
			}
			if n == 0 {
				if code := C.snd_pcm_wait(d.handle, 100); code < 0 {
					d.status.Store(int32(code))
					return
				}
			}
			sent += int(n)
		}
		p.ReportOutput(sent, int(C.frames_queued(d.handle)))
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
	C.snd_pcm_drop(d.handle)
	<-d.done
	C.snd_pcm_close(d.handle)
}
