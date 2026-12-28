package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"unicode/utf8"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

const maxPatternBytes = 1 << 20

type patternFile struct {
	Version int `json:"version"`
	BPM     int `json:"bpm"`
	StripFile
	Tracks trackFiles `json:"tracks"`
}

type trackFile struct {
	Instrument json.RawMessage `json:"instrument"`
	Copy       *uint64         `json:"instrument_copy,omitempty"`
	Cell       string          `json:"cell"`
	Step       grid            `json:"step"`
	BPM        *int            `json:"own_bpm"`
	Sound      *choice         `json:"sound,omitempty"`
	Limb       *string         `json:"limb,omitempty"`
	StripFile
	Muted bool `json:"muted,omitempty"`
	Solo  bool `json:"solo,omitempty"`
}

type StripFile struct {
	Volume *int      `json:"volume,omitempty"`
	EQ     equalizer `json:"eq"`
}
type equalizer struct {
	Low  int `json:"low"`
	Mid  int `json:"mid"`
	High int `json:"high"`
}

func (s StripFile) strip() (document.Strip, error) {
	v := 100
	if s.Volume != nil {
		v = *s.Volume
	}
	if v < 0 || v > 100 {
		return document.Strip{}, fmt.Errorf("volume %d outside 0–100", v)
	}
	bands := [3]int{s.EQ.Low, s.EQ.Mid, s.EQ.High}
	for _, db := range bands {
		if db < -12 || db > 12 {
			return document.Strip{}, fmt.Errorf("EQ gain %d outside −12 to +12 dB", db)
		}
	}
	return document.Strip{Volume: v, EQ: bands}, nil
}

func stored(s document.Strip) StripFile {
	return StripFile{Volume: &s.Volume, EQ: equalizer{s.EQ[0], s.EQ[1], s.EQ[2]}}
}

func (r trackFile) track(kit instrument.Kit, folder string, version int, groups *[]group) (document.Track, error) {
	var t document.Track
	var err error
	if t.Cell, err = music.ParseCell(r.Cell); err != nil {
		return t, err
	}
	t.Grid = music.Grid(r.Step)
	if !t.Grid.Valid() {
		return t, fmt.Errorf("invalid step duration")
	}
	if r.BPM != nil {
		t.OwnBPM = *r.BPM
		if t.OwnBPM < music.MinBPM || t.OwnBPM > music.MaxBPM {
			return t, fmt.Errorf("invalid own tempo %d", t.OwnBPM)
		}
	}
	slot, file, err := r.Sound.selection(folder)
	if err != nil {
		return t, err
	}
	t.File = file
	made := len(r.Instrument) > 0 && r.Instrument[0] == '{'
	if r.Copy != nil && (version < 4 || !made) {
		return t, fmt.Errorf("only a made instrument in version 4 may have a copy label")
	}
	if made {
		m, err := groupFor(r.Instrument, r.Copy, folder, groups)
		if err != nil {
			return t, err
		}
		if slot < 0 || slot >= len(m.Sounds) {
			return t, fmt.Errorf("unknown sound %d on %s", slot, m.Name)
		}
		t.Use(m, slot)
	} else {
		var f instrument.Family
		if err := json.Unmarshal(r.Instrument, &f); err != nil {
			return t, fmt.Errorf("expected a kit name or an instrument definition")
		}
		if f == "ride_bell" && slot >= 0 && slot <= 2 {
			f = instrument.Ride
			slot += 3
		}
		if slot < 0 || slot >= len(kit[f]) {
			return t, fmt.Errorf("unknown instrument or sound %q, slot %d", f, slot)
		}
		t.Sound = kit[f][slot]
	}
	if r.Limb != nil {
		for pin := instrument.RightHand; pin <= instrument.LeftFoot; pin++ {
			if pin.Code() == *r.Limb {
				t.Pin = pin
			}
		}
		if t.Pin == 0 || !t.Sound.Allows(t.Pin) {
			return t, fmt.Errorf("invalid limb %q for %s", *r.Limb, t.Name())
		}
	}
	t.Muted, t.Solo = r.Muted, r.Solo
	t.Strip, err = r.strip()
	return t, err
}

