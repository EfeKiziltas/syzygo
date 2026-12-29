package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// SameFileVersion compares snapshots from os.Stat or os.Lstat. The
// status change time can reveal an in-place edit even when a copy
// preserves the old modification date. Two missing files compare equal
// so the recording cache can also remember a failed lookup.
func SameFileVersion(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.Size() == b.Size() && a.Mode() == b.Mode() &&
		a.ModTime().Equal(b.ModTime()) && changeTime(a) == changeTime(b)
}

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
	// Allocate once, using the checked file size, even for a 50 MiB WAV.
	// Reject a moving target instead of returning a partial document.
	b := make([]byte, info.Size()+1)
	n, err := io.ReadFull(f, b)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, err
	}
	if int64(n) != info.Size() {
		return nil, ErrChanged
	}
	return b[:n], nil
}
