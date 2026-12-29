package storage

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func put(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func payload(s string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, s); return err }
}

type brokenDisk struct{}

func (brokenDisk) Write([]byte) (int, error) { return 0, syscall.EIO }

func TestAtomicFailures(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mix.wav")
	put(t, path, []byte("original"))
	target, err := Destination(path, true)
	if err != nil {
		t.Fatal(err)
	}
	failed := errors.New("cannot rename")
	failRename := func(int, string, string) error { return failed }
	for _, tc := range []struct {
		name   string
		encode func(io.Writer) error
		sync   func(*os.File) error
		rename func(int, string, string) error
		want   error
	}{
		{"write", func(w io.Writer) error { payload("partial")(w); return syscall.ENOSPC }, (*os.File).Sync, replace, syscall.ENOSPC},
		{"flush", func(w io.Writer) error {
			w.(*bufio.Writer).Reset(brokenDisk{})
			_, err := w.Write([]byte("buffered"))
			return err
		}, (*os.File).Sync, replace, syscall.EIO},
		{"sync", payload("would change"), func(*os.File) error { return syscall.ETIMEDOUT }, replace, syscall.ETIMEDOUT},
		{"rename", payload("would change"), (*os.File).Sync, failRename, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := target.write(tc.encode, tc.sync, tc.rename); !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 || string(read(t, path)) != "original" {
				t.Fatal("old data lost or temporary leaked", err, files)
			}
		})
	}
	if err := target.write(payload("ok"), func(*os.File) error { return syscall.ENOTSUP }, replace); err != nil || string(read(t, path)) != "ok" {
		t.Fatal(err)
	}
}

func TestReplacementAndLinks(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, strings.Repeat("x", 247)+".json")
	link := filepath.Join(t.TempDir(), "song.json")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Destination(link, true); err == nil {
		t.Fatal("would follow dangling link")
	}
	put(t, real, []byte("A"))
	if err := os.Chmod(real, 0444); err != nil {
		t.Fatal(err)
	}
	if _, err := Destination(link, true); !errors.Is(err, os.ErrPermission) {
		t.Fatal("read-only target", err)
	}
	if err := os.Chmod(real, 0640); err != nil {
		t.Fatal(err)
	}
	target, err := Destination(link, true)
	resolved, resolveErr := filepath.EvalSymlinks(real)
	if err != nil || resolveErr != nil || target.Path() != resolved {
		t.Fatal(target, err)
	}
	lock, err := os.Open(real)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if err := target.Write(payload("B")); !errors.Is(err, ErrBusy) || string(read(t, real)) != "A" {
		t.Fatal(err)
	}
	lock.Close()
	if err := target.Write(payload("B")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(real)
	if err != nil || info.Mode().Perm() != 0640 || string(read(t, real)) != "B" {
		t.Fatal("permissions or contents", err)
	}
	if got, err := os.Readlink(link); err != nil || got != real {
		t.Fatal("symlink replaced")
	}
	if err := target.Write(payload("stale")); !errors.Is(err, ErrChanged) || string(read(t, real)) != "B" {
		t.Fatal("stale writer", err)
	}
}

func TestReplacementFileIdentity(t *testing.T) {
	dir := t.TempDir()
	path, next := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	link, other := filepath.Join(dir, "link"), filepath.Join(dir, "other")
	if missing, err := Replacement(path); err != nil || missing != nil {
		t.Fatal("cannot approve an absent file", err)
	}
	put(t, path, []byte("first"))
	put(t, next, []byte("second"))
	for _, alias := range []string{link, other} {
		if err := os.Symlink(path, alias); err != nil {
			t.Fatal(err)
		}
	}
	version := func(name string) Target {
		t.Helper()
		file, err := Replacement(name)
		if err != nil || file == nil {
			t.Fatal(name, err)
		}
		return *file
	}
	original := version(link)
	if !original.SameVersion(version(link)) || original.SameVersion(version(other)) {
		t.Fatal("a replacement decision belongs to one name")
	}
	redirect := filepath.Join(dir, "redirect")
	if err := os.Symlink(next, redirect); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(redirect, link); err != nil {
		t.Fatal(err)
	}
	if original.SameVersion(version(link)) || !errors.Is(original.Write(payload("stale")), ErrChanged) {
		t.Fatal("accepted a redirected link")
	}
	if string(read(t, path)) != "first" || string(read(t, next)) != "second" {
		t.Fatal("changed the old or the new file")
	}
}

