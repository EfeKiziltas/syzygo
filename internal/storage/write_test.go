package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteNew(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pattern.wav")
	simulated := errors.New("write interrupted")
	err := WriteNew(path, func(w io.Writer) error {
		if _, err := w.Write([]byte("incomplete")); err != nil {
			return err
		}
		return simulated
	})
	if !errors.Is(err, simulated) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	write := func(w io.Writer) error { _, err := io.WriteString(w, "complete"); return err }
	if err = WriteNew(path, write); err != nil {
		t.Fatal(err)
	}
	if err = WriteNew(path, write); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	second := filepath.Join(dir, "other.wav")
	err = WriteNew(second, func(w io.Writer) error {
		if err := os.WriteFile(second, []byte("concurrent"), 0600); err != nil {
			return err
		}
		return write(w)
	})
	if !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(second); err != nil || string(b) != "concurrent" {
		t.Fatal(string(b), err)
	}
}

func TestMoveNew(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "recovery.json")
	dst := filepath.Join(dir, "drum\nkit.json")
	put(t, src, []byte("work"))
	if err := os.Symlink("missing.json", dst); err != nil {
		t.Fatal(err)
	}
	if err := moveNew(src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("moved onto a dangling link: %v", err)
	} else if !strings.Contains(err.Error(), "drum�kit.json") || strings.Contains(err.Error(), dir) {
		t.Fatal("wanted only the display name of the destination", err)
	}
	if target, err := os.Readlink(dst); err != nil || target != "missing.json" || string(read(t, src)) != "work" {
		t.Fatal("lost the original or the link", target, err)
	}
	next := filepath.Join(dir, "recovery-kept-2.json")
	if err := moveNew(src, next); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(src); !errors.Is(err, os.ErrNotExist) || string(read(t, next)) != "work" {
		t.Fatalf("did not move the copy: %v", err)
	}
}
