package synth

import (
	"bufio"
	"encoding/binary"
	"io"
	"math"
	"os"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// The independent reference is large. Keep it outside the checkout.
func TestRustContacts(t *testing.T) {
	path := os.Getenv("SYZYGO_REFERENCE_CONTACTS")
	if path == "" {
		t.Skip("set SYZYGO_REFERENCE_CONTACTS to the captured Rust float stream")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	b := bufio.NewReader(f)
	var data []byte
	var samples, different int
	for _, rate := range ReferenceRates() {
		for _, family := range instrument.Families {
			for _, p := range k[family] {
				s := RenderAt(p.Design, rate)
				for strength, h := range []Hit{s.Ghost, s.Stroke, s.Accent} {
					for i, contact := range [][]float32{h.Samples, h.Attacks[0], h.Attacks[1]} {
						var n uint32
						if err := binary.Read(b, binary.LittleEndian, &n); err != nil {
							t.Fatal(err)
						}
						if int(n) != len(contact) {
							t.Fatalf("%d Hz %s %s strength %d attack %d has %d samples, want %d", rate, family, p.Name, strength, i, len(contact), n)
						}
						if cap(data) < 4*len(contact) {
							data = make([]byte, 4*len(contact))
						}
						if _, err := io.ReadFull(b, data[:4*len(contact)]); err != nil {
							t.Fatal(err)
						}
						samples += len(contact)
						var worst float64
						var at int
						for j, got := range contact {
							want := math.Float32frombits(binary.LittleEndian.Uint32(data[4*j:]))
							if got != want {
								different++
								if delta := math.Abs(float64(got - want)); delta > worst || math.IsNaN(delta) {
									worst, at = delta, j
								}
							}
						}
						if worst != 0 {
							t.Errorf("%d Hz %s %s strength %d attack %d differs by %g at %d", rate, family, p.Name, strength, i, worst, at)
						}
					}
				}
			}
		}
	}
	if _, err := b.ReadByte(); err != io.EOF {
		t.Fatalf("trailing data or read failure: %v", err)
	}
	t.Logf("%d of %d float samples differed", different, samples)
}