func TestPreservedModificationDate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "take.wav")
	stamp := time.Unix(1_730_000_000, 0)
	write := func(content string) *Target {
		t.Helper()
		put(t, path, []byte(content))
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		target, err := Replacement(path)
		if err != nil || target == nil {
			t.Fatal(err)
		}
		return target
	}
	original := write("original")
	err := original.Write(func(w io.Writer) error {
		for range 32 {
			next := write("modified")
			if changeTime(original.before) == changeTime(next.before) {
				continue
			}
			if original.SameVersion(*next) {
				t.Fatal("preserving the date and length hid a change")
			}
			return payload("stale")(w)
		}
		t.Skip("the filesystem did not distinguish the status change times")
		return nil
	})
	if !errors.Is(err, ErrChanged) || string(read(t, path)) != "modified" {
		t.Fatal("missed an in-place change during export", err)
	}
}

func TestMovedFolder(t *testing.T) {
	for _, when := range []string{"before", "during", "interrupted"} {
		t.Run("new/"+when, func(t *testing.T) { movedFolder(t, false, when) })
		t.Run("replacement/"+when, func(t *testing.T) { movedFolder(t, true, when) })
	}
}

func movedFolder(t *testing.T, existing bool, when string) {
	dir, moved := t.TempDir(), filepath.Join(t.TempDir(), "Renamed")
	move := func() {
		t.Helper()
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "take.wav")
	if existing {
		put(t, path, []byte("original"))
	}
	target, err := Destination(path, existing)
	if err != nil {
		t.Fatal(err)
	}
	if when == "before" {
		move()
	}
	err = target.Write(func(w io.Writer) error {
		if when != "before" {
			move()
		}
		if when == "interrupted" {
			return syscall.ENOSPC
		}
		return payload("mix")(w)
	})
	want := errFolderChanged
	if when == "interrupted" {
		want = syscall.ENOSPC
	}
	if !errors.Is(err, want) {
		t.Errorf("want %v, got %v", want, err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("wrote to a different folder", files, err)
	}
	count := 0
	if existing {
		count = 1
		if string(read(t, filepath.Join(moved, "take.wav"))) != "original" {
			t.Fatal("changed the original")
		}
	}
	if files, err := os.ReadDir(moved); err != nil || len(files) != count {
		t.Fatal("temporary file left behind", files, err)
	}
}

func TestTwoWriters(t *testing.T) {
	t.Run("new", func(t *testing.T) { twoWriters(t, false) })
	t.Run("replacement", func(t *testing.T) { twoWriters(t, true) })
}

func twoWriters(t *testing.T, replace bool) {
	path := filepath.Join(t.TempDir(), "file.mid")
	if replace {
		put(t, path, []byte("old"))
	}
	target, err := Destination(path, replace)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wins := make(chan string, 2)
	for _, data := range []string{strings.Repeat("A", 200000), strings.Repeat("b", 400000)} {
		wg.Go(func() {
			err := target.Write(payload(data))
			if err == nil {
				wins <- data
				return
			}
			if replace && !errors.Is(err, ErrChanged) && !errors.Is(err, ErrBusy) {
				t.Error(err)
			}
			if !replace && !errors.Is(err, os.ErrExist) {
				t.Errorf("expected a name conflict, got %v", err)
			}
		})
	}
	wg.Wait()
	if len(wins) != 1 || string(read(t, path)) != <-wins {
		t.Fatal("did not preserve the winning writer")
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Fatal("expected only the finished file", files, err)
	}
}

func TestMeaningOnDisk(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(k)
	p.Tracks[0].ID = 19
	p.Tracks[2].Type("?")
	dir := t.TempDir()
	path := filepath.Join(dir, "A\nb\u202e.json")
	if Display(filepath.Base(path)) != "A�b�.json" || Display("a\u061cb\u200dc") != "a�b\u200dc" {
		t.Fatal("unsafe or over-sanitised label")
	}
	b, err := patternBytes(p, k, dir)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want error) {
		t.Helper()
		target, err := Destination(path, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := target.CheckPattern(p, k); !errors.Is(err, want) {
			t.Fatal(err, want)
		}
	}
	check(nil)
	put(t, path, append([]byte("\n  "), b...))
	check(nil)
	for _, bad := range [][]byte{bytes.Replace(b, []byte(`"bpm": 100`), []byte(`"bpm": 99`), 1), []byte("{"), []byte(`{"version":50}`)} {
		put(t, path, bad)
		check(ErrChanged)
		if !bytes.Equal(bad, read(t, path)) {
			t.Fatal("comparison wrote data")
		}
	}
}

func TestReadLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "regular")
	put(t, path, make([]byte, maxPatternBytes))
	if b, err := ReadRegular(path, maxPatternBytes); err != nil || len(b) != maxPatternBytes {
		t.Fatal(err)
	}
	if _, err := ReadRegular(path, maxPatternBytes-1); err == nil {
		t.Fatal("accepted oversized file")
	}
	if _, err := ReadRegular(dir, maxPatternBytes); err == nil {
		t.Fatal("accepted directory")
	}
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRegular(pipe, maxPatternBytes); err == nil {
		t.Fatal("accepted a pipe")
	}
}
