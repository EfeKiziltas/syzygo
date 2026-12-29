package native

import "unicode/utf16"

// Gio counts runes. AppKit counts UTF-16 code units, including both
// halves of any supplementary character.
func utf16Offset(text string, runes int) int {
	units := 0
	for _, r := range text {
		if runes == 0 {
			break
		}
		units += utf16.RuneLen(r)
		runes--
	}
	return units
}

func runeOffset(text string, units int) (int, bool) {
	runes := 0
	for _, r := range text {
		if units <= 0 {
			break
		}
		units -= utf16.RuneLen(r)
		runes++
	}
	// Reject an offset outside the field or between surrogate halves.
	return runes, units == 0
}
