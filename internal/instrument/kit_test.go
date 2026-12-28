package instrument

import "testing"

func TestKit(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	notes := map[Family][]uint8{
		Kick: {36, 36, 36}, Snare: {38, 38, 38, 38, 38, 37},
		HiHat: {42, 46, 46, 42, 46, 46, 42, 46, 46, 44, 46}, Ride: {51, 51, 51, 53, 53, 53, 51},
		Cowbell: {56, 56, 56}, Tom: {45, 47, 50, 45, 47, 50},
	}
	seen := map[Technique]bool{}
	for f, keys := range notes {
		if len(k[f]) != len(keys) {
			t.Fatal(f, len(k[f]))
		}
		for slot, want := range keys {
			p := k[f][slot]
			if p.Family != f || p.Slot != slot || p.Note != want || p.Knobs.Seconds <= 0 || p.Knobs.Level <= 0 || p.Label == "" {
				t.Fatalf("%+v", p)
			}
			seen[p.Technique] = true
		}
	}
	if len(seen) != 27 {
		t.Fatal(len(seen))
	}
	if k[HiHat][9].Label != "Pedal · Chick" || k[HiHat][2].Label != "Bow · Open" || k[Snare][0].Label != "Centre · Crack" || k[Kick][0].Label != "Deep" {
		t.Fatal("kit labels")
	}
}
