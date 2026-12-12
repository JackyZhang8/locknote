package core

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVaultExclusiveOpen(t *testing.T) {
	if dir := os.Getenv("LOCKNOTE_TEST_LOCK_DIR"); dir != "" {
		if _, err := New(dir); !errors.Is(err, ErrVaultBusy) {
			t.Fatalf("second process: %v", err)
		}
		return
	}
	dir := t.TempDir()
	first, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, err := New(dir); !errors.Is(err, ErrVaultBusy) {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestVaultExclusiveOpen$")
	child.Env = append(os.Environ(), "LOCKNOTE_TEST_LOCK_DIR="+dir)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	other, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	first.Close()
	reopened, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Close()
}

func TestInitializationFailureReleasesVault(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "notes")
	if err := os.WriteFile(bad, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(dir); err == nil {
		t.Fatal("invalid directory accepted")
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	vault, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	vault.Close()
}
