package app

import (
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestComparisonRetention(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	var cache ComparisonLibrary
	p := document.Starter(kit)
	p.Tracks = p.Tracks[:1]
	choices := kit[instrument.Kick]
	prepare := func(i int) {
		p.Tracks[0].Switch(choices[i])
		cache.Prepare(p, 0, 8000)
	}
	prepare(0)
	a := cache.library.presets[choices[0].Design]
	prepare(1)
	b := cache.library.presets[choices[1].Design]
	p.Tracks = append(p.Tracks, document.Starter(kit).Tracks[2])
	prepare(0)
	prepare(0)
	if a == nil || a != cache.library.presets[choices[0].Design] || b == nil || b != cache.library.presets[choices[1].Design] || len(cache.library.presets) != 3 {
		t.Fatal("backing evicted one of the comparison sounds")
	}
	prepare(2)
	if cache.library.presets[choices[1].Design] != nil || len(cache.library.presets) != 3 {
		t.Fatal("old comparison not retired")
	}
	if next := cache.Prepare(p, 0, 44100); next.Rate != 44100 || len(cache.library.presets) != 2 || cache.library.presets[choices[0].Design] != nil {
		t.Fatal("old rate retained")
	}
}
