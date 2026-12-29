package native

import "testing"

func TestTextOffsets(t *testing.T) {
	const text = "🥁 e\u0301🎵X"
	for runes, units := range []int{0, 2, 3, 4, 5, 7, 8} {
		if got := utf16Offset(text, runes); got != units {
			t.Errorf("rune %d at %d, want %d", runes, got, units)
		}
		if r, ok := runeOffset(text, units); !ok || r != runes {
			t.Errorf("UTF-16 offset %d gave %d, %t", units, r, ok)
		}
	}
	for _, invalid := range []int{-1, 1, 6, 9} {
		if _, ok := runeOffset(text, invalid); ok {
			t.Errorf("accepted offset %d", invalid)
		}
	}
	if r, ok := runeOffset("", 0); !ok || r != 0 || utf16Offset("", 0) != 0 {
		t.Fatal("empty field")
	}
}