func (f patternFile) pattern(kit instrument.Kit, folder string) (document.Pattern, error) {
	var p document.Pattern
	if f.BPM < music.MinBPM || f.BPM > music.MaxBPM {
		return p, fmt.Errorf("invalid master tempo %d", f.BPM)
	}
	p.BPM = f.BPM
	master, err := f.strip()
	if err != nil {
		return p, fmt.Errorf("master: %w", err)
	}
	p.Master = master
	if f.Tracks == nil || len(f.Tracks) > document.MaxTracks {
		return p, fmt.Errorf("expected a list of up to %d tracks", document.MaxTracks)
	}
	var groups []group
	for i, r := range f.Tracks {
		t, err := r.track(kit, folder, f.Version, &groups)
		if err != nil {
			return document.Pattern{}, fmt.Errorf("track %d: %w", i+1, err)
		}
		t.ID = document.ID(i + 1)
		p.Tracks = append(p.Tracks, t)
	}
	return p, nil
}

func Load(path string, kit instrument.Kit) (document.Pattern, error) {
	real, err := RealPath(path)
	if err != nil {
		return document.Pattern{}, err
	}
	b, err := ReadRegular(real, maxPatternBytes)
	if err != nil {
		return document.Pattern{}, err
	}
	return parsePattern(b, filepath.Dir(real), kit)
}

// CheckPattern compares musical meaning, ignoring JSON layout, historical
// defaults and in-memory row identifiers. It never trusts a broken file.
func (t Target) CheckPattern(last document.Pattern, kit instrument.Kit) error {
	if !t.Exists() {
		return nil
	}
	disk, err := Load(t.real, kit)
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrChanged, err)
	}
	folder := filepath.Dir(t.real)
	before, err := patternBytes(last, kit, folder)
	if err != nil {
		return err
	}
	current, err := patternBytes(disk, kit, folder)
	if err != nil {
		return err
	}
	if !bytes.Equal(before, current) {
		return ErrChanged
	}
	return nil
}

// Read has no base folder. Use Load for a pattern with relative WAVs.
func Read(r io.Reader, kit instrument.Kit) (document.Pattern, error) {
	var p document.Pattern
	b, err := io.ReadAll(io.LimitReader(r, maxPatternBytes+1))
	if err != nil {
		return p, err
	}
	if len(b) > maxPatternBytes {
		return p, fmt.Errorf("pattern exceeds 1 MiB")
	}
	return parsePattern(b, "", kit)
}

func parsePattern(b []byte, folder string, kit instrument.Kit) (document.Pattern, error) {
	var p document.Pattern
	if !utf8.Valid(b) || !validEscapes(b) {
		return p, fmt.Errorf("pattern must be UTF-8")
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	var probe struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return p, err
	}
	if probe.Version < 1 || probe.Version > 4 {
		return p, fmt.Errorf("unsupported pattern version %d", probe.Version)
	}
	if err := checkKeys(json.NewDecoder(bytes.NewReader(b)), "", 0); err != nil {
		return p, err
	}
	var file patternFile
	if err := decode(b, &file); err != nil {
		return p, fmt.Errorf("invalid pattern: %w", err)
	}
	return file.pattern(kit, folder)
}

// Write saves the last playable cell even while an unfinished draft is visible.
func Write(w io.Writer, p document.Pattern, kit instrument.Kit) error {
	return WritePattern(w, p, kit, "")
}
func WritePattern(w io.Writer, p document.Pattern, kit instrument.Kit, folder string) error {
	b, err := patternBytes(p, kit, folder)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, bytes.NewReader(b))
	return err
}
func patternBytes(p document.Pattern, kit instrument.Kit, folder string) ([]byte, error) {
	f := patternFile{Version: 1, BPM: p.BPM, StripFile: stored(p.Master), Tracks: make([]trackFile, len(p.Tracks))}
	for i, t := range p.Tracks {
		if t.Sound == nil || t.Pin > instrument.LeftFoot {
			return nil, fmt.Errorf("track %d: invalid sound or limb", i+1)
		}
		slot := t.Sound.Slot
		sound, err := soundChoice(slot, t.File, folder)
		if err != nil {
			return nil, fmt.Errorf("track %d: %w", i+1, err)
		}
		r := trackFile{Cell: string(t.Cell), Step: grid(t.Grid), Sound: sound,
			StripFile: stored(t.Strip), Muted: t.Muted, Solo: t.Solo}
		if t.OwnBPM != 0 {
			r.BPM = &t.OwnBPM
		}
		if sound.At != nil {
			f.Version = max(f.Version, 3)
		}
		if t.Pin != 0 {
			f.Version = max(f.Version, 3)
			code := t.Pin.Code()
			r.Limb = &code
		}
		f.Tracks[i] = r
		if err := f.setInstrument(p, i, folder); err != nil {
			return nil, fmt.Errorf("track %d: %w", i+1, err)
		}
	}
	if _, err := f.pattern(kit, folder); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(b)+1 > maxPatternBytes {
		return nil, fmt.Errorf("pattern exceeds 1 MiB")
	}
	return append(b, '\n'), nil
}
