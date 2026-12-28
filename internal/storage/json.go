package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/EfeKiziltas/syzygo/internal/music"
)

func decode(b []byte, to any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(to)
}

// encoding/json normally accepts duplicate keys, case variants and null
// for integers. The reference rejects all three. Check before decoding.
func checkKeys(d *json.Decoder, name string, depth int) error {
	if depth > 14 {
		return fmt.Errorf("unexpected nesting in pattern")
	}
	tok, err := d.Token()
	if err != nil {
		return err
	}
	switch tok {
	case nil:
		switch name {
		case "own_bpm", "limb", "file", "instrument_copy", "articulation", "midi_key":
		default:
			return fmt.Errorf("unexpected null in %q", name)
		}
	case json.Delim('{'):
		seen := map[string]bool{}
		for d.More() {
			token, err := d.Token()
			if err != nil {
				return err
			}
			key := token.(string)
			if seen[key] || key != strings.ToLower(key) {
				return fmt.Errorf("unexpected or repeated field %q", key)
			}
			seen[key] = true
			if err := checkKeys(d, key, depth+1); err != nil {
				return err
			}
		}
		if name == "sound" && len(seen) != 1 {
			return fmt.Errorf("select one source for the sound")
		}
		_, err = d.Token()
	case json.Delim('['):
		for i := 1; d.More(); i++ {
			if err := checkKeys(d, "", depth+1); err != nil {
				if name == "tracks" {
					return fmt.Errorf("track %d: %w", i, err)
				}
				return err
			}
		}
		_, err = d.Token()
	}
	return err
}

type grid music.Grid
type tupletFile struct {
	Tuplet struct {
		Strokes int `json:"strokes"`
		Beats   int `json:"beats"`
	} `json:"tuplet"`
}

var rates = [...]string{"", "quarter", "eighth", "eighth_triplet", "sixteenth"}

func (g grid) MarshalJSON() ([]byte, error) {
	if !music.Grid(g).Valid() {
		return nil, fmt.Errorf("invalid step duration")
	}
	if !g.Tuplet {
		return json.Marshal(rates[g.Steps])
	}
	var file tupletFile
	file.Tuplet.Strokes, file.Tuplet.Beats = g.Steps, g.Beats
	return json.Marshal(file)
}

func (g *grid) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var name string
		if err := json.Unmarshal(data, &name); err != nil {
			return err
		}
		for i := 1; i < len(rates); i++ {
			if name == rates[i] {
				*g = grid{Steps: i, Beats: 1}
				return nil
			}
		}
		return fmt.Errorf("unknown step duration %q", name)
	}
	var file tupletFile
	if err := decode(data, &file); err != nil {
		return err
	}
	*g = grid{Steps: file.Tuplet.Strokes, Beats: file.Tuplet.Beats, Tuplet: true}
	return nil
}

type trackFiles []trackFile

func (list *trackFiles) UnmarshalJSON(b []byte) error {
	var rows []json.RawMessage
	if err := json.Unmarshal(b, &rows); err != nil {
		return err
	}
	if len(rows) > music.MaxTracks {
		return fmt.Errorf("a pattern can have up to %d tracks", music.MaxTracks)
	}
	*list = make(trackFiles, len(rows))
	for i, raw := range rows {
		if err := decode(raw, &(*list)[i]); err != nil {
			return fmt.Errorf("track %d: %w", i+1, err)
		}
	}
	return nil
}

// encoding/json replaces an unmatched escaped surrogate with U+FFFD.
// Reject it before a filename or instrument name can silently change.
func validEscapes(b []byte) bool {
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\\')
		if i < 0 || len(b)-i < 2 {
			return true
		}
		b = b[i+1:]
		if b[0] != 'u' {
			b = b[1:]
			continue
		}
		if len(b) < 5 {
			return false
		}
		code, err := strconv.ParseUint(string(b[1:5]), 16, 16)
		if err != nil {
			return false
		}
		b = b[5:]
		if code < 0xd800 || code > 0xdfff {
			continue
		}
		if code >= 0xdc00 || len(b) < 6 || string(b[:2]) != `\u` {
			return false
		}
		low, err := strconv.ParseUint(string(b[2:6]), 16, 16)
		if err != nil || low < 0xdc00 || low > 0xdfff {
			return false
		}
		b = b[6:]
	}
	return true
}
