package storage

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

const (
	recoveryName = "recovery.json"
	fallbackName = "recovery-session.json"
	lockName     = "recovery.lock"
)

var ErrOtherWindow = errors.New("another Syzygo window is keeping the next session and recovery copy")

// Recovery is owned by a single file worker for the lifetime of one window.
// held is the last copy known to belong to this window. A file supplied by
// another program is neither overwritten nor removed.
type Recovery struct {
	dir, path string
	lock      *os.File
	kit       instrument.Kit
	held      *document.Pattern
}

func (r *Recovery) Close() error {
	if r == nil || r.lock == nil {
		return nil
	}
	err := r.lock.Close()
	r.lock = nil
	return err
}
func (r *Recovery) Available() bool { return r != nil && r.lock != nil && r.path != "" }
func (r *Recovery) Owner() bool     { return r != nil && r.lock != nil }

// Reserved protects all three names even while the lock belongs to a
// different process. Follow existing aliases, including a symlinked folder.
func Reserved(dir, path string) bool {
	if dir == "" || path == "" {
		return false
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	matches := func(name string) bool {
		for _, n := range []string{recoveryName, fallbackName, lockName} {
			if strings.EqualFold(name, n) {
				return true
			}
		}
		return false
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err == nil && strings.EqualFold(parent, root) && matches(filepath.Base(path)) {
		return true
	}
	real, err := RealPath(path)
	return err == nil && strings.EqualFold(filepath.Dir(real), root) && matches(filepath.Base(real))
}

// ClaimRecovery returns an open lock even when both copy names are blocked.
// That window can still write a normal session. A second window cannot.
func ClaimRecovery(dir string, kit instrument.Kit) (*Recovery, *document.Pattern, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, nil, err
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, nil, err
	}
	lock, err := os.OpenFile(filepath.Join(root, lockName), os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, nil, err
	}
	if info, err := lock.Stat(); err != nil || !info.Mode().IsRegular() {
		lock.Close()
		return nil, nil, errors.New("recovery lock is not a regular file")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil, ErrOtherWindow
		}
		return nil, nil, err
	}
	r := &Recovery{dir: root, lock: lock, kit: kit}
	primary, fallback := filepath.Join(root, recoveryName), filepath.Join(root, fallbackName)
	if _, err := os.Lstat(primary); errors.Is(err, os.ErrNotExist) {
		if info, err := os.Lstat(fallback); err == nil && info.Mode().IsRegular() {
			if err := moveAside(fallback, primary); err != nil {
				return r, nil, fmt.Errorf("could not adopt the waiting recovery copy: %w", err)
			}
		}
	}
	warning := r.inspect(primary)
	if r.path == "" {
		secondary := r.inspect(fallback)
		if r.path != "" {
			warning = fmt.Errorf("primary recovery file was left alone. Using %s instead", fallbackName)
		}
		if secondary != nil {
			warning = errors.Join(warning, secondary)
		}
	}
	return r, r.held, warning
}

func (r *Recovery) inspect(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		r.path = path
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular recovery file", filepath.Base(path))
	}
	p, err := Load(path, r.kit)
	if err == nil {
		r.held = &p
		r.path = path
		return nil
	}
	for i := 1; i <= 99; i++ {
		name := "recovery-kept.json"
		if i > 1 {
			name = fmt.Sprintf("recovery-kept-%d.json", i)
		}
		e := moveAside(path, filepath.Join(r.dir, name))
		if errors.Is(e, os.ErrExist) {
			continue
		}
		if e != nil {
			break
		}
		r.path = path
		return fmt.Errorf("unreadable recovery copy kept as %s: %w", name, err)
	}
	return fmt.Errorf("cannot keep %s under another name: %w", filepath.Base(path), err)
}

// Create the new name exclusively before releasing the old one.
func moveAside(from, to string) error {
	if err := os.Link(from, to); err != nil {
		return err
	}
	return os.Remove(from)
}

// Keep atomically updates the playable copy, or retires a verified copy on
// save, undo and discard. The recovery file contains no unfinished text.
func (r *Recovery) Keep(p *document.Pattern) error {
	if !r.Available() {
		return errors.New("no writable recovery location")
	}
	if p == nil && r.held == nil {
		return nil
	}
	if fi, err := os.Lstat(r.path); err == nil && !fi.Mode().IsRegular() {
		return ErrChanged
	}
	target, err := Destination(r.path, true)
	if err != nil {
		return err
	}
	if target.Exists() {
		if r.held == nil {
			return ErrChanged
		}
		if err := target.CheckPattern(*r.held, r.kit); err != nil {
			return err
		}
	}
	if p == nil {
		if target.Exists() {
			if err := os.Remove(r.path); err != nil {
				return err
			}
		}
		r.held = nil
		return nil
	}
	if target.Exists() && r.held != nil && r.held.SameNotes(*p) {
		return nil
	}
	if err := target.Write(func(w io.Writer) error { return WritePattern(w, *p, r.kit, r.dir) }); err != nil {
		return err
	}
	copy := *p
	r.held = &copy
	return nil
}

// Current checks the actual bytes, including a copy which has become
// read-only since it was written. A cached match alone is insufficient.
func (r *Recovery) Current(p document.Pattern) bool {
	if !r.Available() || r.held == nil || !r.held.SameNotes(p) {
		return false
	}
	info, err := os.Lstat(r.path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	loaded, err := Load(r.path, r.kit)
	return err == nil && loaded.SameNotes(p)
}

// CanKeep checks the same ownership and content rules as Keep without
// changing either file. A newly arrived file is never ours to replace.
func (r *Recovery) CanKeep(p document.Pattern) bool {
	if !r.Available() {
		return false
	}
	if r.Current(p) {
		return true
	}
	target, err := Destination(r.path, true)
	if err != nil || !writableFolder(r.dir) {
		return false
	}
	return !target.Exists() || r.held != nil && r.Current(*r.held)
}
