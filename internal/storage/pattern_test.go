package storage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
	"github.com/EfeKiziltas/syzygo/internal/music"
)

func TestVersions(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p := document.Starter(k)
	roundTrip := func(version int) {
		t.Helper()
		var b bytes.Buffer
		if err := Write(&b, p, k); err != nil {
			t.Fatal(err)
		}
		var f patternFile
		if err := json.Unmarshal(b.Bytes(), &f); err != nil || f.Version != version {
			t.Fatal(f.Version, err)
		}
		q, err := Read(&b, k)
		if err != nil || !p.Equal(q) {
			t.Fatal(err, q)
		}
	}
	roundTrip(2)
	p.Tracks[1].Select(k[instrument.HiHat][0])
	p.Tracks[1].Grid = music.Grid{Steps: 6, Beats: 4, Tuplet: true}
	p.Tracks[1].OwnBPM = p.BPM
	p.Tracks[1].Muted = true
	p.Tracks[1].Solo = true
	p.Master.EQ = [3]int{-11, 4, 0}
	roundTrip(1)
	p.Tracks[1].Pin = instrument.RightHand
	roundTrip(3)
	p.Tracks = nil
	roundTrip(1)
}

func TestDraftAndLegacy(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	input := "\ufeff" + `{"version":1,"bpm":120,"tracks":[{"instrument":"ride_bell","cell":"x","step":"eighth"}]}`
	p, err := Read(strings.NewReader(input), k)
	if err != nil || p.Tracks[0].Sound != k[instrument.Ride][3] || p.Tracks[0].Volume != 100 {
		t.Fatal(err)
	}
	p.Tracks[0].Type("x?")
	var b bytes.Buffer
	if err = Write(&b, p, k); err != nil {
		t.Fatal(err)
	}
	if b.Bytes()[b.Len()-1] != '\n' || strings.Contains(b.String(), "?") {
		t.Fatal(b.String())
	}
	q, err := Read(&b, k)
	if err != nil || q.Tracks[0].Cell != "x" || p.Tracks[0].Notation() != "x?" {
		t.Fatal(q, err)
	}
}

func TestRejectDataLoss(t *testing.T) {
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{
		`"sound":{"file":"a.wav"}`, `"sound":{"builtin":3}`, `"volume":-1`, `"volume":null`,
		`"limb":"RH"`, `"eq":{"mid":15}`, `"own_bpm":401`, `"cell":"x"`, `"Cell":"x"`,
		`"instrument_copy":1`, `"something_new":true`,
	} {
		src := `{"version":2,"bpm":100,"tracks":[{"instrument":"kick","cell":"g","step":"quarter",` + extra + `}]}`
		if _, err := Read(strings.NewReader(src), k); err == nil {
			t.Fatal(src)
		}
	}
	if _, err := Read(strings.NewReader(`{"version":9,"future":true}`), k); err == nil || !strings.Contains(err.Error(), "version 9") {
		t.Fatal(err)
	}
	if _, err := Read(strings.NewReader(strings.Repeat("x", maxPatternBytes+1)), k); err == nil {
		t.Fatal("oversize")
	}
}

func TestReferencePattern(t *testing.T) {
	dir := os.Getenv("SYZYGO_REFERENCE_DIR")
	if dir == "" {
		t.Skip("set SYZYGO_REFERENCE_DIR for the cross-language comparison")
	}
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(filepath.Join(dir, "starter-rust.json"), k)
	if err != nil || !p.Equal(document.Starter(k)) {
		t.Fatal(err, p)
	}
}

func FuzzPattern(f *testing.F) {
	kit, err := instrument.Load()
	if err != nil {
		f.Fatal(err)
	}
	var starter bytes.Buffer
	if err := Write(&starter, document.Starter(kit), kit); err != nil {
		f.Fatal(err)
	}
	f.Add(starter.Bytes())
	f.Add([]byte(`{"version":1,"bpm":120,"tracks":[]}`))
	f.Add([]byte(`{"version":3,"bpm":400,"tracks":[{"instrument":"ride_bell","cell":"g.Xx","step":{"tuplet":{"strokes":31,"beats":2}},"own_bpm":20,"limb":"LH"}]}`))
	f.Add([]byte(`{"version":2,"version":3,"bpm":null,"tracks":[`))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Read(bytes.NewReader(data), kit)
		if err != nil {
			return
		}
		var saved bytes.Buffer
		if err := Write(&saved, p, kit); err != nil {
			t.Fatalf("accepted a pattern we cannot write: %v", err)
		}
		again, err := Read(&saved, kit)
		if err != nil || !p.Equal(again) {
			t.Fatalf("pattern changed on round trip: %v", err)
		}
	})
}
