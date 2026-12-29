package audio

import (
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestUntilChange(t *testing.T) {
	p := testPlan(testPart(1, nil), testPart(2, nil))
	var pos Position
	check := func(want time.Duration) {
		t.Helper()
		if got := pos.UntilChange(&p); got != want {
			t.Errorf("at %+v: wait %v, want %v", pos, got, want)
		}
	}
	check(150 * time.Millisecond)
	p.Parts[1].OwnBPM = 200
	check(75 * time.Millisecond)
	// At an exact 4/5 boundary wait for the following one. The
	// sixteenth-note track now moves first.
	p.Parts[1].Grid = music.DefaultTuplet
	pos.Lanes[1] = 2.4
	check(150 * time.Millisecond)
	pos.Lanes[1] = 3.1
	check(30 * time.Millisecond)
	pos.Beat = .99
	check(6 * time.Millisecond)
	// Park the tracks through the count. The first hit can be due
	// immediately after the final silent buffer.
	pos.CountLeft, pos.Beat = 2, .5
	check(300 * time.Millisecond)
	pos.CountLeft, pos.Beat = 1, 1.99
	check(6 * time.Millisecond)
	pos.Beat = 2
	check(0)
}
