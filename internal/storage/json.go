package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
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
		if name != "own_bpm" && name != "limb" && name != "file" {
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
		_, err = d.Token()
	case json.Delim('['):
		for d.More() {
			if err := checkKeys(d, "", depth+1); err != nil {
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
