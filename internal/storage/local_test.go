package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestSettingsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if p, err := ReadSettings(path); !errors.Is(err, os.ErrNotExist) || p != music.DefaultPractice() {
		t.Fatal(p, err)
	}
	legacy := `{"version":1,"metronome":{"on":true,"sound":"wood_block","volume":0,"beats_per_bar":16,"count_in":"two_bars"}}`
	put(t, path, []byte(legacy))
	p, err := ReadSettings(path)
	if err != nil || !p.Enabled || !p.WhilePlaying || p.CountBars != 2 || p.BeatsPerBar != 16 || p.Sound != 1 || p.Volume != 0 {
		t.Fatal(p, err)
	}
	p.WhilePlaying = false
	for i := range 3 {
		p.CountBars = i
		p.Sound = i
		if err := SaveSettings(path, p); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadSettings(path); err != nil || got != p {
			t.Fatal(got, err)
		}
	}
	for _, raw := range []string{`{"version":2}`, `{}`, strings.Replace(legacy, "16", "17", 1), strings.Replace(legacy, `"volume":0,`, "", 1), strings.Replace(legacy, "true", "false,\"alien\":1", 1), strings.Repeat("x", maxSettingsBytes+1)} {
		put(t, path, []byte(raw))
		if err := SaveSettings(path, p); err == nil || string(read(t, path)) != raw {
			t.Fatal("overwrote incompatible settings")
		}
	}
}
func TestResumeSnapshot(t *testing.T) {
	dir := t.TempDir()
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(k)
	path := filepath.Join(dir, "last-session.json")
	name := filepath.Join(dir, "groove.json")
	for _, drafts := range []bool{false, true} {
		if drafts {
			p.Tracks[0].Type("")
			p.Tracks[2].Type("x?£")
		}
		if err := SaveSession(path, Snapshot{Pattern: p, Path: name}, k); err != nil {
			t.Fatal(err)
		}
		got, err := ReadSession(path, k)
		if err != nil || !got.Pattern.Equal(p) || (got.Path == name) == drafts {
			t.Fatal(got, err)
		}
	}
}
func TestProtectSession(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(k)
	dir := t.TempDir()
	path := filepath.Join(dir, "last-session.json")
	s := Snapshot{Pattern: p, Path: filepath.Join(dir, "groove.json")}
	if err := SaveSession(path, s, k); err != nil {
		t.Fatal(err)
	}
	good := read(t, path)
	relative := bytes.Replace(good, []byte(s.Path), []byte("groove.json"), 1)
	put(t, path, relative)
	if got, err := ReadSession(path, k); err != nil || got.Path != "" {
		t.Fatal("unsafe automatic reopen", got.Path, err)
	}
	for _, b := range [][]byte{
		[]byte("{"), []byte(`{"version":1,"tracks":[],"bpm":100}`), bytes.Repeat([]byte{' '}, maxPatternBytes+1),
		bytes.Replace(good, []byte(`"session_version":1`), []byte(`"session_version":2`), 1),
		bytes.Replace(good, []byte(`"version":2`), []byte(`"version":6`), 1),
		bytes.Replace(good, []byte(`"drafts":[]`), []byte(`"drafts":[[16,"X?"]]`), 1),
		bytes.Replace(good, []byte(`"drafts":[]`), []byte(`"drafts":[[0,"X?"],[0,"?"]]`), 1),
	} {
		put(t, path, b)
		if err := SaveSession(path, s, k); err == nil || !bytes.Equal(b, read(t, path)) {
			t.Fatalf("damaged protected session %.70s", b)
		}
	}
	other := filepath.Join(dir, "other")
	put(t, other, good)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if err := SaveSession(path, s, k); err == nil || !bytes.Equal(good, read(t, other)) {
		t.Fatal("followed local link")
	}
}
