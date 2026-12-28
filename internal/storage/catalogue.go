package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

var ErrKitChanged = errors.New("this kit instrument changed elsewhere. Compare the changes before saving again")

// Lock a stable sibling. The destination itself changes identity each
// time a writer publishes a completed file.
func lockLibrary(path string) (*os.File, error) {
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	if info, err := lock.Stat(); err != nil || !info.Mode().IsRegular() {
		lock.Close()
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(path)+".lock")
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, err
	}
	return lock, nil
}

func Supplied() (Shelf, error) { return parseSupplied(instrument.SuppliedData()) }

func ReadSupplied(path string) (Shelf, error) {
	data, err := localRead(path, maxPatternBytes)
	if err != nil {
		return nil, err
	}
	return parseSupplied(data)
}

func parseSupplied(data []byte) (Shelf, error) {
	list, err := parseShelf(data)
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		for _, s := range m.Sounds {
			if s.File != "" {
				return nil, fmt.Errorf("%s uses a personal recording. Only synthesised sounds can be supplied with the app", m.Name)
			}
		}
	}
	return list, nil
}

// ChangeSupplied only replaces a definition the contributor has seen.
func ChangeSupplied(path string, before, next *instrument.Made) (Shelf, error) {
	return changeShelf(path, before, next, true)
}

func ReadKit(path string) (instrument.Kit, error) {
	data, err := localRead(path, maxPatternBytes)
	if err != nil {
		return nil, err
	}
	return parseKit(data)
}

func parseKit(data []byte) (instrument.Kit, error) {
	if err := checkKeys(json.NewDecoder(bytes.NewReader(data)), "", 0); err != nil {
		return nil, err
	}
	return instrument.ParseKit(data)
}

// ChangeKit receives the exact sounds that passed the six-rate checks.
// Reread under lock, preserve other families byte-for-byte, and compare
// the final decoded values with the checked snapshot before publishing.
func ChangeKit(path string, f instrument.Family, before, checked instrument.Kit) (instrument.Kit, error) {
	if len(before[f]) == 0 || len(checked[f]) == 0 {
		return nil, errors.New("missing kit instrument")
	}
	if _, err := before.WithSounds(f, checked[f]); err != nil {
		return nil, err
	}
	lock, err := lockLibrary(path)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	dst, err := Destination(path, true)
	if err != nil {
		return nil, err
	}
	data, err := localRead(path, maxPatternBytes)
	if err != nil {
		return nil, err
	}
	current, err := parseKit(data)
	if err != nil {
		return nil, err
	}
	if current.Matches(checked, f) {
		return current, nil
	}
	if !current.Matches(before, f) {
		return current, ErrKitChanged
	}
	var rows map[instrument.Family]json.RawMessage
	if err = json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	block, err := checked.FamilyJSON(f)
	if err != nil {
		return nil, err
	}
	data = bytes.Replace(data, rows[f], block, 1)
	if len(data) > maxPatternBytes {
		return nil, errors.New("the kit would exceed 1 MiB")
	}
	final, err := parseKit(data)
	if err != nil {
		return nil, err
	}
	if !final.Matches(checked, f) {
		return nil, errors.New("the written kit differs from the checked sounds")
	}
	if err = dst.Write(func(w io.Writer) error { _, err := w.Write(data); return err }); err != nil {
		return nil, err
	}
	return final, nil
}
