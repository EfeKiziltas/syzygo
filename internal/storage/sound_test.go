package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

// macOS often puts TempDir under /var, an alias of /private/var.
// Relative samples are based on the resolved pattern folder. Absolute
// samples keep their original spelling, even through a directory alias.
func realTempDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestSampleLocations(t *testing.T) {
	k := recoveryKit(t)
	root := realTempDir(t)
	dir := filepath.Join(root, "real")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	via := filepath.Join(root, "via")
	if err := os.Symlink(root, via); err != nil {
		t.Fatal(err)
	}
	external := filepath.Join(via, "shared.wav")
	local := filepath.Join(dir, "drums", "Çin.wav")
	song := filepath.Join(dir, "song.json")
	alias := filepath.Join(via, "linked.json")
	p := document.Starter(k)
	p.Tracks[0].File = local
	p.Tracks[1].File = external
	p.Tracks[1].Pin = instrument.LeftFoot
	b, err := patternBytes(p, k, dir)
	if err != nil || !bytes.Contains(b, []byte(`"file": "drums/Çin.wav"`)) || !bytes.Contains(b, []byte(external)) {
		t.Fatal(string(b), err)
	}
	put(t, song, b)
	if err = os.Symlink(song, alias); err != nil {
		t.Fatal(err)
	}
	q, err := Load(alias, k)
	if err != nil || !p.Equal(q) {
		t.Fatal(err, q)
	}
	dst, err := Destination(alias, true)
	if err != nil || dst.Path() != song {
		t.Fatal(dst, err)
	}
	if err = dst.CheckPattern(p, k); err != nil {
		t.Fatal(err)
	}
	q.BPM = 118
	if err = dst.Write(func(w io.Writer) error { return WritePattern(w, q, k, filepath.Dir(dst.Path())) }); err != nil {
		t.Fatal(err)
	}
	if path, err := os.Readlink(alias); err != nil || path != song {
		t.Fatal("lost symlink", path, err)
	}
	moved := filepath.Join(root, "tour")
	if err = os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	q.Tracks[0].File = filepath.Join(moved, "drums", "Çin.wav")
	if p, err = Load(filepath.Join(moved, "song.json"), k); err != nil || !q.Equal(p) {
		t.Fatal("lost WAV when moving", err, p)
	}
	if _, err = Destination(alias, true); err == nil {
		t.Fatal("allowed dangling link")
	}
}

func TestSampleSlots(t *testing.T) {
	k := recoveryKit(t)
	dir := t.TempDir()
	for _, tc := range []struct {
		family, sound string
		slot, version int
	}{
		{"ride", `{"file":"sample.wav"}`, 0, 1},
		{"ride", `{"file_at":{"variant":2,"file":"sample.wav"}}`, 2, 3},
		{"ride_bell", `{"file":"sample.wav"}`, 3, 3},
		{"ride_bell", `{"file_at":{"variant":1,"file":"sample.wav"}}`, 4, 3},
		{"ride_bell", `{"file_at":{"variant":2,"file":"sample.wav"}}`, 5, 3},
	} {
		src := `{"version":1,"bpm":100,"tracks":[{"instrument":"` + tc.family + `","cell":"g","step":"quarter","sound":` + tc.sound + `}]}`
		p, err := parsePattern([]byte(src), dir, k)
		if err != nil || p.Tracks[0].File != filepath.Join(dir, "sample.wav") || p.Tracks[0].Sound != k[instrument.Ride][tc.slot] {
			t.Fatalf("%s %v", src, err)
		}
		b, err := patternBytes(p, k, dir)
		var f patternFile
		if err != nil || json.Unmarshal(b, &f) != nil || f.Version != tc.version {
			t.Fatal(string(b), err)
		}
		q, err := parsePattern(b, dir, k)
		if err != nil || !p.Equal(q) {
			t.Fatal(err, q)
		}
		q.Tracks[0].Switch(k[instrument.HiHat][0])
		if q.Tracks[0].File == "" {
			t.Fatal("switch lost recording")
		}
		q.Tracks[0].Select(k[instrument.HiHat][0])
		if q.Tracks[0].File != "" {
			t.Fatal("select did not restore built-in sound")
		}
	}
}

func TestInvalidSample(t *testing.T) {
	k := recoveryKit(t)
	dir := t.TempDir()
	for _, sound := range []string{`{"file":""}`, `{"file":"folder/../hat.wav"}`, `{"file":"../hat.wav"}`, `{"file":"./hat.wav"}`,
		`{"file":"/tmp/a\u0000b.wav"}`, `{"file":"a.wav","builtin":2}`, `{"file_at":{"file":"a.wav"}}`,
		`{"file_at":{"variant":3,"file":"a.wav"}}`, `{"file_at":{"variant":2}}`, `{"builtin":-1}`} {
		raw := `{"version":3,"bpm":100,"tracks":[{"instrument":"ride_bell","cell":"g","step":"quarter","sound":` + sound + `}]}`
		if _, err := parsePattern([]byte(raw), dir, k); err == nil || !strings.Contains(err.Error(), "track 1") {
			t.Error(sound, err)
		}
	}
	p := document.Starter(k)
	p.Tracks[2].File = filepath.Join(dir, "unsafe\xff.wav")
	if _, err := patternBytes(p, k, dir); err == nil {
		t.Fatal("accepted lossy path")
	}
	p.Tracks[2].File = filepath.Join(dir, strings.Repeat("x", maxPatternBytes)+".wav")
	if _, err := patternBytes(p, k, dir); err == nil {
		t.Fatal("accepted oversized pattern")
	}
	p.Tracks[2].File = filepath.Join(dir, "mine.wav")
	path := filepath.Join(dir, "test.json")
	b, err := patternBytes(p, k, dir)
	if err != nil {
		t.Fatal(err)
	}
	put(t, path, b)
	dst, err := Destination(path, true)
	if err != nil {
		t.Fatal(err)
	}
	p.Tracks[2].File = filepath.Join(dir, "other.wav")
	if !errors.Is(dst.CheckPattern(p, k), ErrChanged) {
		t.Fatal("missed outside change to recording")
	}
}
