package ui

import (
	"bufio"
	"io"
	"strings"

	"gioui.org/io/transfer"
	"gioui.org/widget"
)

// Gio keeps the input string in its own undo history, even when MaxLen
// cuts it short. Copy only the characters the field can use. Filtering
// once also avoids rebuilding the string for every non-digit in a number.
func readFieldText(field *widget.Editor, src io.RuneReader) (string, error) {
	var text strings.Builder
	for n := 0; n < field.MaxLen; {
		r, _, err := src.ReadRune()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if field.Filter != "" && !strings.ContainsRune(field.Filter, r) {
			continue
		}
		text.WriteRune(r)
		n++
	}
	return text.String(), nil
}

func readerText(field *widget.Editor, value string) string {
	if field.MaxLen == 0 || len(value) <= field.MaxLen {
		return value
	}
	text, _ := readFieldText(field, strings.NewReader(value))
	return text
}

// Insert at the selection in effect when the clipboard reply arrived.
// As with a failed read, an incomplete result must leave the field alone.
func pasteField(field *widget.Editor, data transfer.DataEvent) {
	src := data.Open()
	defer src.Close()
	if field.MaxLen == 0 {
		if text, err := io.ReadAll(src); err == nil {
			field.Insert(string(text))
		}
		return
	}
	if text, err := readFieldText(field, bufio.NewReader(src)); err == nil {
		field.Insert(text)
	}
}
