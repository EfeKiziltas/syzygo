package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

const oldShaker = `{"name":"Shaker","colour":"sand","midi_key":70,"sounds":[{"name":"Dry","kind":"cymbal","knobs":{"level":0.6,"wash":1,"brightness":0.75,"seconds":0.12,"stick":0.1}}]}`

func rowJSON(made, extra string) string {
	return `{"instrument":` + made + `,"cell":"Xg..","step":"sixteenth"` + extra + "}"
}

func modelJSON(version int, rows ...string) []byte {
	return []byte(fmt.Sprintf(`{"version":%d,"bpm":120,"tracks":[%s]}`, version, strings.Join(rows, ",")))
}

func TestMadeVersions(t *testing.T) {
	k := recoveryKit(t)
	base := rowJSON(oldShaker, "")
	p, err := parsePattern(modelJSON(2, base, base), "", k)
	if err != nil || p.Tracks[0].Made != p.Tracks[1].Made {
		t.Fatal("old group", err)
	}
	check := func(p document.Pattern, want int) []byte {
		t.Helper()
		data, err := patternBytes(p, k, "")
		if err != nil {
			t.Fatal(err)
		}
		var f patternFile
		if err = json.Unmarshal(data, &f); err != nil || f.Version != want {
			t.Fatal("version", f.Version, want, err)
		}
		q, err := parsePattern(data, "", k)
		if err != nil || !q.Equal(p) {
			t.Fatal("round trip", err, string(data))
		}
		return data
	}
	b := check(p, 2)
	if bytes.Contains(b, []byte("body")) || bytes.Contains(b, []byte("instrument_copy")) || bytes.Contains(b, []byte(`"id"`)) {
		t.Fatal("new fields in old document", string(b))
	}
	for _, alter := range []func(*instrument.Made){
		func(m *instrument.Made) { m.Sounds[0].Knobs.Body = .01 },
		func(m *instrument.Made) { m.Sounds[0].SetStroke("hat_pedal") },
		func(m *instrument.Made) { m.Sounds[0].Follow = true },
		func(m *instrument.Made) { m.Add(m.Sounds[0]); m.Sounds[1].Note = 71 },
	} {
		q := p.Clone()
		m := p.Tracks[0].Made.Clone()
		alter(m)
		if err := m.Finish(); err != nil {
			t.Fatal(err)
		}
		q.Tracks[0].Use(m, 0)
		check(q, 3)
	}
	for i := range document.MaxTracks {
		if i < 2 {
			continue
		}
		r := p.Tracks[0]
		r.ID = document.ID(i + 1)
		p.Tracks = append(p.Tracks, r)
	}
	p.Tracks[2].Use(p.Tracks[0].Made.Independent(), 0)
	p.Tracks[3].Use(p.Tracks[2].Made, 0)
	p.Tracks[4].Use(p.Tracks[0].Made.Independent(), 0)
	p.Tracks[7].Pin = instrument.LeftFoot
	p.Tracks[8].Grid.Tuplet = true
	p.Tracks[8].Grid.Steps = 17
	p.Tracks[8].OwnBPM = 349
	p.Tracks[8].Muted, p.Tracks[9].Solo = true, true
	p.Tracks[8].EQ = [3]int{-3, 2, 12}
	p.Tracks[9].File = "/samples/hit.wav"
	b = check(p, 4)
	if bytes.Count(b, []byte(`"instrument_copy": 2`)) != 2 || bytes.Count(b, []byte(`"instrument_copy": 4`)) != 1 {
		t.Fatal("bad copy labels")
	}
}

