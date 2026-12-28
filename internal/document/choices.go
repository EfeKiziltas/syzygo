package document

import (
	"fmt"
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// InstrumentChoice identifies a shared pattern definition or an independent
// starting point. Track numbers are descriptive, never the identity.
type InstrumentChoice struct {
	Made   *instrument.Made
	Source string
	Linked bool
}

// Choices lists each shared group at its first track. Independent groups
// remain distinct even when equal. A library copy appears only if it is
// different from the earlier entries with the same name.
func (p Pattern) Choices(saved, supplied []*instrument.Made) []InstrumentChoice {
	var choices []InstrumentChoice
	seen := make(map[string][]*instrument.Made)
	for i, t := range p.Tracks {
		m := t.Made
		if m == nil || p.FirstUse(i) != i {
			continue
		}
		label := fmt.Sprintf("Track %d · %s", i+1, m.Tint)
		choices = append(choices, InstrumentChoice{m, label, true})
		seen[m.Name] = append(seen[m.Name], m)
	}
	add := func(list []*instrument.Made, source string) {
		for _, m := range list {
			if slices.ContainsFunc(seen[m.Name], m.Equal) {
				continue
			}
			choices = append(choices, InstrumentChoice{m, source, false})
			seen[m.Name] = append(seen[m.Name], m)
		}
	}
	add(saved, "Saved")
	add(supplied, "App")
	return choices
}
