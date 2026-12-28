package audio

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

// This test follows Syzygy v2.1.0, crates/audio/tests/golden.rs. The values
// below come from the Rust fixture, including its unusually dense fifth row.
// That row is an internal stress case outside the input editor's limits.
func referencePart(id uint64, length, pitch int, cell music.Cell, grid music.Grid) Part {
	samples := make([]float32, length)
	for i := range samples {
		jag := float32(i*pitch%97)/48 - 1
		samples[i] = .4 * jag * (1 - float32(i)/float32(length))
	}
	part := testPart(id, samples)
	part.Cell, part.Grid = cell, grid
	return part
}

func scene() ([]float32, []float32) {
	const frames = 180000
	dry, wet := make([]float32, frames), make([]float32, frames)
	p := testPlan(
		referencePart(1, 9000, 31, "X.xg", music.Sixteenth),
		referencePart(2, 14000, 17, "..Xg.x..", music.Eighth),
		referencePart(3, 6000, 53, "xgx", music.Triplet),
		referencePart(4, 20000, 7, "Xx.gx", music.DefaultTuplet),
		referencePart(5, 22000, 41, "xgxX", music.Grid{Steps: 256, Beats: 1}),
	)
	p.BPM = 140
	var m Mixer
	m.Start(&p)
	q := p
	q.BPM = 173
	r := testPlan(p.Parts[0], p.Parts[1], p.Parts[4])
	r.BPM = q.BPM
	r.Parts[0].Cell = "Xg.x"
	r.Parts[1].Cell, r.Parts[1].Grid = "x.X", music.Quarter
	r.Parts[2].ID, r.Parts[2].Cell, r.Parts[2].Grid = 3, "xxgXx", music.Sixteenth
	// Vary the buffer sizes just as an output device can. The final block
	// drains the remaining voices without scheduling another attack.
	start := 0
	for _, end := range []int{48000, 72000, 96000, 132000, 144000, 156000, frames} {
		switch start {
		case 48000:
			m.Update(&q)
		case 72000:
			m.Update(&r)
		case 96000:
			m.master.set(NewStrip(1, [3]int{6, -4, 3}))
		case 132000:
			m.master.set(NewStrip(1, [3]int{-12, 9, 12}))
		case 144000:
			m.master.set(NewStrip(1, [3]int{}))
		}
		for j := 0; start < end; j++ {
			n := min(end-start, [4]int{480, 333, 1024, 77}[j%4])
			if start < 156000 {
				m.renderDry(dry[start : start+n])
			} else {
				n = min(n, blockFrames)
				m.mix(dry[start : start+n])
			}
			for i := start; i < start+n; i++ {
				wet[i] = m.master.tick(dry[i])
			}
			start += n
		}
	}
	return dry, wet
}

func sampleHash(samples []float32) uint64 {
	h := fnv.New64a()
	var buf [4]byte
	for _, x := range samples {
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(x))
		h.Write(buf[:])
	}
	return h.Sum64()
}

func TestReferenceScene(t *testing.T) {
	dry, wet := scene()
	if h := sampleHash(dry); h != 0xe246faab9661b10f {
		t.Errorf("dry scene hash %016x", h)
	}
	if h := sampleHash(wet); h != 0xff485160e54e0cff {
		t.Errorf("processed scene hash %016x", h)
	}
}

func TestReferenceEQ(t *testing.T) {
	dir := os.Getenv("SYZYGO_REFERENCE_DIR")
	if dir == "" {
		t.Skip("requires isolated reference samples")
	}
	data, err := os.ReadFile(filepath.Join(dir, "golden-rust.raw"))
	if err != nil {
		t.Fatal(err)
	}
	dry, wet := scene()
	if len(data) != 16*len(dry) {
		t.Fatal("unexpected scene length")
	}
	le := binary.LittleEndian
	var worst float64
	for i, got := range dry {
		r := data[i*16:]
		if math.Float32bits(got) != le.Uint32(r) || math.Float32bits(wet[i]) != le.Uint32(r[4:]) {
			t.Fatalf("dry or processed sample changed at frame %d", i)
		}
		original := math.Float64frombits(le.Uint64(r[8:]))
		worst = max(worst, math.Abs(original-float64(wet[i])))
	}
	t.Logf("all %d frame pairs match, worst difference from double precision %.9g", len(dry), worst)
	if !(worst < .0005) {
		t.Fail()
	}
}
