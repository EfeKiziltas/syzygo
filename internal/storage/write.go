// Package storage handles file safety separately from encoding.
package storage

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

var ErrChanged = errors.New("the file has changed on disk. Use Save As to choose another name")
var ErrBusy = errors.New("another window is writing this file. Try again in a moment")

// RealPath follows the final link only if its target exists. A newly named
// file still resolves the parent, so relative sounds use the right folder.
func RealPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err = os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		dir, err := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, filepath.Base(path)), nil
	}
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%s is a dangling symbolic link", Display(filepath.Base(path)))
	}
	return resolved, err
}

// Target remembers the file selected before work began. A long export
// cannot silently replace a new arrival or a different link target.
type Target struct {
	path, real string
	before     os.FileInfo
}

func Destination(path string, replace bool) (Target, error) {
	if !replace {
		if _, err := os.Lstat(path); err == nil {
			return Target{}, fmt.Errorf("%s: %w", Display(filepath.Base(path)), os.ErrExist)
		} else if !errors.Is(err, os.ErrNotExist) {
			return Target{}, err
		}
	}
	real, err := RealPath(path)
	if err != nil {
		return Target{}, err
	}
	t := Target{path: path, real: real}
	info, err := os.Lstat(real)
	if errors.Is(err, os.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return Target{}, err
	}
	if !replace {
		return Target{}, os.ErrExist
	}
	if !info.Mode().IsRegular() {
		return Target{}, errors.New("choose a regular file")
	}
	if info.Mode().Perm()&0222 == 0 {
		return Target{}, fmt.Errorf("%s is read-only: %w", Display(filepath.Base(path)), os.ErrPermission)
	}
	t.before = info
	return t, nil
}

func (t Target) Path() string { return t.real }
func (t Target) Exists() bool { return t.before != nil }

// Replacement captures the existing file when a name is confirmed or
// offered for replacement. No file means no permission to overwrite.
func Replacement(path string) (*Target, error) {
	t, err := Destination(path, true)
	if err != nil || !t.Exists() {
		return nil, err
	}
	return &t, nil
}

// SameVersion requires both the selected name and the resolved file.
// Choosing another link to the same file needs a fresh confirmation.
func (t Target) SameVersion(approved Target) bool {
	return t.Exists() && t.path == approved.path && t.real == approved.real &&
		SameFileVersion(t.before, approved.before)
}

// WriteNew never replaces an existing name, including a dangling link.
func WriteNew(path string, encode func(io.Writer) error) error {
	t, err := Destination(path, false)
	if err != nil {
		return err
	}
	return t.Write(encode)
}

// moveNew publishes a complete file under an unused name. A removable
// drive may support exclusive rename without supporting hard links.
// Never fall back to a check followed by an unconditional rename.
func moveNew(from, to string) error {
	err := renameExclusive(from, to)
	if err == nil {
		return nil
	}
	if err == syscall.ENOSYS || err == syscall.EINVAL || err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
		// Older kernels and some volumes only offer atomic create via link.
		err = os.Link(from, to)
		if err == nil {
			return os.Remove(from)
		}
		if link, ok := err.(*os.LinkError); ok {
			err = link.Err
		}
	}
	name := Display(filepath.Base(to))
	if err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
		return fmt.Errorf("cannot safely create %s here. Choose another drive: %w", name, err)
	}
	return fmt.Errorf("create %s: %w", name, err)
}

func (t Target) Write(encode func(io.Writer) error) error {
	return t.write(encode, (*os.File).Sync, os.Rename)
}

func (t Target) write(encode func(io.Writer) error, sync func(*os.File) error, rename func(string, string) error) error {
	f, err := os.CreateTemp(filepath.Dir(t.real), ".syzygo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	w := bufio.NewWriterSize(f, 64*1024)
	if err = encode(w); err == nil {
		err = w.Flush()
	}
	if err == nil {
		err = sync(f)
		// Some devices do not implement sync. Keep reported I/O errors,
		// timeouts, disk-full and quota errors visible to the caller.
		if errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS) {
			err = nil
		}
	}
	if err == nil && t.before != nil {
		err = f.Chmod(t.before.Mode().Perm())
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", Display(filepath.Base(t.path)), err)
	}
	if err = f.Close(); err != nil {
		return err
	}
	current, err := RealPath(t.path)
	if err != nil || current != t.real {
		return ErrChanged
	}
	if t.before == nil {
		return moveNew(f.Name(), t.real)
	}
	lock, err := os.OpenFile(t.real, os.O_WRONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrBusy
		}
		return err
	}
	info, err := os.Lstat(t.real)
	if err != nil || !SameFileVersion(info, t.before) {
		return ErrChanged
	}
	return rename(f.Name(), t.real)
}
