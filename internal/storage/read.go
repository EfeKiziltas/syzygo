package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// ReadRegular checks the path and the opened file, then bounds the actual
// read. A pipe or directory cannot hold up an import or a file comparison.
func ReadRegular(path string, limit int64) ([]byte, error) {
	check := func(info os.FileInfo) error {
		if !info.Mode().IsRegular() {
			return errors.New("expected a regular file")
		}
		if info.Mode().Perm()&0444 == 0 {
			return os.ErrPermission
		}
		if info.Size() > limit {
			return fmt.Errorf("file exceeds %d bytes", limit)
		}
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if err = check(info); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if err = check(info); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("file exceeds %d bytes", limit)
	}
	return b, err
}
