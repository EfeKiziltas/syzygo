//go:build linux || darwin

package player_test

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/music"
	"github.com/EfeKiziltas/syzygo/internal/player"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

// Use the reference player's busy_arrangement and master settings.
func busyPlan(own int) *audio.Plan {
	p := &audio.Plan{Rate: audio.Rate, BPM: 300, Master: audio.NewStrip(.8, [3]int{6, -4, 8})}
	for i := range music.MaxTracks {
		hit := synth.Hit{Samples: make([]float32, audio.Rate)}
		for j := range hit.Samples {
			hit.Samples[j] = float32((j+7*i)%100)/100 - .5
		}
		part := audio.Part{
			ID: uint64(i + 1), Cell: "XxXxXxXx", Grid: music.Sixteenth, Audible: true,
			Sound: &synth.Sound{Accent: hit, Stroke: hit, Ghost: hit},
		}
		if i%2 == 0 {
			part.OwnBPM = own
		}
		p.Strips[i] = audio.NewStrip(.9, [3]int{3, i - 8, -4})
		p.Parts = append(p.Parts, part)
	}
	return p
}

func processTime(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}

func logMemory(t *testing.T, label string) uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("%s heap=%d bytes, collections=%d", label, m.HeapAlloc, m.NumGC)
	if runtime.GOOS == "linux" {
		status, err := os.ReadFile("/proc/self/status")
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(status)) {
			if strings.HasPrefix(line, "VmRSS:") || strings.HasPrefix(line, "VmHWM:") {
				t.Log(label, strings.TrimSpace(line))
			}
		}
	}
	return m.HeapAlloc
}

// Keep the reference callback's timed test and the converted step
// durations used for musical patterns. The reference benchmark labels
// alternating tracks 290 BPM but supplies unconverted sixteenths, which
// arrive at 300 BPM. The second fixture really plays at 290 and 300.
func TestDenseEdits(t *testing.T) {
	if testing.Short() {
		t.Skip("full live mix and 33-second WAV for both tempo settings")
	}
	for _, own := range []int{300, 290} {
		t.Run(fmt.Sprint(own), func(t *testing.T) {
			runBuffers(t, own, false, true)
		})
	}
}

// TestPacedBuffers measures callback work against a simulated device
// clock. Keep scheduling delay separate from time inside RenderChannels.
// Real sound cards have their own latency and underrun reports.
func TestPacedBuffers(t *testing.T) {
	switch os.Getenv("SYZYGO_MEASURE_LOAD") {
	case "":
		t.Skip("set SYZYGO_MEASURE_LOAD to quiet or load")
	case "quiet":
		runBuffers(t, 290, true, false)
	case "load":
		runBuffers(t, 290, true, true)
	default:
		t.Fatal("expected quiet or load")
	}
}

const (
	frames = 256
	count  = 2000
	period = frames * time.Second / audio.Rate
)

