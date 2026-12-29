package ui

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"gioui.org/io/key"
	"gioui.org/io/transfer"
	"gioui.org/widget"
)

type pasteSource struct {
	io.Reader
	closed bool
}

func (s *pasteSource) Close() error {
	s.closed = true
	return nil
}

func TestPasteTempo(t *testing.T) {
	w := window(t, 820, 480)
	w.EnableAccess(true)
	w.frame()
	w.activate(t, "tempo")
	e := &w.number.field
	id := w.accessItem(t, "editor", "Master tempo").ID
	paste := func(r io.Reader) {
		t.Helper()
		w.shortcut("V", key.ModShortcut)
		if !w.router.ClipboardRequested() {
			t.Fatal("Paste did not request text")
		}
		s := &pasteSource{Reader: r}
		w.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser { return s }})
		w.frame()
		w.frame()
		if !s.closed {
			t.Fatal("clipboard left open")
		}
	}
	check := func(text string, bpm int, sel TextRange) {
		t.Helper()
		if got := w.session.Editor.Pattern().BPM; got != bpm || e.Text() != text || selection(e) != sel {
			t.Fatalf("got %q at %d BPM, selection %v", e.Text(), got, selection(e))
		}
	}
	// A partial read must not replace the selected tempo.
	paste(io.MultiReader(strings.NewReader("12"), iotest.ErrReader(io.ErrUnexpectedEOF)))
	check("100", 100, TextRange{0, 3})
	input := "1" + strings.Repeat("x", 8192) + "🥁42" + strings.Repeat("9", 8192)
	r := strings.NewReader(input)
	paste(r)
	check("142", 142, TextRange{3, 3})
	if r.Len() == 0 {
		t.Fatal("read beyond the number into the rest of the clipboard")
	}
	w.shortcut("Z", key.ModShortcut)
	check("100", 100, TextRange{0, 3})
	w.assisted(id, "set", input)
	check("142", 142, TextRange{})
	e.SetCaret(2, 1)
	w.frame()
	paste(strings.NewReader("a73 bpm"))
	check("172", 172, TextRange{2, 2})
	w.shortcut("Z", key.ModShortcut)
	check("142", 142, TextRange{1, 2})
}

func TestReaderText(t *testing.T) {
	for _, tc := range []struct {
		field       widget.Editor
		value, want string
	}{
		{widget.Editor{MaxLen: 3, Filter: "0123456789-+"}, "gain -12 dB", "-12"},
		{widget.Editor{MaxLen: 3}, "x🥁gX", "x🥁g"},
		{widget.Editor{}, "Files/🥁.json", "Files/🥁.json"},
	} {
		if got := readerText(&tc.field, tc.value); got != tc.want {
			t.Errorf("read %q, want %q", got, tc.want)
		}
	}
}
