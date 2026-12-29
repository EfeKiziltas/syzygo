package app

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EfeKiziltas/syzygo/internal/audio"
	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/export"
	"github.com/EfeKiziltas/syzygo/internal/storage"
	"github.com/EfeKiziltas/syzygo/internal/synth"
)

func writeRecording(t testing.TB, path string, sample byte) {
	t.Helper()
	b := []byte("RIFF\x28\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x80\xbb\x00\x00\x01\x00\x08\x00data\x04\x00\x00\x00")
	b = append(b, sample, sample, sample, sample)
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestRecordingCache(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "drüms.wav")
	now := time.Unix(1_721_000_000, 0)
	mtime := now
	place := func(value byte) {
		t.Helper()
		temp := filepath.Join(dir, "tmp")
		writeRecording(t, temp, value)
		if err := os.Chtimes(temp, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(temp, path); err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	cache := sampleCache{now: func() time.Time { return now }, read: func(path string, n int64) ([]byte, error) { count++; return storage.ReadRegular(path, n) }}
	key := sampleKey{path, audio.Rate}
	for range 10 {
		if r := cache.get(key, checkChanges); r.err == nil || count != 1 {
			t.Fatal("retried a missing file", r.err, count)
		}
	}
	place(192)
	a := cache.get(key, checkChanges)
	if a.err != nil || count != 2 || a.sound.Accent.Samples[0] != .25 {
		t.Fatal(a.err, count)
	}
	now = mtime.Add(3*time.Second - time.Nanosecond)
	if r := cache.get(key, playAgain); r.sound != a.sound || count != 3 {
		t.Fatal("recent edit was trusted or interrupted", count)
	}
	now = mtime.Add(3 * time.Second)
	for range 3 {
		if r := cache.get(key, reopen); r.sound != a.sound || count != 4 {
			t.Fatal("wrong 3s boundary", count)
		}
	}
	place(32)
	b := cache.get(key, checkChanges)
	if b.sound == a.sound || count != 5 || b.sound.Accent.Samples[0] != -.375 {
		t.Fatal("missed same-length replacement with identical time", count)
	}
	if r := cache.get(key, reselect); r.sound != b.sound || count != 6 {
		t.Fatal("explicit selection did not reuse identical recording")
	}
	if r := cache.get(sampleKey{path, 24000}, checkChanges); r.sound == b.sound || count != 7 || len(r.sound.Accent.Samples) != 2 {
		t.Fatal("wrong rate", count)
	}
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := cache.get(key, playAgain); r.err == nil || r.sound != b.sound || count != 8 {
		t.Fatal("failed refresh lost working audio", r.err, count)
	}
	if r := cache.get(key, reopen); r.err == nil || r.sound != nil || count != 9 {
		t.Fatal("reopen retained stale audio", count)
	}
}

func TestSettlingFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tmp.wav")
	writeRecording(t, path, 0)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	now := info.ModTime()
	cache := sampleCache{now: func() time.Time { return now }}
	n := 0
	cache.read = func(string, int64) ([]byte, error) { n++; return nil, os.ErrPermission }
	key := sampleKey{path, 48000}
	for _, tc := range []struct {
		offset time.Duration
		reads  int
	}{
		{0, 1}, {time.Second, 1}, {3*time.Second - time.Nanosecond, 1}, {3 * time.Second, 2}, {time.Hour, 2},
	} {
		now = info.ModTime().Add(tc.offset)
		if r := cache.get(key, checkChanges); r.err == nil || n != tc.reads {
			t.Fatal(tc.offset, n)
		}
	}
	cache.get(key, playAgain)
	if n != 3 {
		t.Fatal("play did not retry failed file")
	}
}

func TestSampleSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "maximum.wav")
	writeRecording(t, path, 128)
	var c sampleCache
	for n := int64(synth.MaxWAVBytes); n <= synth.MaxWAVBytes+1; n++ {
		if err := os.Truncate(path, n); err != nil {
			t.Fatal(err)
		}
		if r := c.get(sampleKey{path, audio.Rate}, reopen); (r.err == nil) != (n == synth.MaxWAVBytes) {
			t.Fatal(n, r.err)
		}
	}
}

