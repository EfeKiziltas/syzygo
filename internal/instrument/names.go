package instrument

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxName = 14

func changesText(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\u2028' || r == '\u2029'
}

func visible(r rune) bool {
	switch r {
	case '\u00ad', '\u034f', '\u115f', '\u1160', '\u17b4', '\u17b5', '\u2800', '\u3164', '\ufeff', '\uffa0':
		return false
	}
	return !unicode.IsSpace(r) && !(r >= 0x180b && r <= 0x180f || r >= 0x200b && r <= 0x200d ||
		r >= 0x2060 && r <= 0x206f || r >= 0xfe00 && r <= 0xfe0f || r >= 0xe0000 && r <= 0xe0fff)
}

func Name(text string) (string, error) {
	text = strings.TrimSpace(text)
	switch {
	case strings.IndexFunc(text, visible) < 0:
		return "", errors.New("enter a visible name")
	case !utf8.ValidString(text) || strings.IndexFunc(text, changesText) >= 0:
		return "", errors.New("use a single line of plain text")
	case utf8.RuneCountInString(text) > MaxName:
		return "", fmt.Errorf("use up to %d characters", MaxName)
	}
	return text, nil
}

// FreeName adds a number only when needed. Reserve room for the suffix
// before cutting by Unicode characters, including for names from WAVs.
func FreeName(name string, taken func(string) bool) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if changesText(r) {
			return -1
		}
		return r
	}, name))
	for i := 1; ; i++ {
		suffix := ""
		if i > 1 {
			suffix = fmt.Sprintf(" %d", i)
		}
		stem := strings.TrimSpace(string([]rune(name)[:min(utf8.RuneCountInString(name), MaxName-len(suffix))]))
		if strings.IndexFunc(stem, visible) < 0 {
			stem = "Unnamed"
		}
		candidate := stem + suffix
		if taken == nil || !taken(candidate) {
			return candidate
		}
	}
}
