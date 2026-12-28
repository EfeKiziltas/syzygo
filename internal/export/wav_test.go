package export

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"runtime"
	"slices"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func samplePart(id uint64, samples ...float32) audio.Part {
	h := synth.Hit{Samples: samples}
	return audio.Part{ID: id, Cell: "X", Grid: music.Quarter, Audible: true, Sound: &synth.Sound{Accent: h, Stroke: h, Ghost: h}}
}

func samplePlan(parts ...audio.Part) *audio.Plan {
	p := &audio.Plan{Rate: audio.Rate, BPM: 120, Parts: parts, Master: audio.NewStrip(1, [3]int{})}
	for i := range parts {
		p.Strips[i] = p.Master
	}
	return p
}

func TestWAVEncoding(t *testing.T) {
	for _, bpm := range []int{20, 117, 166, 400} {
		row := samplePart(1, .5, -.5, .25, -.25)
		row.Cell = "X."
		p := samplePlan(row)
		p.BPM = bpm
		var out bytes.Buffer
		last := 0
		tail, err := WAVWithProgress(&out, p, music.Beats(2, 1), func(n int) {
			if n <= last || n > 100 {
				t.Fatal("non-monotone progress", last, n)
			}
			last = n
		})
		if err != nil || last != 100 || tail != 48000 {
			t.Fatal(tail, last, err)
		}
		b := out.Bytes()
		n := int(math.Round(2*60*48000/float64(bpm))) + tail
		if len(b) != 44+n*2 {
			t.Fatal(bpm, len(b))
		}
		le := binary.LittleEndian
		if string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" {
			t.Fatal("RIFF header")
		}
		for off, want := range map[int]int{4: 36 + 2*n, 16: 16, 24: 48000, 28: 96000, 40: n * 2} {
			if int(le.Uint32(b[off:])) != want {
				t.Fatal("header field", off)
			}
		}
		for off, want := range map[int]int{20: 1, 22: 1, 32: 2, 34: 16} {
			if int(le.Uint16(b[off:])) != want {
				t.Fatal("format field", off)
			}
		}
		for i, want := range []int16{16384, -16384, 8192, -8192} {
			if int16(le.Uint16(b[44+i*2:])) != want {
				t.Fatal("incorrect rounding", i)
			}
		}
		if slices.ContainsFunc(b[52:], func(b byte) bool { return b != 0 }) {
			t.Fatal("rest or exact endpoint sounded")
		}
	}
}

func TestFirstTailFrame(t *testing.T) {
	wash := samplePart(1, slices.Repeat([]float32{.25}, 26000)...)
	wash.Hat = instrument.Open
	wash.Cell = "X."
	pedal := samplePart(2, .125)
	pedal.Hat = instrument.Closed
	pedal.Grid = music.Eighth
	pedal.Cell = "..X"
	other := samplePart(3, .0625)
	other.Cell = ".X"
	p := samplePlan(wash, pedal, other)
	for _, tc := range []struct {
		span   music.Beat
		inside bool
	}{{music.Beats(999999, 1000000), false}, {music.Beats(1, 1), false}, {music.Beats(1000001, 1000000), true}} {
		var buf bytes.Buffer
		if _, err := WAV(&buf, p, tc.span); err != nil {
			t.Fatal(err)
		}
		if buf.Len() != 44+2*(24000+48000) {
			t.Fatal("spans should round to same frame")
		}
		at := func(i int) int16 { return int16(binary.LittleEndian.Uint16(buf.Bytes()[44+2*i:])) }
		if tc.inside {
			if at(24000) != 14336 || at(24144) != 0 {
				t.Fatal("missing pedal, other stroke or choke", at(24000), at(24144))
			}
		} else if at(24000) != 8192 || at(24144) != 8192 {
			t.Fatal("pedal beyond endpoint closed a hat")
		}
	}
}

type chunkCounter struct {
	calls, bytes, largest int
	fail                  int
}

