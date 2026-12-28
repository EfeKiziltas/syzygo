// Package storage handles file safety separately from encoding.
package storage

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// WriteNew publishes only a completed file. A hard link is atomic and
// fails if another writer won the name, including a dangling symbolic link.
// Until explicit replacement is implemented, exports never overwrite files.
func WriteNew(path string, encode func(io.Writer) error) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), os.ErrExist)
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".syzygo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	w := bufio.NewWriterSize(f, 64*1024)
	if err = encode(w); err == nil {
		err = w.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(f.Name(), path)
}
