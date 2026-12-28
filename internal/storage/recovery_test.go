package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/EfeKiziltas/syzygo/internal/document"
	"github.com/EfeKiziltas/syzygo/internal/instrument"
)

func recoveryKit(t *testing.T) instrument.Kit {
	t.Helper()
	k, err := instrument.Load()
	if err != nil {
		t.Fatal(err)
	}
	return k
}
func TestRecoveryOwner(t *testing.T) {
	dir := t.TempDir()
	k := recoveryKit(t)
	owner, offer, err := ClaimRecovery(dir, k)
	if err != nil || !owner.Available() || offer != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	second, p, err := ClaimRecovery(dir, k)
	if !errors.Is(err, ErrOtherWindow) || second.Owner() || p != nil {
		t.Fatal("second owner", err)
	}
	for _, name := range []string{"RECOVERY.json", "recovery-SESSION.JSON", "recovery.LOCK"} {
		if !Reserved(dir, filepath.Join(dir, name)) || Reserved(dir, filepath.Join(t.TempDir(), name)) {
			t.Fatal(name)
		}
	}
	model := document.Starter(k)
	model.Tracks[2].Type("x?")
	if err := owner.Keep(&model); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "renamed.json")
	if err := os.Symlink(owner.path, link); err != nil || !Reserved(dir, link) {
		t.Fatal("alias", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	fresh, offer, err := ClaimRecovery(dir, k)
	if err != nil || offer == nil || !offer.SameNotes(model) || offer.Tracks[2].Error != "" {
		t.Fatal("missing or unplayable recovery", err)
	}
	defer fresh.Close()
	other := document.Starter(k)
	other.BPM = 91
	bytes, err := patternBytes(other, k, dir)
	if err != nil {
		t.Fatal(err)
	}
	put(t, fresh.path, bytes)
	if err = fresh.Keep(nil); !errors.Is(err, ErrChanged) || string(read(t, fresh.path)) != string(bytes) {
		t.Fatal("removed unrelated work", err)
	}
	if err = fresh.Keep(&model); !errors.Is(err, ErrChanged) {
		t.Fatal("overwrote unrelated work", err)
	}
}

func TestRecoveryPreservationAndFallback(t *testing.T) {
	dir := t.TempDir()
	k := recoveryKit(t)
	primary := filepath.Join(dir, recoveryName)
	fallback := filepath.Join(dir, fallbackName)
	put(t, filepath.Join(dir, "recovery-kept.json"), []byte("older"))
	put(t, primary, []byte(`{"version":45}`))
	r, offer, err := ClaimRecovery(dir, k)
	if !r.Available() || offer != nil || err == nil || !strings.Contains(err.Error(), "kept-2") {
		t.Fatal(err)
	}
	if string(read(t, filepath.Join(dir, "recovery-kept.json"))) != "older" || string(read(t, filepath.Join(dir, "recovery-kept-2.json"))) != `{"version":45}` {
		t.Fatal("overwrote a kept file")
	}
	r.Close()
	if err := os.Mkdir(primary, 0700); err != nil {
		t.Fatal(err)
	}
	r, _, err = ClaimRecovery(dir, k)
	if err == nil || filepath.Base(r.path) != fallbackName {
		t.Fatal("no fallback", err)
	}
	p := document.Starter(k)
	p.BPM = 117
	if err := r.Keep(&p); err != nil {
		t.Fatal(err)
	}
	r.Close()
	if err := os.Remove(primary); err != nil {
		t.Fatal(err)
	}
	r, offer, err = ClaimRecovery(dir, k)
	if err != nil || offer == nil || offer.BPM != 117 || filepath.Base(r.path) != recoveryName {
		t.Fatal("lost waiting pattern", err)
	}
	if _, err := os.Stat(fallback); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed to adopt fallback")
	}
	if err = r.Keep(nil); err != nil {
		t.Fatal(err)
	}
	r.Close()
	if err := os.Mkdir(primary, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(fallback, 0700); err != nil {
		t.Fatal(err)
	}
	r, offer, err = ClaimRecovery(dir, k)
	if err == nil || offer != nil || r.Available() || !r.Owner() {
		t.Fatal("blocked locations were not protected")
	}
	defer r.Close()
	if err := r.Keep(&p); err == nil {
		t.Fatal("write to blocked location")
	}
}

func TestRecoveryCoverageOnDisk(t *testing.T) {
	dir := t.TempDir()
	k := recoveryKit(t)
	r, _, err := ClaimRecovery(dir, k)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	p := document.Starter(k)
	if r.Current(p) || !r.CanKeep(p) {
		t.Fatal("empty destination")
	}
	if err := r.Keep(&p); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(r.path, 0400); err != nil {
		t.Fatal(err)
	}
	if !r.Current(p) || !r.CanKeep(p) {
		t.Fatal("should offer current read-only copy")
	}
	newer := p
	newer.BPM++
	if r.Current(newer) || r.CanKeep(newer) {
		t.Fatal("promised stale read-only copy")
	}
	if err := os.Chmod(r.path, 0600); err != nil {
		t.Fatal(err)
	}
	if !r.CanKeep(newer) {
		t.Fatal("failed to recheck recovered access")
	}
	if err := os.WriteFile(r.path, []byte("external file"), 0600); err != nil {
		t.Fatal(err)
	}
	if r.Current(p) || r.CanKeep(p) || r.Keep(&p) == nil {
		t.Fatal("trusted stale cached contents")
	}
	b, err := os.ReadFile(r.path)
	if err != nil || string(b) != "external file" {
		t.Fatal("changed outside file", err)
	}
}
