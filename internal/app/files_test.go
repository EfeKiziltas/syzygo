package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestWriteFile(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(kit)
	dir := t.TempDir()
	for _, output := range []struct{ ext, magic, detail string }{
		{".json", "{", "Saved pattern"},
		{".MID", "MThd", "42 beats of MIDI"},
		{".wav", "RIFF", "42 beats of audio plus 3.31 s decay"},
	} {
		path := filepath.Join(dir, "drums"+output.ext)
		message, err := WriteFile(path, p, kit)
		if err != nil || !strings.Contains(message, output.detail) {
			t.Fatal(message, err)
		}
		b, err := os.ReadFile(path)
		if err != nil || len(b) < 4 || string(b[:len(output.magic)]) != output.magic {
			t.Fatal("unexpected output", output.ext, err)
		}
		if _, err := WriteFile(path, p, kit); !errors.Is(err, os.ErrExist) {
			t.Fatal("expected name collision")
		}
	}
	for i := range p.Tracks {
		p.Tracks[i].Muted = true
	}
	for _, ext := range []string{".wav", ".mid", ".txt"} {
		path := filepath.Join(dir, "empty"+ext)
		msg, err := WriteFile(path, p, kit)
		if err == nil || msg != "" || ext != ".txt" && !errors.Is(err, export.ErrSilent) {
			t.Fatal("expected export error", err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("failed export left a file")
		}
	}
}
