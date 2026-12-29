//go:build linux && cgo

package device

/*
#cgo pkg-config: alsa
#include <alsa/asoundlib.h>
#include <stdlib.h>
#include <errno.h>
// Choose interleaved floating-point samples, then the nearest channel
// count and rate actually available. ALSA selects the nearest period size
// within its hardware constraints. Passing zero keeps the driver's default.
static int configure_output(snd_pcm_t *pcm, unsigned *rate, unsigned *channels,
                            snd_pcm_uframes_t *period) {
    snd_pcm_hw_params_t *hw;
    snd_pcm_hw_params_alloca(&hw);
    int rc = snd_pcm_hw_params_any(pcm, hw);
    if (rc < 0) return rc;
    rc = snd_pcm_hw_params_set_access(pcm, hw, SND_PCM_ACCESS_RW_INTERLEAVED);
    if (rc < 0) return rc;
    rc = snd_pcm_hw_params_set_format(pcm, hw, SND_PCM_FORMAT_FLOAT_LE);
    if (rc < 0) return rc;
    rc = snd_pcm_hw_params_set_channels_near(pcm, hw, channels);
    if (rc < 0) return rc;
    rc = snd_pcm_hw_params_set_rate_near(pcm, hw, rate, NULL);
    if (rc < 0) return rc;
    if (*period != 0) {
        rc = snd_pcm_hw_params_set_period_size_near(pcm, hw, period, NULL);
        if (rc < 0) return rc;
        snd_pcm_uframes_t buffer = 3 * *period;
        rc = snd_pcm_hw_params_set_buffer_size_near(pcm, hw, &buffer);
        if (rc < 0) return rc;
    }
    rc = snd_pcm_hw_params(pcm, hw);
    if (rc < 0) return rc;
    return snd_pcm_hw_params_get_period_size(hw, period, NULL);
}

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
	handle           *C.snd_pcm_t
	closing          atomic.Bool
	done             chan struct{}
	status           atomic.Int32
	channels, period int
}

func Open(p *player.Player) (*Device, error) {
	name := C.CString("default")
	defer C.free(unsafe.Pointer(name))
	d := &Device{done: make(chan struct{})}
	err := tryBuffer(requestFrames(0, 0), 0, func(request int) error {
		var pcm *C.snd_pcm_t
		if n := C.snd_pcm_open(&pcm, name, C.SND_PCM_STREAM_PLAYBACK, 0); n < 0 {
			return alsaError(n)
		}
		rate, channels, period := C.uint(audio.Rate), C.uint(2), C.snd_pcm_uframes_t(request)
		if code := C.configure_output(pcm, &rate, &channels, &period); code < 0 {
			C.snd_pcm_close(pcm)
			return fmt.Errorf("open interleaved floating-point output: %w", alsaError(code))
		}
		if err := validateFormat(int(rate), int(channels), int(period)); err != nil {
			C.snd_pcm_close(pcm)
			return err
		}
		if err := p.Configure(int(rate)); err != nil {
			C.snd_pcm_close(pcm)
			return err
		}
		d.handle, d.channels, d.period = pcm, int(channels), int(period)
		return nil
	})
	if err != nil {
		return nil, err
	}
	go d.run(p)
	return d, nil
}

func alsaError(code C.int) error {
	return fmt.Errorf("audio output: %s", C.GoString(C.snd_strerror(code)))
}

func (d *Device) Info() Info {
	return Info{Backend: "ALSA", Route: "Default", Channels: d.channels}
}

func (d *Device) run(p *player.Player) {
	defer close(d.done)
	samples := make([]float32, d.channels*d.period)
	for !d.closing.Load() {
		// Avoid preparing a whole extra period of silence just before
		// Play or Listen. During playback keep the next buffer ready.
		if !p.Requested() && !d.wait(p) {
			return
		}
		buffer := p.PrepareChannels(samples, d.channels)
		sent := 0
		for sent < d.period {
			if d.closing.Load() {
				return
			}
			n := C.snd_pcm_writei(d.handle, unsafe.Pointer(&samples[sent*d.channels]), C.snd_pcm_uframes_t(d.period-sent))
			if d.closing.Load() {
				return
			}
			if n == 0 || n == -C.EAGAIN {
				if !d.wait(p) {
					return
				}
				continue
			}
			if n < 0 {
				code := C.snd_pcm_recover(d.handle, C.int(n), 1)
				if !d.recovered(p, int32(n), int32(code)) {
					return
				}
				continue
			}
			sent += int(n)
		}
		buffer.Submit(int(C.frames_queued(d.handle)))
	}
}

// Sleep in the driver until at least one period fits. Stop waiting on
// Close even if the driver returns only timeouts.
func (d *Device) wait(p *player.Player) bool {
	for !d.closing.Load() {
		n := C.snd_pcm_wait(d.handle, 100)
		if d.closing.Load() {
			return false
		}
		if n > 0 {
			return true
		}
		if n < 0 && n != -C.EAGAIN {
			code := C.snd_pcm_recover(d.handle, n, 1)
			if !d.recovered(p, int32(n), int32(code)) {
				return false
			}
		}
	}
	return false
}

// Writes and waits can both report a recoverable underrun. A successful
// recovery resumes the remaining frames without advancing the mixer twice.
func (d *Device) recovered(p *player.Player, fault, result int32) bool {
	if fault == -C.EPIPE {
		p.Underrun()
	}
	if result < 0 {
		d.status.Store(result)
		return false
	}
	return true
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
