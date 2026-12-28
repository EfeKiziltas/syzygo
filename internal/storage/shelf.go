package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// Shelf holds independent, immutable definitions. Each use in a pattern
// starts an independent copy. Loading the shelf never links pattern edits.
type Shelf []*instrument.Made

func (s Shelf) Named(name string) *instrument.Made {
	for _, m := range s {
		if m.Name == name {
			return m
		}
	}
	return nil
}

type listFile struct {
	Version     int        `json:"version"`
	Instruments []madeFile `json:"instruments"`
}

func ReadShelf(path string) (Shelf, error) {
	if path == "" {
		return nil, errors.New("no folder is available for my instruments")
	}
	data, err := localRead(path, maxPatternBytes)
	if errors.Is(err, os.ErrNotExist) {
		return Shelf{}, nil
	}
	if err != nil {
		return nil, err
	}
	return parseShelf(data)
}

func parseShelf(data []byte) (Shelf, error) {
	var version struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &version); err != nil {
		return nil, err
	}
	if version.Version != 1 && version.Version != 2 {
		return nil, fmt.Errorf("unknown instrument list version %d", version.Version)
	}
	if err := checkKeys(json.NewDecoder(bytes.NewReader(data)), "", 0); err != nil {
		return nil, err
	}
	var f listFile
	if err := decode(data, &f); err != nil {
		return nil, err
	}
	if f.Instruments == nil {
		return nil, errors.New("missing instruments list")
	}
	s := make(Shelf, 0, len(f.Instruments))
	names := make(map[string]bool)
	for i, def := range f.Instruments {
		m, err := def.definition()
		if err != nil {
			return nil, fmt.Errorf("instrument %d: %w", i+1, err)
		}
		if names[m.Name] {
			return nil, fmt.Errorf("two instruments are called %s", m.Name)
		}
		names[m.Name] = true
		m, err = locate(m, "")
		if err != nil {
			return nil, err
		}
		s = append(s, m)
	}
	return s, nil
}

func shelfBytes(list Shelf) ([]byte, error) {
	f := listFile{Version: 1, Instruments: make([]madeFile, len(list))}
	for i, m := range list {
		saved, err := saveMade(m, "")
		if err != nil {
			return nil, err
		}
		if m.NeedsNewFormat() {
			f.Version = 2
		}
		f.Instruments[i] = saved
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(b)+1 > maxPatternBytes {
		return nil, errors.New("my instruments would exceed 1 MiB")
	}
	return append(b, '\n'), nil
}

var ErrShelfChanged = errors.New("the saved instrument changed elsewhere. Review the current list before trying again")

// ChangeShelf rereads under a separate lock spanning the atomic rename.
// before is the exact definition shown when confirming a replacement or
// removal, or nil to add a new name. A nil next requests removal.
func ChangeShelf(path string, before, next *instrument.Made) (Shelf, error) {
	return changeShelf(path, before, next, false)
}

func changeShelf(path string, before, next *instrument.Made, supplied bool) (Shelf, error) {
	if path == "" || before == nil && next == nil {
		return nil, errors.New("no instrument destination")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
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
	read := ReadShelf
	if supplied {
		read = ReadSupplied
	}
	list, err := read(path)
	if err != nil {
		return nil, err
	}
	var name string
	if next != nil {
		next = next.Independent()
		if err = next.Finish(); err != nil {
			return nil, err
		}
		name = next.Name
	} else {
		name = before.Name
	}
	known := list.Named(name)
	if !known.Equal(before) {
		return list, ErrShelfChanged
	}
	switch {
	case known == nil:
		list = append(list, next)
	case next == nil:
		i := slices.Index(list, known)
		list = slices.Delete(list, i, i+1)
	default:
		list[slices.Index(list, known)] = next
	}
	b, err := shelfBytes(list)
	if err != nil {
		return nil, err
	}
	if supplied {
		written, err := parseSupplied(b)
		if err != nil {
			return nil, err
		}
		if !written.Named(name).Equal(next) {
			return nil, errors.New("the written instrument differs from the checked instrument")
		}
	}
	if err = dst.Write(func(w io.Writer) error { _, err := io.Copy(w, bytes.NewReader(b)); return err }); err != nil {
		return nil, err
	}
	return list, nil
}
