package instrument

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func TestInstrumentNames(t *testing.T) {
	full := strings.Repeat("ğ", MaxName)
	for _, text := range []string{"", " ", full + "x", "a\u202eb", "a\nb", "\u200d\u200b", "\u2800", "\u034f", "\U000e0001", "\u3164"} {
		if _, err := Name(text); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	for _, text := range []string{full, "a\u200db", "Cajón", "🪘kit"} {
		if n, err := Name(" " + text + " "); err != nil || n != text {
			t.Fatal(text, n, err)
		}
	}
	if got := FreeName("\u200b", nil); got != "Unnamed" {
		t.Fatal(got)
	}
	if got := FreeName(full, func(s string) bool { return s == full }); got != strings.Repeat("ğ", 12)+" 2" {
		t.Fatal(got)
	}
}

func TestKnobs(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range Families {
		for _, p := range k[f] {
			d, err := NewDesign(p.Kind, p.Values())
			if err != nil || d != p.Design {
				t.Fatal(p.Label, err)
			}
			low, err := NewDesign(p.Kind, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, knob := range d.Controls() {
				if knob.Label == "" || knob.Unit == "" || knob.Help == "" || knob.Value(low) != knob.Min {
					t.Fatal(knob)
				}
				for _, x := range []float64{knob.Min, knob.Max} {
					if err := d.Set(knob.ID, x); err != nil || knob.Value(d) != x {
						t.Fatal(knob, err)
					}
				}
				for _, x := range []float64{knob.Min - .0001, knob.Max + .0001, math.Inf(1), math.NaN()} {
					if err := d.Set(knob.ID, x); err == nil {
						t.Fatal("range", knob)
					}
				}
			}
			if err := d.Set("unknown", 0); err == nil {
				t.Fatal("unknown control")
			}
		}
	}
	if _, err := NewDesign("bell", map[string]float64{"wires": .2}); err == nil {
		t.Fatal("wrong control accepted")
	}
	for i := range 128 {
		if (NoteName(uint8(i)) != "") != (i >= 35 && i <= 81) {
			t.Fatal(i)
		}
	}
}

func TestMadeSounds(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	m := &Made{Name: " My Kick ", Tint: "indigo"}
	for i := range MaxSounds {
		p := k[Kick][0]
		if i > 0 {
			p = m.Sounds[i-1]
		}
		slot, err := m.Add(p)
		if err != nil || slot != i {
			t.Fatal(i, err)
		}
		if i > 0 && m.Sounds[i].Name != fmt.Sprintf("Deep %d", i+1) {
			t.Fatal(m.Sounds[i].Name)
		}
	}
	if err := m.Finish(); err != nil || m.Name != "My Kick" {
		t.Fatal(err)
	}
	if _, err := m.Add(k[Kick][0]); err == nil {
		t.Fatal("room for a 17th sound")
	}
	copy := m.Independent()
	if !copy.Equal(m) || copy.ID == m.ID || copy.Sounds[0].ID == m.Sounds[0].ID {
		t.Fatal("copy identity")
	}
	id := copy.Sounds[1].ID
	copy.LoadPreset(1, k[Ride][3])
	p := copy.Sounds[1]
	if p.Name != "Clear" || p.ID == id || p.Note != 53 || p.Stroke != "ride_bell" || !p.Matches(k[Ride][3]) || copy.Equal(m) {
		t.Fatal(*p)
	}
	p.Name, p.Follow = "Metal", false
	copy.LoadPreset(1, k[HiHat][1])
	if p.Name != "Metal" || p.Note != 46 || p.Hat != HalfOpen {
		t.Fatal(*p)
	}
	p.Note = 61
	if p.Matches(k[HiHat][1]) {
		t.Fatal("note ignored")
	}
	p.File = "/my.wav"
	before := p.Design
	for _, tc := range []struct {
		id   string
		note uint8
	}{
		{"hat_bow_half_open", 61}, {"", 61}, {"kick", 36}, {"hat_pedal", 44},
	} {
		if err := p.SetStroke(tc.id); err != nil || p.Note != tc.note || p.Design != before || p.File != "/my.wav" {
			t.Fatal(tc, err)
		}
		if tc.id == "" && (!p.Allows(LeftFoot) || !p.Allows(LeftHand)) {
			t.Fatal("Other limits limb")
		}
	}
	if p.Allows(RightHand) || !p.Allows(RightFoot) {
		t.Fatal("bad pedal limbs")
	}
	if err := p.SetStroke("made_up"); err == nil {
		t.Fatal("unknown technique")
	}
}

func TestMadeRecording(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	m := &Made{Name: "My Ride", Tint: "sand"}
	m.Add(k[Ride][0])
	for _, want := range []int{1, 1} {
		i, err := m.AddFile(0, "/tmp/Crash.wav")
		if err != nil || i != want || m.Sounds[i].Name != "Crash" {
			t.Fatal(i, err)
		}
	}
	i, _ := m.Add(m.Sounds[1])
	if slot, err := m.AddFile(i, "/tmp/Crash.wav"); err != nil || slot != i {
		t.Fatal("lost intentional duplicate")
	}
	bell, _ := m.Add(k[Ride][3])
	slot, err := m.AddFile(bell, "/tmp/Crash.wav")
	if err != nil || slot == 1 || m.Sounds[slot].Note != 53 || m.Sounds[slot].Design != k[Ride][3].Design {
		t.Fatal(slot, err)
	}
	m.Sounds[bell].Note = 57
	if i, err := m.AddFile(bell, "/tmp/Crash.wav"); err != nil || i == slot {
		t.Fatal(i, err)
	}
	if err := m.Finish(); err != nil {
		t.Fatal(err)
	}
}
