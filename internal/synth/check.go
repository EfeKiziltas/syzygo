package synth

import (
	"errors"
	"fmt"
	"math"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// ReferenceRates lists the clocks used when accepting a sound for distribution.
// Private instruments may use the full range of the controls without passing
// the kit's listening-level checks.
func ReferenceRates() [6]int {
	return [6]int{44100, 48000, 88200, 96000, 176400, 192000}
}

var (
	errBroken = errors.New("the sound contains invalid samples")
	errQuiet  = errors.New("too quiet next to the kit, raise the level")
	errLoud   = errors.New("too loud next to the kit, reduce the level")
	errUneven = errors.New("the strokes have uneven peaks")
	errCutOff = errors.New("the tail is cut off")
	errLate   = errors.New("the attack is late, add more stick or click")
	errDull   = errors.New("harder strokes need a brighter tone, add more stick or click")
)

// CheckDesign evaluates all strengths and contacts on each output clock.
// This does substantial work and belongs on a preparation worker.
func CheckDesign(d instrument.Design) error {
	for _, rate := range ReferenceRates() {
		if err := checkSound(RenderAt(d, rate), rate); err != nil {
			return fmt.Errorf("%d Hz: %w", rate, err)
		}
	}
	return nil
}

type signal struct{ peak, power, change float32 }

func measure(v []float32) (signal, error) {
	var s signal
	for i, x := range v {
		if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
			return signal{}, errBroken
		}
		s.peak = max(s.peak, x, -x)
		s.power += float32(x * x)
		if i > 0 {
			d := x - v[i-1]
			s.change += float32(d * d)
		}
	}
	return s, nil
}

func checkSound(s *Sound, rate int) error {
	const rounding = 1e-4
	accent, err := measure(s.Accent.Samples)
	if err != nil {
		return err
	}
	switch {
	case accent.peak <= .2:
		return errQuiet
	case accent.peak > float32(.45)+rounding:
		return errLoud
	}
	// The dullest attack of one strength must be brighter than the
	// brightest attack of the preceding, softer strength.
	previous := float32(-1)
	for _, hit := range []*Hit{&s.Ghost, &s.Stroke, &s.Accent} {
		n := len(hit.Attacks[0])
		if n != len(hit.Attacks[1]) || n > len(hit.Samples) {
			return errBroken
		}
		if n == 0 {
			n = len(hit.Samples)
		}
		tail := hit.Samples[n:]
		shared, err := measure(tail)
		if err != nil {
			return err
		}
		var brightest float32
		for i, attack := range [3][]float32{hit.Samples[:n], hit.Attacks[0], hit.Attacks[1]} {
			if i > 0 && len(attack) == 0 {
				continue
			}
			head, err := measure(attack)
			if err != nil {
				return err
			}
			diff := max(head.peak, shared.peak) - accent.peak
			if max(diff, -diff) >= rounding {
				return errUneven
			}
			end := attack[len(attack)-1]
			change := head.change + shared.change
			if len(tail) > 0 {
				d := tail[0] - end
				change += float32(d * d)
				end = tail[len(tail)-1]
			}
			if max(end, -end) >= 1e-4 {
				return errCutOff
			}
			if !onTime(attack, tail, rate/100, accent.peak/2) {
				return errLate
			}
			brightness := change / (head.power + shared.power)
			if brightness <= previous {
				return errDull
			}
			brightest = max(brightest, brightness)
		}
		previous = brightest
	}
	return nil
}

func onTime(attack, tail []float32, wait int, threshold float32) bool {
	for _, part := range [2][]float32{attack, tail} {
		for _, x := range part[:min(wait, len(part))] {
			if max(x, -x) >= threshold {
				return true
			}
			wait--
		}
	}
	return false
}
