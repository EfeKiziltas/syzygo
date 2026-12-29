package app

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// CheckThreeLimbs runs after Stop. The reference is the start of
// Syzygy v2.1.0's three-second smoke mix, as little-endian mono floats.
// The final clock reading can fall just before the three-second mark
// in the audio stream. Compare the first two complete seconds.
func CheckThreeLimbs(p *player.Player) (string, error) {
	rate, samples := p.Rate(), p.MeasuredMix()
	if len(samples) != 2*rate {
		return "", fmt.Errorf("incomplete three-part mix: received %d of %d frames", len(samples), 2*rate)
	}
	want := map[int]string{
		44100:  "0e9b1ced34ed75bcd0d9f310660c42eb65bc6cbbb9ace62a8d9b177ca992f72e",
		48000:  "8e0755a6dbb60b4464cb0bd8836b7381deabe4e68d5765fc8320f85165f6f740",
		88200:  "14f402ee4cdd83fe62a8156dd0406a749030ca5330b6adfc5244c3d820ef8d7c",
		96000:  "3826707f82cc4204220b0d99813d34297baa4a8a7d522ff6268b59255e2a1286",
		176400: "6f592d5a42c4fef6c99a01dd225832924d0a4df5a214961acc5023a57fabb37e",
		192000: "2915bfc69eb0c3e78e9fe5ff962b64188709871723b1de6a3db04afd1949bb5b",
	}[rate]
	if want == "" {
		return fmt.Sprintf("No reference mix at %d Hz. Listen for all three parts.", rate), nil
	}
	hash := sha256.New()
	var block [4096]byte
	for len(samples) > 0 {
		n := min(len(samples), len(block)/4)
		for i, x := range samples[:n] {
			binary.LittleEndian.PutUint32(block[4*i:], math.Float32bits(x))
		}
		hash.Write(block[:4*n])
		samples = samples[n:]
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != want {
		return "", fmt.Errorf("three-part mix differs from Syzygy v2.1.0 at %d Hz", rate)
	}
	return fmt.Sprintf("Three-part mix matched Syzygy v2.1.0 for the first %d frames.", 2*rate), nil
}
