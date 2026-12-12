package core

import (
	"errors"
	"locknote/internal/backup"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRecoverDraftAfterProcessExit(t *testing.T) {
	const password = "original-pass"
	if dir := os.Getenv("LOCKNOTE_TEST_DRAFT_DIR"); dir != "" {
		vault, err := New(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := vault.SetupPassword(password, "", "ABCDEFGHJKMNPQRS"); err != nil {
			t.Fatal(err)
		}
		note, err := vault.Notes().Create("original", "saved")
		if err != nil {
			t.Fatal(err)
		}
		if err := vault.Notes().SaveDraft(note.ID, "edited", "pending"); err != nil {
			t.Fatal(err)
		}
		os.Exit(74)
	}
	dir := t.TempDir()
	child := exec.Command(os.Args[0], "-test.run=^TestRecoverDraftAfterProcessExit$")
	child.Env = append(os.Environ(), "LOCKNOTE_TEST_DRAFT_DIR="+dir)
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 74 {
		t.Fatalf("child: %v %s", err, output)
	}
	vault, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer vault.Close()
	if ok, err := vault.Unlock(password); err != nil || !ok {
		t.Fatal(err)
	}
	ids, err := vault.Notes().DraftIDs()
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	if err := vault.Notes().RecoverDraft(ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := vault.Notes().RecoverDraft(ids[0]); err == nil {
		t.Fatal("duplicate recovery")
	}
	for _, query := range []string{"saved", "pending"} {
		if results, err := vault.Notes().Search(query); err != nil || len(results) != 1 {
			t.Fatal(query, results, err)
		}
	}
}

type interruptedIndex struct{ backup.Index }

func (interruptedIndex) RestoreBackupIndex(string, []byte) error {
	os.Exit(73)
	return nil
}

func TestRestoreInterruptedBeforeIndexCommit(t *testing.T) {
	const password = "original-pass"
	open := func(dir string) *Core {
		vault, err := New(dir)
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := vault.Unlock(password); err != nil || !ok {
			t.Fatal("unlock", err)
		}
		return vault
	}
	if dir := os.Getenv("LOCKNOTE_TEST_RESTORE_DIR"); dir != "" {
		vault := open(dir)
		vault.backupService = backup.NewIndexedService(dir, interruptedIndex{vault.Notes()}, vault.db)
		t.Fatal("expected process exit during restore", vault.RestoreBackup(filepath.Join(dir, "source.zip")))
	}
	dir := t.TempDir()
	vault, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := vault.SetupPassword(password, "", "ABCDEFGHJKMNPQRS"); err != nil {
		t.Fatal(err)
	}
	current, err := vault.Notes().Create("one", "archive")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := vault.Notes().Create("two", "deleted")
	if err != nil {
		t.Fatal(err)
	}
	meta, err := vault.db.GetNote(deleted.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, meta.CipherPath)
	archive := filepath.Join(dir, "source.zip")
	if err := vault.Backup().CreateBackup(archive); err != nil {
		t.Fatal(err)
	}
	if _, err := vault.Notes().Update(current.ID, "one", "live"); err != nil {
		t.Fatal(err)
	}
	if err := vault.Notes().Delete(deleted.ID); err != nil {
		t.Fatal(err)
	}
	vault.Close()

	child := exec.Command(os.Args[0], "-test.run=^TestRestoreInterruptedBeforeIndexCommit$")
	child.Env = append(os.Environ(), "LOCKNOTE_TEST_RESTORE_DIR="+dir, "TMPDIR="+t.TempDir())
	output, err := child.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 73 {
		t.Fatalf("child: %v %s", err, output)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("restore never wrote new file", err)
	}

	reopened := open(dir)
	defer reopened.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("uncommitted file survived", err)
	}
	if note, err := reopened.Notes().Get(current.ID); err != nil || note.Content != "live" {
		t.Fatal(note, err)
	}
	if err := reopened.RestoreBackup(archive); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{current.ID: "archive", deleted.ID: "deleted"} {
		if note, err := reopened.Notes().Get(id); err != nil || note.Content != want {
			t.Fatal(note, err)
		}
	}
}
