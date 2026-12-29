package ui

import (
	"bufio"
	"io"
	"strings"

	"gioui.org/io/transfer"
	"gioui.org/layout"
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

// Finish the previous frame's Paste request before new keystrokes.
// Only numbers need this pass. Gio can paste ordinary text directly.
func pasteNumber(gtx layout.Context, field *widget.Editor) {
	for {
		event, ok := gtx.Event(transfer.TargetFilter{Target: field, Type: "application/text"})
		if !ok {
			return
		}
		data, ok := event.(transfer.DataEvent)
		if !ok {
			continue
		}
		src := data.Open()
		text, err := readFieldText(field, bufio.NewReader(src))
		src.Close()
		if err == nil {
			field.Insert(text)
		}
	}
}
