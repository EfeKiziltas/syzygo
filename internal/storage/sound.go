package storage

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// With no pattern folder (for example on the instrument shelf) paths
// must be absolute. Never infer a different folder from the working directory.
func samplePath(written, folder string) (string, error) {
	if !utf8.ValidString(written) || strings.ContainsRune(written, 0) {
		return "", errors.New("a sound path must be UTF-8 text without a null character")
	}
	if filepath.IsAbs(written) {
		return written, nil
	}
	if !filepath.IsAbs(folder) {
		return "", errors.New("a sound path must be absolute without a pattern folder")
	}
	if written == "" || written == "." || strings.HasPrefix(written, "./") {
		return "", errors.New("expected a file inside the pattern folder")
	}
	for part := range strings.SplitSeq(written, "/") {
		if part == ".." {
			return "", fmt.Errorf("sound path %q cannot leave the pattern folder", written)
		}
	}
	return filepath.Join(folder, filepath.FromSlash(written)), nil
}

func writtenSample(path, folder string) (string, error) {
	if _, err := samplePath(path, ""); err != nil {
		return "", err
	}
	// A path with a symlink followed by .. may have a different meaning
	// when cleaned. Leave it absolute.
	if filepath.IsAbs(folder) && filepath.Clean(path) == path {
		if rel, err := filepath.Rel(folder, path); err == nil && rel != "." && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel), nil
		}
	}
	return path, nil
}

type choice struct {
	Builtin *int    `json:"builtin,omitempty"`
	File    *string `json:"file,omitempty"`
	At      *fileAt `json:"file_at,omitempty"`
}
type fileAt struct {
	Variant *int   `json:"variant"`
	File    string `json:"file"`
}

func (c *choice) selection(folder string) (slot int, path string, err error) {
	if c == nil {
		return 0, "", nil
	}
	switch {
	case c.Builtin != nil && c.File == nil && c.At == nil:
		return *c.Builtin, "", nil
	case c.File != nil && c.Builtin == nil && c.At == nil:
		path = *c.File
	case c.At != nil && c.At.Variant != nil && c.File == nil && c.Builtin == nil:
		slot, path = *c.At.Variant, c.At.File
	default:
		return 0, "", errors.New("sound needs exactly one built-in slot, file or file at a slot")
	}
	path, err = samplePath(path, folder)
	return
}

func soundChoice(slot int, path, folder string) (*choice, error) {
	if path == "" {
		return &choice{Builtin: &slot}, nil
	}
	file, err := writtenSample(path, folder)
	if err != nil {
		return nil, err
	}
	if slot == 0 {
		return &choice{File: &file}, nil
	}
	return &choice{At: &fileAt{Variant: &slot, File: file}}, nil
}
