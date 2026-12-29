package ui

import (
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"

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

func TestPasteAfterLeavingField(t *testing.T) {
	for _, action := range []string{"pad", "tempo", "reopen settings"} {
		t.Run(action, func(t *testing.T) {
			w := window(t, 1200, 820)
			w.EnableAccess(true)
			w.activate(t, "1/sound")
			e := &w.rows[1].notation
			focus := func() {
				t.Helper()
				w.assisted(w.accessItem(t, "editor", "Track 1 notation").ID, "focus", "")
			}
			request := func() {
				t.Helper()
				w.shortcut("V", key.ModShortcut)
				if !w.router.ClipboardRequested() {
					t.Fatal("Paste did not request text")
				}
			}
			reply := func() {
				t.Helper()
				var sources []*pasteSource
				w.router.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
					src := &pasteSource{Reader: strings.NewReader("gX")}
					sources = append(sources, src)
					return src
				}})
				w.frame()
				w.frame()
				for _, src := range sources {
					if !src.closed {
						t.Fatal("left clipboard open")
					}
				}
			}
			focus()
			request()
			want := "X.x.x.."
			switch action {
			case "pad":
				w.assisted(w.accessItem(t, "button", "Track 1 step 1:").ID, "press", "")
				want = "g.x.x.."
			case "tempo":
				w.activate(t, "tempo")
			case "reopen settings":
				w.assisted(w.accessItem(t, "button", "Close track settings").ID, "press", "")
				w.activate(t, "1/sound")
				focus()
			}
			reply()
			focus()
			if e.Text() != want || w.session.Editor.Pattern().Tracks[0].Notation() != want {
				t.Fatal("late Paste changed the notes", e.Text())
			}
			w.shortcut("A", key.ModShortcut)
			request()
			reply()
			if w.session.Editor.Pattern().Tracks[0].Notation() != "gX" {
				t.Fatal("lost fresh Paste", e.Text())
			}
		})
	}
}

func TestPasteBeforeSelectAll(t *testing.T) {
	w := window(t, 820, 480)
	w.activate(t, "1/sound")
	e := &w.rows[1].notation
	w.router.Source().Execute(key.FocusCmd{Tag: e})
	w.frame()
	e.SetCaret(2, 2)
	w.frame()
	w.shortcut("V", key.ModShortcut)
	if !w.router.ClipboardRequested() {
		t.Fatal("Paste did not request text")
	}
	src := &pasteSource{Reader: strings.NewReader("g")}
	w.router.Queue(
		transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser { return src }},
		key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Press},
		key.Event{Name: "A", Modifiers: key.ModShortcut, State: key.Release},
		key.SnippetEvent{Start: 0, End: 8},
	)
	w.frame()
	if !src.closed || e.SelectedText() != "X.gx.x.." {
		t.Fatal("Select All overtook Paste", e.Text(), selection(e))
	}
	if s := w.router.EditorState().Snippet; s.Text != e.Text() {
		t.Fatal("incorrect input method text", s)
	}
	w.shortcut("X", key.ModShortcut)
	_, data, copied := w.router.WriteClipboard()
	if !copied || string(data) != "X.gx.x.." || e.Text() != "" || w.router.EditorState().Snippet.Text != "" {
		t.Fatal("Cut left text in the field or input method", string(data), w.router.EditorState())
	}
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

func TestTempoInputMethod(t *testing.T) {
	w := window(t, 820, 480)
	w.activate(t, "tempo")
	e := &w.number.field
	insert := func(s string, selected int) {
		t.Helper()
		n := utf8.RuneCountInString(s)
		w.router.Queue(
			key.EditEvent{Range: key.Range{End: 3}, Text: s},
			key.CompositionEvent{Start: -1, End: -1},
			key.SelectionEvent{Start: n - selected, End: n},
		)
		w.frame()
		w.frame()
	}
	// The input method selects the last digit, counting every rune it
	// sent. The editor must count only the digits that fit.
	input := "1" + strings.Repeat("x", 16000) + "🥁42"
	insert(input, 1)
	if e.Text() != "142" || e.SelectedText() != "2" || w.session.Editor.Pattern().BPM != 142 {
		t.Fatal("lost tempo or last digit", e.Text(), selection(e))
	}
	w.shortcut("Z", key.ModShortcut)
	if e.SelectedText() != "100" || w.session.Dirty() {
		t.Fatal("lost original tempo", e.SelectedText())
	}
	insert("3🥁7\n8", 0)
	if w.number != nil || w.session.Editor.Pattern().BPM != 37 {
		t.Fatal("did not submit the first line alone", e.Text())
	}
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