func runBuffers(t *testing.T, own int, paced, edit bool) {
	dir := t.TempDir()
	plan := busyPlan(own)
	var p player.Player
	p.Play(plan)
	var out [2 * frames]float32
	samples := make([]float32, count*frames)
	for i := range samples {
		samples[i] = 1
	}
	for range 200 {
		p.RenderChannels(out[:], 2)
	}
	var times, delays [count]time.Duration
	var misses [count]int
	var workers sync.WaitGroup
	slow, late, edits := 0, 0, 0
	var heap uint64
	var cpu time.Duration
	if paced {
		heap = logMemory(t, "initial")
		cpu = processTime(t)
	}
	start := time.Now().Add(10 * time.Millisecond)
	wait := func(i int) time.Time {
		at := start.Add(time.Duration(i) * frames * time.Second / audio.Rate)
		if paced {
			time.Sleep(time.Until(at))
		}
		return at
	}
	var exports []string
	if edit {
		n := 1
		if paced {
			n = 4
		}
		for i := range n {
			exports = append(exports, filepath.Join(dir, fmt.Sprintf("snapshot-%d.wav", i)))
		}
		runBackground(t, &workers, plan, exports, wait, paced)
	}
	current := plan
	for i := range count {
		if edit && i%3 == 0 {
			j := i / 3
			lane := j % music.MaxTracks
			q := *current
			q.Strips[lane] = q.Strips[lane].WithGain(float32(60+j%31) / 100)
			current = &q
			p.Update(current)
			edits++
		}
		target := wait(i)
		at := time.Now()
		p.RenderChannels(out[:], 2)
		done := time.Now()
		times[i], delays[i] = done.Sub(at), max(0, at.Sub(target))
		if times[i] >= period {
			slow++
		}
		if paced && done.After(target.Add(period)) {
			misses[late] = i
			late++
		}
		if s := p.State(); !s.Playing || s.Plan != current {
			t.Error("lost edit", i)
		}
		for j := range frames {
			if out[2*j] != out[2*j+1] {
				t.Error("different channels", i, j)
			}
			samples[i*frames+j] = out[2*j]
		}
	}
	elapsed := time.Since(start)
	workers.Wait()
	if paced {
		cpu = processTime(t) - cpu
		end := logMemory(t, "retained")
		startedLate := 0
		for _, i := range misses[:late] {
			if delays[i] >= period {
				startedLate++
			}
			t.Logf("late buffer=%d start=%s work=%s", i, delays[i], times[i])
		}
		slices.Sort(times[:])
		slices.Sort(delays[:])
		t.Logf("edits_enabled=%t median_ns=%d p99_ns=%d worst_ns=%d late=%d started_late=%d slow=%d edits=%d lag99_ns=%d maxlag_ns=%d cpu=%s elapsed=%s heap_delta=%d",
			edit, times[1000], times[1979], times[1999], late, startedLate, slow, edits, delays[1979], delays[1999], cpu, elapsed, int64(end)-int64(heap))
	}
	if slices.Max(samples) == 0 {
		t.Fatal("silent output")
	}
	checkCapture(t, samples, own, exports)
	p.Stop()
	p.RenderChannels(out[:], 2)
	if s := p.State(); s.Playing || s.Requested || s.Position != (audio.Position{}) || out == [2 * frames]float32{} {
		t.Fatal("Stop missed first buffer")
	}
	// Each busy voice is one second long. No new attacks may extend it.
	for i := 0; i < audio.Rate*2; i += frames {
		p.RenderChannels(out[:], 2)
	}
	if out != [2 * frames]float32{} {
		t.Fatal("the stopped mix kept triggering hits")
	}
}

func runBackground(t *testing.T, workers *sync.WaitGroup, plan *audio.Plan, exports []string, wait func(int) time.Time, paced bool) {
	if paced {
		workers.Go(func() {
			var ring [4][]byte
			for i := range 667 {
				wait(i * 3)
				block := make([]byte, 256<<10)
				for j := 0; j < len(block); j += 4096 {
					block[j] = byte(i%255 + 1)
				}
				ring[i%len(ring)] = block
			}
			runtime.KeepAlive(ring)
		})
	}
	workers.Go(func() {
		for i, path := range exports {
			wait(i * 500)
			if err := writeSnapshot(path, plan); err != nil {
				t.Error(err)
				return
			}
		}
	})
}

func writeSnapshot(path string, p *audio.Plan) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = export.WAV(f, p, music.Beats(160, 1))
	closed := f.Close()
	if err != nil {
		return err
	}
	return closed
}

// Digests of the little-endian mono float32 samples after warm-up and
// the entire PCM file from Syzygy v2.1.0, including its one-second tail.
func checkCapture(t *testing.T, samples []float32, own int, exports []string) {
	t.Helper()
	live := "ecea29af86fd2318eaff6d80dd2ec6b0bfb1d35675686d69c0d0b3b533faa9b2"
	wav := "2345a559cffc643fed590d2f020618e89936db780afb739a58c61872910fbb70"
	if len(exports) == 0 {
		live = "5829321511db3b3f2158b706b45bb98dc527305bb49c033cbb660b7a9ea905a1"
	} else if own == 300 {
		live = "fee7dd9b847386593248377575dce37a281091b30441820d45cfb96e52cefc3b"
		wav = "3b812a559dd7866fb731af92d5fe6160b20ec818b42ad3a7e687534bc9c7385d"
	}
	raw := make([]byte, 4*len(samples))
	for i, x := range samples {
		binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(x))
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != live {
		t.Errorf("live capture differs from reference, got %s", got)
	}
	for _, path := range exports {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != wav {
			t.Errorf("export %s differs from reference, got %s", filepath.Base(path), got)
		}
	}
}
