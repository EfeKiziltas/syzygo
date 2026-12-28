//go:build linux && cgo

package device

import (
	"syscall"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

func TestRecoverableUnderrun(t *testing.T) {
	var p player.Player
	var d Device
	for i := range 5 {
		if !d.recovered(&p, -int32(syscall.EPIPE), 0) || d.Err() != nil || p.Timing().Underruns != uint64(i+1) {
			t.Fatal(i, d.Err(), p.Timing())
		}
	}
	if !d.recovered(&p, -int32(syscall.EINTR), 0) || p.Timing().Underruns != 5 {
		t.Fatal("interruption counted as underrun")
	}
	if d.recovered(&p, -int32(syscall.EPIPE), -int32(syscall.ENODEV)) || d.Err() == nil || p.Timing().Underruns != 6 {
		t.Fatal("lost device treated as healthy")
	}
}
