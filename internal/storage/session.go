package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

// Snapshot stores the last valid cells alongside their unfinished text.
// A named, clean document can reopen the latest version on disk.
type Snapshot struct {
	Pattern document.Pattern
	Path    string
}

type sessionFile struct {
	Version int               `json:"session_version"`
	Pattern json.RawMessage   `json:"pattern"`
	File    *string           `json:"file"`
	Drafts  []json.RawMessage `json:"drafts"`
}

func ReadSession(path string, kit instrument.Kit) (Snapshot, error) {
	b, err := localRead(path, maxPatternBytes)
	if err != nil {
		return Snapshot{}, err
	}
	var f sessionFile
	if err = checkKeys(json.NewDecoder(bytes.NewReader(b)), "", 0); err != nil {
		return Snapshot{}, err
	}
	if err = decode(b, &f); err != nil {
		return Snapshot{}, err
	}
	if f.Version != 1 {
		return Snapshot{}, fmt.Errorf("unknown session version %d", f.Version)
	}
	if f.Drafts == nil {
		return Snapshot{}, errors.New("invalid session drafts")
	}
	p, err := parsePattern(f.Pattern, filepath.Dir(path), kit)
	if err != nil {
		return Snapshot{}, err
	}
	var seen [document.MaxTracks]bool
	for _, d := range f.Drafts {
		var tuple []json.RawMessage
		var i int
		var draft string
		if json.Unmarshal(d, &tuple) != nil || len(tuple) != 2 || json.Unmarshal(tuple[0], &i) != nil ||
			i < 0 || i >= len(p.Tracks) || seen[i] || json.Unmarshal(tuple[1], &draft) != nil ||
			utf8.RuneCountInString(draft) > document.MaxDraftRunes {
			return Snapshot{}, errors.New("invalid session draft")
		}
		seen[i] = true
		p.Tracks[i].Type(draft)
		if p.Tracks[i].Error == "" {
			return Snapshot{}, errors.New("session draft replaces playable notes")
		}
	}
	s := Snapshot{Pattern: p}
	if f.File != nil && filepath.IsAbs(*f.File) && !strings.ContainsRune(*f.File, 0) && len(f.Drafts) == 0 {
		s.Path = *f.File
	}
	return s, nil
}

func SaveSession(path string, s Snapshot, kit instrument.Kit) error {
	p, err := patternBytes(s.Pattern, kit, filepath.Dir(path))
	if err != nil {
		return err
	}
	f := sessionFile{Version: 1, Pattern: p, Drafts: []json.RawMessage{}}
	for i, t := range s.Pattern.Tracks {
		if t.Error != "" {
			if !utf8.ValidString(t.Draft) || utf8.RuneCountInString(t.Draft) > document.MaxDraftRunes {
				return errors.New("invalid session text")
			}
			if _, err := music.ParseCell(t.Draft); err == nil {
				return errors.New("expected unfinished notation")
			}
			d, err := json.Marshal([2]any{i, t.Draft})
			if err != nil {
				return err
			}
			f.Drafts = append(f.Drafts, d)
		}
	}
	if s.Path != "" && len(f.Drafts) == 0 {
		if !filepath.IsAbs(s.Path) || !utf8.ValidString(s.Path) || strings.ContainsRune(s.Path, 0) {
			return errors.New("invalid session path")
		}
		f.File = &s.Path
	}
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return replaceLocal(path, append(b, '\n'), maxPatternBytes, func() error { _, err := ReadSession(path, kit); return err })
}

// SessionWritable is a preflight for the quit question. The actual save
// repeats all destination and document checks after the user responds.
func SessionWritable(path string, kit instrument.Kit) bool {
	target, err := Destination(path, true)
	if err != nil || !writableFolder(filepath.Dir(path)) {
		return false
	}
	if !target.Exists() {
		return true
	}
	_, err = ReadSession(path, kit)
	return err == nil
}
