package storage

import (
	"path/filepath"
	"strings"
	"unicode"
)

// Display keeps external text on one line. The original path is always used
// for file operations, even when a character is replaced here.
func Display(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029' {
			return unicode.ReplacementChar
		}
		return r
	}, text)
}

func Stem(path string) string {
	if path == "" {
		return "Untitled"
	}
	file := filepath.Base(path)
	stem := strings.TrimSuffix(file, filepath.Ext(file))
	if stem == "" {
		return file
	}
	return stem
}
