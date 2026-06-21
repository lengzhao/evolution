package guard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvironWithSuppress(t *testing.T) {
	env := EnvironWithSuppress([]string{"HOME=/tmp", EnvSuppressHooks + "=0"})
	found := false
	for _, e := range env {
		if e == EnvSuppressHooks+"=1" {
			found = true
		}
		if e == EnvSuppressHooks+"=0" {
			t.Fatal("expected suppress flag to be replaced")
		}
	}
	if !found {
		t.Fatal("EVOLUTION_SUPPRESS_HOOKS=1 not set")
	}
}

func TestAcquireRelease(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !IsLocked(dir) {
		t.Fatal("expected lock to be held")
	}
	release()
	if IsLocked(dir) {
		t.Fatal("expected lock to be released")
	}
}

func TestAcquireBusy(t *testing.T) {
	dir := t.TempDir()
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = Acquire(dir)
	if err != ErrBusy {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
}

func TestStaleLock(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, lockFileName)
	if err := os.WriteFile(path, []byte("999999999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	release, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
}
