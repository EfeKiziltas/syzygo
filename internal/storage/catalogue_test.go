package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func TestKitWrite(t *testing.T) {
	data, err := os.ReadFile("../instrument/kit.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "kit.json")
	put(t, path, data)
	k, err := ReadKit(path)
	if err != nil {
		t.Fatal(err)
	}
	edit := func(f instrument.Family, level float64) instrument.Kit {
		d := k.Draft(f)
		d.Sounds[0].Knobs.Level = level
		next, err := k.WithSounds(f, d.Sounds)
		if err != nil {
			t.Fatal(err)
		}
		return next
	}
	kick := edit(instrument.Kick, .88)
	ride := edit(instrument.Ride, .9)
	lock, err := lockLibrary(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ChangeKit(path, instrument.Kick, k, kick); !errors.Is(err, ErrBusy) {
		t.Fatal("second writer", err)
	}
	lock.Close()
	if _, err = ChangeKit(path, instrument.Kick, k, kick); err != nil {
		t.Fatal(err)
	}
	combined, err := ChangeKit(path, instrument.Ride, k, ride)
	if err != nil || !combined.Matches(kick, instrument.Kick) || !combined.Matches(ride, instrument.Ride) {
		t.Fatal("lost unrelated change", err)
	}
	blocks := func(data []byte) map[instrument.Family]json.RawMessage {
		var lookup map[instrument.Family]json.RawMessage
		if err := json.Unmarshal(data, &lookup); err != nil {
			t.Fatal(err)
		}
		return lookup
	}
	before := blocks(data)
	now := read(t, path)
	after := blocks(now)
	for _, f := range instrument.Families {
		if bytes.Equal(before[f], after[f]) == (f == instrument.Kick || f == instrument.Ride) {
			t.Fatal("wrong section changed", f)
		}
	}
	current, err := ChangeKit(path, instrument.Kick, k, edit(instrument.Kick, .95))
	if !errors.Is(err, ErrKitChanged) || !current.Matches(combined, instrument.Kick) || !bytes.Equal(read(t, path), now) {
		t.Fatal("changed another writer's work", err)
	}
	if _, err = ChangeKit(path, instrument.Kick, k, kick); err != nil {
		t.Fatal("same edit refused", err)
	}
	for _, invalid := range [][]byte{
		[]byte("{}"),
		bytes.Replace(data, []byte(`"pitch_hz":`), []byte(`"pitch_hz":50,"pitch_hz":`), 1),
		bytes.Replace(data, []byte(`"level": 1.0`), []byte(`"level": null`), 1),
		bytes.Repeat([]byte(" "), maxPatternBytes+1),
	} {
		put(t, path, invalid)
		if _, err := ChangeKit(path, instrument.Kick, k, kick); err == nil || !bytes.Equal(read(t, path), invalid) {
			t.Fatal("invalid kit overwritten")
		}
	}
}

func TestSuppliedWrite(t *testing.T) {
	if _, err := Supplied(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "instruments.json")
	put(t, path, []byte(`{"version":1,"instruments":[]}`))
	m := shaker(t)
	list, err := ChangeSupplied(path, nil, m)
	if err != nil || len(list) != 1 || !m.Equal(list[0]) {
		t.Fatal(err)
	}
	previous := read(t, path)
	m.Sounds[0].File = "/user.wav"
	if _, err = ChangeSupplied(path, list[0], m); err == nil || !bytes.Equal(read(t, path), previous) {
		t.Fatal("personal WAV supplied")
	}
	if _, err = ChangeShelf(path, list[0], m); err != nil {
		t.Fatal("personal shelf", err)
	}
	if _, err = ReadSupplied(path); err == nil {
		t.Fatal("opened private recording")
	}
}
