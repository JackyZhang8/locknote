package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAutomaticBackup(t *testing.T) {
	vault := newTestCore(t)
	if _, err := vault.SetupPassword("original-pass", "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
	run := func(created bool) {
		t.Helper()
		if got, err := vault.RunAutomaticBackup(day); err != nil || got != created {
			t.Fatal(day, got, err)
		}
	}
	run(false)
	if err := vault.SetAutomaticBackup(true); err != nil {
		t.Fatal(err)
	}
	run(false)
	if _, err := vault.Notes().Create("test", "content"); err != nil {
		t.Fatal(err)
	}
	run(true)
	dir := filepath.Join(vault.dataDir, "auto-backups")
	manual := filepath.Join(dir, "manual.zip")
	if err := os.WriteFile(manual, []byte("manual"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		run(false)
		day = day.AddDate(0, 0, 1)
		run(true)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	if err != nil || len(files) != 8 {
		t.Fatal(files, err)
	}
	if data, err := os.ReadFile(manual); err != nil || string(data) != "manual" {
		t.Fatal(err)
	}
	vault.Lock()
	day = day.AddDate(0, 0, 1)
	run(false)
}
