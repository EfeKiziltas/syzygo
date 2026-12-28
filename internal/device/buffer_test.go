package device

import (
	"errors"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
)

func TestBufferSelection(t *testing.T) {
	for _, tc := range []struct{ low, high, want int }{
		{0, 0, 256}, {1, 64, 64}, {32, 2048, 256}, {512, 4096, 512}, {512, 16, 0}, {128, 128, 128},
	} {
		if got := requestFrames(tc.low, tc.high); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	refused := errors.New("size refused")
	missing := errors.New("device gone")
	for _, tc := range []struct {
		want            []int
		fixed, fallback int
		first, last     error
	}{
		{[]int{256}, 256, 1024, nil, nil},
		{[]int{256, 0}, 256, 0, refused, nil},
		{[]int{256, 512}, 256, 512, refused, missing},
		{[]int{1024}, 0, 1024, nil, nil},
		{[]int{128}, 128, 128, refused, refused},
	} {
		var calls []int
		err := tryBuffer(tc.fixed, tc.fallback, func(n int) error {
			calls = append(calls, n)
			if len(calls) == 1 {
				return tc.first
			}
			return tc.last
		})
		if !slices.Equal(calls, tc.want) || !errors.Is(err, tc.last) || tc.last != nil && !errors.Is(err, tc.first) {
			t.Fatal(tc, calls, err)
		}
	}
}

func TestOutputLimits(t *testing.T) {
	if err := validateFormat(44100, 6, 19117); err != nil {
		t.Fatal(err)
	}
	for _, tc := range [][3]int{{0, 1, 1}, {audio.MaxRate + 1, 1, 1}, {48000, 0, 128}, {48000, 257, 64}, {48000, 2, 0}, {48000, 256, 1 << 20}} {
		if err := validateFormat(tc[0], tc[1], tc[2]); err == nil {
			t.Fatal("accepted unusable output", tc)
		}
	}
}