func (c *chunkCounter) Write(b []byte) (int, error) {
	c.calls++
	c.bytes += len(b)
	c.largest = max(c.largest, len(b))
	if c.fail == c.calls {
		return 0, io.ErrClosedPipe
	}
	return len(b), nil
}

func TestWAVBounds(t *testing.T) {
	part := samplePart(1, .3)
	part.Cell = "."
	muted := samplePart(2, make([]float32, 11*audio.Rate)...)
	muted.Audible = false
	p := samplePlan(part, muted)
	for _, tc := range []struct {
		span  music.Beat
		tempo int
	}{
		{music.Beat{}, 120}, {music.Beats(0, 1), 120}, {music.Beats(36001, 10), 120},
		{music.Beats(1, 1), 0}, {music.Beats(1, 1), 401}, {music.Beats(math.MaxUint64, math.MaxUint64-1), 120},
	} {
		p.BPM = tc.tempo
		var count chunkCounter
		if _, err := WAV(&count, p, tc.span); err == nil || count.bytes != 0 {
			t.Fatal("accepted invalid render", tc)
		}
	}
	p.BPM = 120
	fail := &chunkCounter{fail: 3}
	if _, err := WAV(fail, p, music.Beats(3600, 1)); !errors.Is(err, io.ErrClosedPipe) || fail.calls != 3 {
		t.Fatal("did not stop after write failure", err)
	}
	var sink chunkCounter
	tail, err := WAV(&sink, p, music.Beats(120, 1))
	if err != nil || tail != audio.Rate || sink.bytes != 44+61*audio.Rate*2 || sink.largest > 8192 {
		t.Fatal(tail, err, sink)
	}
	p.Parts[1].Audible = true
	if tail, err = WAV(io.Discard, p, music.Beats(1, 1)); err != nil || tail != 10*audio.Rate {
		t.Fatal("tail not capped", tail, err)
	}
	p.Parts[1].Audible = false
	allocs := func(n uint64) float64 {
		return testing.AllocsPerRun(2, func() {
			if _, err := WAV(io.Discard, p, music.Beats(n, 1)); err != nil {
				t.Fatal(err)
			}
		})
	}
	if short, long := allocs(1), allocs(64); long > short+1 {
		t.Fatalf("allocations grew with span from %g to %g", short, long)
	}
}

func TestWAVRate(t *testing.T) {
	p := samplePlan(samplePart(1, .4))
	span := music.Beats(1, 2)
	for _, rate := range []int{-1, 0, 1, 999, audio.MaxRate + 1, math.MaxInt} {
		p.Rate = rate
		var count chunkCounter
		if _, err := WAV(&count, p, span); err == nil || count.bytes != 0 {
			t.Errorf("%d Hz accepted or wrote data", rate)
		}
	}
	for _, rate := range synth.ReferenceRates() {
		p.Rate = rate
		var buf bytes.Buffer
		n, err := WAV(&buf, p, span)
		if err != nil || n != rate || int(binary.LittleEndian.Uint32(buf.Bytes()[24:])) != rate || buf.Len() != 44+2*(rate+rate/4) {
			t.Errorf("%d Hz: %d tail, %d bytes, %v", rate, n, buf.Len(), err)
		}
	}
}

func TestThirtyMinuteWAV(t *testing.T) {
	if os.Getenv("SYZYGO_LONG_WAV") == "" {
		t.Skip("set SYZYGO_LONG_WAV=1 for the 30-minute streaming check")
	}
	p := samplePlan(samplePart(1, .4, .3, .2, .1))
	want := 44 + 2*(1800+1)*audio.Rate
	var sink chunkCounter
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	n, err := WAV(&sink, p, music.Beats(3600, 1))
	runtime.ReadMemStats(&after)
	growth := after.TotalAlloc - before.TotalAlloc
	t.Logf("%d bytes, %d writes up to %d bytes, %d bytes allocated during the render", sink.bytes, sink.calls, sink.largest, growth)
	if err != nil || n != p.Rate || sink.bytes != want || sink.largest > 8192 || growth > 1<<20 {
		t.Fatal(n, err, sink, growth)
	}
}
