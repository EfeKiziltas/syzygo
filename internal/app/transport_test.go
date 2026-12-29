package app

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/player"
)

// Syzygy v2.1.0 rendered each sequence in 256-frame buffers. Check the
// unrounded samples, including the frame that follows each button press.
func TestRingingAfterStop(t *testing.T) {
	if testing.Short() {
		t.Skip("synthesises the starter at several rates")
	}
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		rate int
		want string
	}{
		{44100, "d539c5344fdcd8c546c9dd8dc9f900acb1b0b13d5d99934f2b8ee98f90d07c65"},
		{48000, "08732c2cd84897d39450190896c88d9c3193f67f7d3cecd9b338f516239eb9e4"},
		{88200, "124d3d41b2ab309cfc1816c49b3679343f29bea656ccf4158924891283ef7970"},
		{96000, "8f0f46d38aae993a659f3f592907cd29e15db3f94b0e877cb2623a65c0052a77"},
		{176400, "32200006b33925b46b100abf456b6cc179ac5e3db79cb37abd2d418fad1a058b"},
		{192000, "2bf0874a2dad73d4efa72ace110ddddd72c12acdeca0ceedc144568614eb8c1a"},
	} {
		if tt.rate > 48000 && os.Getenv("SYZYGO_ALL_RATES") != "1" {
			continue
		}
		t.Run(fmt.Sprint(tt.rate), func(t *testing.T) {
			lib := NewLibrary(tt.rate)
			song := document.Starter(kit)
			starter := lib.Prepare(song, DefaultPractice())
			song.Tracks = song.Tracks[:1]
			bright := lib.Prepare(song, DefaultPractice())
			song.Tracks[0].Select(kit[instrument.Ride][1])
			dark := lib.Prepare(song, DefaultPractice())
			fresh := func() *player.Player {
				t.Helper()
				p := new(player.Player)
				if err := p.Configure(tt.rate); err != nil {
					t.Fatal(err)
				}
				return p
			}
			p := fresh()
			hash := sha256.New()
			render := func(n int) {
				t.Helper()
				var buf [511]float32
				for n > 0 {
					out := buf[:min(n, len(buf))]
					p.Render(out)
					if err := binary.Write(hash, binary.LittleEndian, out); err != nil {
						t.Fatal(err)
					}
					n -= len(out)
				}
			}
			p.Play(starter)
			render(256)
			p.Stop()
			render(50000)
			p.Play(starter)
			render(145)
			p.Stop()
			render(29)
			p.Play(starter)
			render(3072)

			p = fresh()
			p.Play(bright)
			render(256)
			p.Update(dark)
			render(17)
			p.Stop()
			render(512)

			p = fresh()
			p.Play(bright)
			render(128)
			p.Stop()
			render(64)
			p.Update(dark)
			render(211)
			p.Play(dark)
			render(1024)

			p = fresh()
			p.Preview(bright, 1, false)
			render(888)
			p.Play(bright)
			render(932)

			p = fresh()
			p.Play(bright)
			render(11)
			p.Stop()
			render(512)
			p.Preview(bright, 1, false)
			render(634)

			if got := fmt.Sprintf("%x", hash.Sum(nil)); got != tt.want {
				t.Errorf("Stop, restart or audition differs from Syzygy v2.1.0, got %s", got)
			}
		})
	}
}