func TestCollidingSamplePaths(t *testing.T) {
	k := recoveryKit(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "pattern.json")
	both := filepath.Join(dir, "samples", "bell.wav")
	original := strings.Replace(oldShaker, `"kind"`, `"file":"samples/bell.wav","kind"`, 1)
	other := strings.Replace(original, "samples/bell.wav", both, 1)
	one, two := rowJSON(original, ""), rowJSON(other, "")
	put(t, path, modelJSON(2, one, two, two, one))
	p, err := Load(path, k)
	if err != nil {
		t.Fatal(err)
	}
	assertLinks := func(p document.Pattern) {
		t.Helper()
		for i, first := range []int{0, 1, 1, 0} {
			r := p.Tracks[i]
			if p.FirstUse(i) != first || r.Recording() != both || !r.Made.Equal(p.Tracks[0].Made) {
				t.Fatalf("track %d links to %d (want %d)", i, p.FirstUse(i), first)
			}
		}
	}
	assertLinks(p)
	p.BPM = 151
	b, err := patternBytes(p, k, dir)
	if err != nil || !bytes.Contains(b, []byte(`"version": 4`)) || bytes.Contains(b, []byte(dir)) {
		t.Fatal("collapsed group or local path", err)
	}
	put(t, path, b)
	p, err = Load(path, k)
	if err != nil {
		t.Fatal(err)
	}
	assertLinks(p)
	dst, err := Destination(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = dst.CheckPattern(p, k); err != nil {
		t.Fatal(err)
	}
	// Changing just which rows will get the next edit is a real change.
	q := p.Clone()
	q.Tracks[1].Use(q.Tracks[0].Made, 0)
	if !errors.Is(dst.CheckPattern(q, k), ErrChanged) {
		t.Fatal("missed sharing-only change")
	}
	e := document.New(p)
	if err = e.EditInstrument(e.Target(p.Tracks[1]), func(m *instrument.Made, s *instrument.Preset) error { return s.Set("level", .25) }); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{.6, .25, .25, .6} {
		if got := e.Pattern().Tracks[i].Sound.Knobs.Level; got != want {
			t.Fatal(i, got, want)
		}
	}
	snap := filepath.Join(dir, "last-session.json")
	e.EditTrack(1, func(t *document.Track) { t.Type("...X?") })
	if err = SaveSession(snap, Snapshot{Pattern: e.Pattern()}, k); err != nil {
		t.Fatal(err)
	}
	reloaded, err := ReadSession(snap, k)
	if err != nil || !e.Pattern().Equal(reloaded.Pattern) {
		t.Fatal("session changed sharing or draft", err)
	}
}

func TestInvalidInstrument(t *testing.T) {
	k := recoveryKit(t)
	dir := t.TempDir()
	for _, replace := range [][2]string{
		{"Shaker", " "}, {"Shaker", "123456789012345"}, {"Shaker", `a\u202eb`}, {"sand", "wine"}, {"70", "82"}, {"70", "34"},
		{`"Dry"`, `"Dry","articulation":"unknown"`}, {`"Dry"`, `"Dry","file":"../out.wav"`},
		{`"Dry"`, `"Dry","midi_key":34`}, {`"Dry"`, `"Dry","new":true`}, {"cymbal", "kick"}, {"wash", "pitch_hz"},
		{"0.75", "1.1"}, {"0.75", "-1"}, {"0.12", "6.01"}, {`"Dry"`, `"Dry","file":""`},
		{`"kind"`, `"kind":"drum"},{"name":" Dry ","kind"`},
	} {
		s := strings.Replace(oldShaker, replace[0], replace[1], 1)
		if _, err := parsePattern(modelJSON(4, rowJSON(s, "")), dir, k); err == nil || !strings.Contains(err.Error(), "track 1") {
			t.Fatal(s, err)
		}
	}
	for _, data := range [][]byte{
		modelJSON(3, rowJSON(oldShaker, `,"instrument_copy":1`)), modelJSON(4, rowJSON(`"kick"`, `,"instrument_copy":2`)),
		modelJSON(4, rowJSON(oldShaker, `,"instrument_copy":-1`)), modelJSON(4, rowJSON(oldShaker, `,"instrument_copy":1.1`)),
		modelJSON(4, rowJSON(oldShaker, `,"sound":{"file":null,"builtin":0}`)), modelJSON(4, rowJSON(oldShaker, `,"sound":{"builtin":1}`)),
		modelJSON(1, rowJSON(`"kick"`, `,"sound":{"file":"a\ud800b"}`)), modelJSON(1, rowJSON(`"kick"`, `,"sound":{"file":"a\udc00b"}`)),
	} {
		if _, err := parsePattern(data, dir, k); err == nil {
			t.Fatal("accepted", string(data))
		}
	}
	// A repeated label cannot link different definitions.
	const label = `,"instrument_copy":9`
	p, err := parsePattern(modelJSON(4, rowJSON(oldShaker, label), rowJSON(strings.Replace(oldShaker, "sand", "silver", 1), label)), dir, k)
	if err != nil || p.FirstUse(1) != 1 {
		t.Fatal("label incorrectly merged", err)
	}
	if _, err = parsePattern(modelJSON(1, rowJSON(`"kick"`, `,"sound":{"file":"a\ud83e\udd41b"}`)), dir, k); err != nil {
		t.Fatal("escaped scalar", err)
	}
}

func TestReferenceFiles(t *testing.T) {
	dir := os.Getenv("SYZYGO_MADE_REFERENCE_DIR")
	if dir == "" {
		t.Skip("set SYZYGO_MADE_REFERENCE_DIR for the four cross-application files")
	}
	k := recoveryKit(t)
	for version := 1; version <= 4; version++ {
		p, err := Load(filepath.Join(dir, fmt.Sprintf("%d.go.rust.json", version)), k)
		if err != nil {
			t.Fatal(err)
		}
		again, err := patternBytes(p, k, dir)
		if err != nil || !bytes.Equal(again, read(t, filepath.Join(dir, fmt.Sprintf("%d.go.json", version)))) {
			t.Fatal(version, err)
		}
	}
}
