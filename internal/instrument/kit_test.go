package instrument

import "testing"

func TestKit(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if Families != [...]Family{Kick, Snare, HiHat, Ride, Cowbell, Tom} {
		t.Fatal("catalogue order changed", Families)
	}
	labels := map[Family][]string{
		Kick:  {"Deep", "Punchy", "Tight"},
		Snare: {"Centre · Crack", "Centre · Fat", "Rim", "Rimshot", "Edge", "Cross-stick"},
		HiHat: {
			"Bow · Closed", "Bow · Half-open", "Bow · Open",
			"Edge · Closed", "Edge · Half-open", "Edge · Open",
			"Bell · Closed", "Bell · Half-open", "Bell · Open",
			"Pedal · Chick", "Foot splash",
		},
		Ride:    {"Bow · Bright", "Bow · Dark", "Bow · Wash", "Bell · Clear", "Bell · Low", "Bell · Ping", "Edge · Crash"},
		Cowbell: {"Medium", "Low", "High"},
		Tom:     {"Low · Centre", "Mid · Centre", "High · Centre", "Low · Edge", "Mid · Edge", "High · Edge"},
	}
	notes := map[Family][]uint8{
		Kick: {36, 36, 36}, Snare: {38, 38, 38, 38, 38, 37},
		HiHat: {42, 46, 46, 42, 46, 46, 42, 46, 46, 44, 46}, Ride: {51, 51, 51, 53, 53, 53, 51},
		Cowbell: {56, 56, 56}, Tom: {45, 47, 50, 45, 47, 50},
	}
	seen := map[Technique]bool{}
	for f, keys := range notes {
		if len(k[f]) != len(keys) || len(labels[f]) != len(keys) {
			t.Fatal(f, len(k[f]))
		}
		for slot, want := range keys {
			p := k[f][slot]
			if p.Family != f || p.Slot != slot || p.Note != want || p.Knobs.Seconds <= 0 || p.Knobs.Level <= 0 || p.Label != labels[f][slot] {
				t.Fatalf("%+v", p)
			}
			seen[p.Technique] = true
		}
	}
	if len(seen) != 27 {
		t.Fatal(len(seen))
	}
}
