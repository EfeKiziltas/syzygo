package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// DataDir is deliberately independent of the Rust application's home.
func DataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Syzygo"), nil
}

// Local state never follows a link to a user's document or another app.
func localRead(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular local file", Display(filepath.Base(path)))
	}
	data, err := ReadRegular(path, limit)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) || !validEscapes(data) || !json.Valid(data) {
		return nil, errors.New("invalid UTF-8 JSON")
	}
	return data, nil
}

// Recheck the file immediately before publishing. The destination keeps
// the same identity and date from before validation through the rename.
func replaceLocal(path string, b []byte, limit int, validate func() error) error {
	if len(b) > limit {
		return fmt.Errorf("%s exceeds %d bytes", Display(filepath.Base(path)), limit)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	target, err := Destination(path, true)
	if err != nil {
		return err
	}
	if target.Exists() {
		if err := validate(); err != nil {
			return err
		}
	}
	return target.Write(func(w io.Writer) error { _, err := io.Copy(w, bytes.NewReader(b)); return err })
}

func writableFolder(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir() && info.Mode().Perm()&0222 != 0
}