func TestLiveSampleAndExport(t *testing.T) {
	s := newSession(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "pedal.wav")
	p := s.Editor.Pattern().Clone()
	p.Tracks = p.Tracks[1:3]
	for i := range p.Tracks {
		p.Tracks[i].File = path
		p.Tracks[i].Cell = "X"
	}
	p.Tracks[1].Muted = true
	s.Open(p, "")
	lib := new(Library)
	s.Attach(lib)
	s.Flush()
	if text, ok := s.SampleNotice(); !ok || !strings.Contains(text, "pedal.wav") || strings.Contains(text, "2 recordings") || s.plan.Parts[0].Sound != lib.sound(p.Tracks[0].Sound) {
		t.Fatal("missing fallback or duplicate warnings", text)
	}
	writeRecording(t, path, 192)
	s.WantPlay = true
	s.Flush()
	buf := make([]float32, 4)
	s.Player.Render(buf)
	part := s.Player.State().Plan.Parts[0]
	if part.Hat != p.Tracks[0].Sound.Hat || part.Sound.Accent.Samples[0] != .25 || buf[0] != .25 {
		t.Fatal("first hit used the wrong choice", part.Hat, buf)
	}
	if text, ok := s.SampleNotice(); !ok || text != "" {
		t.Fatal("stale warning", text)
	}
	var original, recorded bytes.Buffer
	if err := export.MIDI(&recorded, p); err != nil {
		t.Fatal(err)
	}
	plain := p.Clone()
	for i := range plain.Tracks {
		plain.Tracks[i].File = ""
	}
	if err := export.MIDI(&original, plain); err != nil || !bytes.Equal(original.Bytes(), recorded.Bytes()) {
		t.Fatal("recording changed MIDI", err)
	}
	dst := filepath.Join(dir, "mix.wav")
	p.Tracks[1].File = filepath.Join(dir, "missing.wav")
	if _, err := WriteFile(dst, p, s.Kit); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || len(data) != 44+2*(audio.Rate+7200) || int16(binary.LittleEndian.Uint16(data[44:])) != int16(math.Round(float64(buf[0]*32767))) {
		t.Fatal("file differed from live", len(data), err)
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	job := FileJob{Path: dst, Pattern: p, Kit: s.Kit, Replace: allowReplace(t, dst)}
	if _, err = job.Run(); err == nil || !strings.Contains(err.Error(), "track 1") || !strings.Contains(err.Error(), "pedal.wav") {
		t.Fatal("silent synthesis during WAV", err)
	}
	if got, err := os.ReadFile(dst); err != nil || !bytes.Equal(got, data) {
		t.Fatal("damaged target", err)
	}
	s.RefreshSamples()
	s.Flush()
	s.Player.Render(buf)
	if s.Player.State().Plan.Parts[0].Sound != part.Sound {
		t.Fatal("lost working buffer on export failure")
	}
	s.Editor.Change(func(p *document.Pattern) {
		for i := range p.Tracks {
			p.Tracks[i].File = ""
		}
	})
	s.Flush()
	if len(s.samples.cache.entries) != 0 || s.samples.message != "" {
		t.Fatal("unused file retained")
	}
}

func TestPendingSample(t *testing.T) {
	s := newSession(t)
	s.Attach(new(Library))
	path := filepath.Join(t.TempDir(), "tap.wav")
	writeRecording(t, path, 64)
	p := s.Editor.Pattern().Clone()
	p.Tracks = p.Tracks[3:]
	p.Tracks[0].File = path
	s.Open(p, "")
	ready := make(chan struct{}, 2)
	stop := make(chan struct{})
	s.OnSamples(func() { ready <- struct{}{} })
	s.samples.cache.read = func(path string, limit int64) ([]byte, error) { <-stop; return storage.ReadRegular(path, limit) }
	s.WantPlay = true
	s.Flush()
	if s.Player.State().Requested || !s.Loading() {
		t.Fatal("started before first recording was ready")
	}
	s.WantPlay = false
	s.Flush()
	close(stop)
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("worker never woke the window")
	}
	s.Flush()
	if s.Player.State().Requested || s.Loading() {
		t.Fatal("completion undid Stop")
	}
	writeRecording(t, path, 192)
	s.WantPlay = true
	s.Flush()
	if s.Player.State().Requested {
		t.Fatal("old sound was sent")
	}
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("worker never read updated file")
	}
	s.Flush()
	buf := make([]float32, 1)
	s.Player.Render(buf)
	if buf[0] != .25 {
		t.Fatal("missed replacement on first hit", buf)
	}
}
