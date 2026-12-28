package storage

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func shaker(t *testing.T) *instrument.Made {
	t.Helper()
	var f madeFile
	if err := decode([]byte(oldShaker), &f); err != nil {
		t.Fatal(err)
	}
	m, err := f.definition()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestShelfChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user", "instruments.json")
	m := shaker(t)
	one, err := ChangeShelf(path, nil, m)
	if err != nil || len(one) != 1 || one[0] == m || !one[0].Equal(m) || !bytes.Contains(read(t, path), []byte(`"version": 1`)) {
		t.Fatal(one, err)
	}
	copy := one[0].Independent()
	if err = copy.Sounds[0].SetStroke("hat_pedal"); err != nil {
		t.Fatal(err)
	}
	copy.Name = "Chick"
	copy.Sounds[0].File = filepath.Join(t.TempDir(), "drum.wav")
	if _, err := ChangeShelf(path, nil, copy); err != nil {
		t.Fatal(err)
	}
	// Another window with an old view may edit Shaker without losing Chick.
	now := m.Independent()
	now.Sounds[0].Knobs.Body = .25
	two, err := ChangeShelf(path, one[0], now)
	if err != nil || len(two) != 2 || !two[1].Equal(copy) || !bytes.Contains(read(t, path), []byte(`"version": 2`)) {
		t.Fatal(err, two)
	}
	before := read(t, path)
	for _, pair := range [][2]*instrument.Made{{one[0], m}, {one[0], nil}, {nil, copy}} {
		refreshed, err := ChangeShelf(path, pair[0], pair[1])
		if !errors.Is(err, ErrShelfChanged) || len(refreshed) != 2 || !refreshed[0].Equal(now) || !bytes.Equal(before, read(t, path)) {
			t.Fatal("stale edit", err)
		}
	}
	if _, err := ChangeShelf(path, two[1], nil); err != nil {
		t.Fatal(err)
	}
	next, err := ChangeShelf(path, two[0], m)
	if err != nil || len(next) != 1 || !bytes.Contains(read(t, path), []byte(`"version": 1`)) {
		t.Fatal(err)
	}
	empty, err := ChangeShelf(path, next[0], nil)
	if err != nil || len(empty) != 0 || !bytes.Contains(read(t, path), []byte(`"instruments": []`)) {
		t.Fatal(err)
	}
	if !m.Equal(shaker(t)) || !two[0].Equal(now) || !copy.Equal(two[1]) {
		t.Fatal("pattern or earlier shelf mutated")
	}
}

func TestShelfSafety(t *testing.T) {
	path := filepath.Join(t.TempDir(), "instruments.json")
	m := shaker(t)
	known, err := ChangeShelf(path, nil, m)
	if err != nil {
		t.Fatal(err)
	}
	good := read(t, path)
	lock, err := os.OpenFile(path+".lock", os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeShelf(path, known[0], nil); !errors.Is(err, ErrBusy) || !bytes.Equal(good, read(t, path)) {
		t.Fatal("busy", err)
	}
	lock.Close()
	for _, raw := range []string{"{", `{"version":3,"instruments":[]}`, `{"version":2}`, strings.Repeat("x", maxPatternBytes+1),
		`{"version":1,"instruments":[` + oldShaker + "," + strings.Replace(oldShaker, "Shaker", " Shaker ", 1) + "]}",
		`{"version":2,"instruments":[` + strings.Replace(oldShaker, `"kind"`, `"file":"a.wav","kind"`, 1) + "]}",
		`{"version":2,"instruments":[` + strings.Replace(oldShaker, "0.75", "7.5", 1) + "]}"} {
		put(t, path, []byte(raw))
		if _, err := ChangeShelf(path, nil, m); err == nil || string(read(t, path)) != raw {
			t.Fatal("changed invalid list")
		}
	}
	put(t, path, good)
	for _, name := range []string{"a.wav", "/" + strings.Repeat("a", maxPatternBytes)} {
		q := m.Independent()
		q.Name = "Next"
		q.Sounds[0].File = name
		if _, err := ChangeShelf(path, nil, q); err == nil || !bytes.Equal(good, read(t, path)) {
			t.Fatal("overwrote good list")
		}
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeShelf(path, known[0], nil); err == nil || !bytes.Equal(good, read(t, path)) {
		t.Fatal("lost read-only shelf")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeShelf(path, known[0], nil); err != nil {
		t.Fatal("fresh retry", err)
	}
}
