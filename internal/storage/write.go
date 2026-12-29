// Package storage handles file safety separately from encoding.
package storage

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

var ErrChanged = errors.New("the file has changed on disk. Use Save As to choose another name")
var ErrBusy = errors.New("another window is writing this file. Try again in a moment")
var errFolderChanged = errors.New("the destination folder has moved or changed. Choose the folder again")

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
	path, real     string
	folder, before os.FileInfo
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
	folder, err := os.Stat(filepath.Dir(real))
	if err != nil {
		return Target{}, err
	}
	t := Target{path: path, real: real, folder: folder}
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

// SameVersion requires the selected name, folder and resolved file.
// Choosing another link to the same file needs a fresh confirmation.
func (t Target) SameVersion(approved Target) bool {
	return t.Exists() && t.path == approved.path && t.real == approved.real &&
		os.SameFile(t.folder, approved.folder) && SameFileVersion(t.before, approved.before)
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
	return moveNewAt(unix.AT_FDCWD, from, to)
}

func moveNewAt(dir int, from, to string) error {
	err := renameExclusive(dir, from, to)
	if err == nil {
		return nil
	}
	if err == syscall.ENOSYS || err == syscall.EINVAL || err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
		// Older kernels and some volumes only offer atomic create via link.
		err = unix.Linkat(dir, from, dir, to, 0)
		if err == nil {
			return unix.Unlinkat(dir, from, 0)
		}
	}
	name := Display(filepath.Base(to))
	if err == syscall.ENOTSUP || err == syscall.EOPNOTSUPP {
		return fmt.Errorf("cannot safely create %s here. Choose another drive: %w", name, err)
	}
	return fmt.Errorf("create %s: %w", name, err)
}

func (t Target) Write(encode func(io.Writer) error) error {
	return t.write(encode, (*os.File).Sync, replace)
}

func replace(dir int, from, to string) error {
	return unix.Renameat(dir, from, dir, to)
}

func (t Target) checkFolder(info os.FileInfo, err error) error {
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && !os.SameFile(info, t.folder) {
		return errFolderChanged
	}
	return err
}

func (t Target) write(encode func(io.Writer) error, sync func(*os.File) error, rename func(int, string, string) error) error {
	// Finder can move a folder during a long export. Create, publish and
	// clean up relative to the same open folder, even if its name is reused.
	parent := filepath.Dir(t.real)
	folder, err := os.OpenFile(parent, folderFlags, 0)
	if err != nil {
		return t.checkFolder(nil, err)
	}
	defer folder.Close()
	if err := t.checkFolder(folder.Stat()); err != nil {
		return err
	}
	dir := int(folder.Fd())
	tmp := ".syzygo-" + rand.Text()
	fd, err := unix.Openat(dir, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return fmt.Errorf("create %s: %w", Display(filepath.Base(t.path)), err)
	}
	defer unix.Unlinkat(dir, tmp, 0)
	f := os.NewFile(uintptr(fd), t.real)
	defer f.Close()
	if err = t.writeContents(f, encode, sync); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err := t.checkFolder(os.Stat(parent)); err != nil {
		return err
	}
	current, err := RealPath(t.path)
	if err != nil || current != t.real {
		return ErrChanged
	}
	name := filepath.Base(t.real)
	if t.before == nil {
		return moveNewAt(dir, tmp, name)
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
	if err = rename(dir, tmp, name); err != nil {
		return fmt.Errorf("replace %s: %w", Display(filepath.Base(t.path)), err)
	}
	return nil
}

func (t Target) writeContents(f *os.File, encode func(io.Writer) error, sync func(*os.File) error) error {
	w := bufio.NewWriterSize(f, 64*1024)
	err := encode(w)
	if err == nil {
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
	return nil
}
