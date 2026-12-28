package storage

import (
	"errors"
	"io"
	"os"
	"path/filepath"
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
