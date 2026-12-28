//go:build cgo && (linux || darwin)

package device

import (
	"os"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

func TestDevice(t *testing.T) {
	if os.Getenv("SYZYGO_TEST_AUDIO") != "1" {
		t.Skip("set SYZYGO_TEST_AUDIO=1 to play the starter on the selected output")
	}
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := new(player.Player)
	d, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if p.State().Requested || p.State().Playing {
		t.Fatal("device started playing")
	}
	plan := app.NewLibrary(p.Rate()).Prepare(document.Starter(k), app.DefaultPractice())
	p.Play(plan)
	deadline := time.Now().Add(4 * time.Second)
	wait := func(done func(player.State) bool) {
		t.Helper()
		for !done(p.State()) {
			if err := d.Err(); err != nil {
				t.Fatal(err)
			}
			if time.Now().After(deadline) {
				t.Fatal("device stopped advancing")
			}
			time.Sleep(time.Millisecond)
		}
	}
	wait(func(s player.State) bool { return s.Playing && s.Position.Beat > .5 })
	if timing := p.Timing(); timing.Frames < 1 || timing.Buffer() <= 0 {
		t.Fatal("no buffer timing report", timing)
	}
	t.Logf("%d Hz, %d frames, elapsed per buffer %s, latency available %t", p.Rate(), p.Timing().Frames, p.Timing().Buffer(), p.Timing().Measured)
	p.Stop()
	wait(func(s player.State) bool { return !s.Playing })
}
