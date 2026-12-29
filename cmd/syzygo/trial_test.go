package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/app"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/storage"
)

func TestTrial(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	guide, err := filepath.Abs("../../docs/examples/VoiceOver.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	profile, err := startTrial(s, "Drummer’s trial")
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs("Drummer’s trial")
	if err != nil {
		t.Fatal(err)
	}
	if profile != filepath.Join(dir, "profile") || s.Path != filepath.Join(dir, "Starter.json") || s.Dirty() || s.WantPlay {
		t.Fatal(profile, s.Path, s.Dirty(), s.WantPlay)
	}
	start, err := storage.Load(s.Path, kit)
	if err != nil || !start.Equal(document.Starter(kit)) || !s.Editor.Pattern().Equal(start) {
		t.Fatal("clean starter", err)
	}
	example := filepath.Join(dir, "VoiceOver.json")
	got, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(guide)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("conflict example differs from the one in the guide", err)
	}
	playback, err := storage.Load(filepath.Join(dir, "ThreeLimbs.json"), kit)
	if err != nil || !playback.Equal(document.ThreeLimbs(kit)) {
		t.Fatal("trial must reopen the pattern used for --check-audio", err)
	}

	h := app.StartHome(profile, s, func() {})
	s.Editor.Change(func(p *document.Pattern) { p.BPM++ })
	if err := h.Close(s, true); err != nil {
		t.Fatal(err)
	}
	last, err := storage.ReadSession(filepath.Join(profile, "last-session.json"), kit)
	if err != nil || last.Path != "" || !last.Pattern.Equal(s.Editor.Pattern()) {
		t.Fatal("trial edit was not kept in its own session", err)
	}
	original, err := storage.Load(s.Path, kit)
	if err != nil || !original.Equal(start) {
		t.Fatal("trial changed the saved starter", err)
	}
}

func TestTrialRequiresFreshFolder(t *testing.T) {
	kit, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := app.New(kit)
	existing := t.TempDir()
	link := filepath.Join(t.TempDir(), "shortcut")
	if err := os.Symlink(existing, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{existing, link} {
		if _, err := startTrial(s, path); !errors.Is(err, os.ErrExist) {
			t.Fatal("expected to refuse existing path", path, err)
		}
	}
	files, err := os.ReadDir(existing)
	if err != nil || len(files) != 0 || s.Path != "" || s.LocalDir != "" {
		t.Fatal(files, s.Path, s.LocalDir, err)
	}
}
