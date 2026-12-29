package app

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/EfeKiziltas/syzygo/internal/player"
)

// CheckThreeLimbs runs after Stop. The reference is Syzygy v2.1.0's
// complete three-second smoke mix, as little-endian mono floats.
func CheckThreeLimbs(p *player.Player) (string, error) {
	rate, samples := p.Rate(), p.MeasuredMix()
	frames := player.MeasuredSeconds * rate
	if len(samples) != frames {
		return "", fmt.Errorf("incomplete three-part mix: received %d of %d frames", len(samples), frames)
	}
	want := map[int]string{
		44100:  "9adf27ed9e0080fb4eb37f4e3ec1eaf7a1d4a0bd32c55af5c15d7c758591a287",
		48000:  "296072e8c3150d3c511b03e3f3a72bfb2e1cb1b4ce571b2b727a3063b76ee5ed",
		88200:  "747b1c7becbe90521cc5152171f29b6feb9f84bf34224a8514225fa73ec37a87",
		96000:  "fada5726ed87b43408e6662eca6c3b2c44ed7dbdf4df55df2aeeffa7476e8eae",
		176400: "149fbdd5f2078ff7dc69adfcfdbdc482530ecfc36a61d63764f69a9303380bb0",
		192000: "ca9c834787d223a185fb703a94bbc5efb235b470eac3fc21017440a4f4416c90",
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
	return fmt.Sprintf("Three-part mix matched Syzygy v2.1.0 for the first %d frames.", frames), nil
}
