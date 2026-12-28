package instrument

import (
	"strings"
	"testing"
)

func TestKitDraftGuards(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range Families {
		draft := k.Draft(f)
		same, err := k.WithSounds(f, draft.Sounds)
		if err != nil || !same.Matches(k, f) {
			t.Fatal(f, "kit changed on untouched draft", err)
		}
		if draft.Sounds[0] == k[f][0] || draft.Sounds[0].ID == 0 || k[f][0].ID != 0 {
			t.Fatal("draft aliases public kit")
		}
	}
	for _, test := range []struct {
		reason string
		change func(m *Made)
	}{
		{"position", func(m *Made) { m.Sounds = m.Sounds[1:] }},
		{"position", func(m *Made) { m.Sounds[0].Name = "New" }},
		{"position", func(m *Made) { m.Sounds[1], m.Sounds[2] = m.Sounds[2], m.Sounds[1] }},
		{"position", func(m *Made) { m.Sounds[0].SetStroke("hat_bow_open") }},
		{"MIDI", func(m *Made) { m.Sounds[0].Note = 47 }},
		{"personal", func(m *Made) { m.Sounds[0].File = "/mine.wav" }},
		{"design", func(m *Made) { m.Add(m.Sounds[1]) }},
		{"technique", func(m *Made) { m.Add(k[Kick][0]) }},
		{"technique", func(m *Made) { i, _ := m.Add(k[Kick][0]); m.Sounds[i].SetStroke("") }},
		{"appear", func(m *Made) {
			i, _ := m.Add(m.Sounds[0])
			m.Sounds[i].Name = "Bow closed"
			m.Sounds[i].Knobs.Level = .6
		}},
		{"between", func(m *Made) { m.Sounds[0].Knobs.Level = 1.5 }},
	} {
		m := k.Draft(HiHat)
		test.change(m)
		if _, err := k.WithSounds(HiHat, m.Sounds); err == nil || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("want %q got %v", test.reason, err)
		}
	}
	m := k.Draft(HiHat)
	i, err := m.Add(m.Sounds[0])
	if err != nil {
		t.Fatal(err)
	}
	s := m.Sounds[i]
	s.Knobs.Level = .555
	s.Name = "Dry"
	s.Follow = false
	if err = s.SetStroke("hat_edge_open"); err != nil {
		t.Fatal(err)
	}
	more, err := k.WithSounds(HiHat, m.Sounds)
	if err != nil {
		t.Fatal(err)
	}
	got := more[HiHat][i]
	if !got.Follow || got.Label != "Edge · Open · Dry" || got.Hat != Open || got.Note != 46 || got.ID != 0 || got.Slot != 11 || len(k[HiHat]) != 11 {
		t.Fatal(got)
	}
}

func TestRejectMalformedKit(t *testing.T) {
	for _, input := range []string{
		catalogue + "{}",
		strings.Replace(catalogue, "kick", "other", 1),
		strings.Replace(catalogue, "pitch_hz", "pitch", 1),
		strings.Replace(catalogue, "kick\",", "hat_splash\",", 1),
		strings.Replace(catalogue, "articulation", "file", 1),
		strings.Replace(catalogue, "drum", "unknown", 1),
	} {
		if _, err := ParseKit([]byte(input)); err == nil {
			t.Error("accepted invalid kit")
		}
	}
}
