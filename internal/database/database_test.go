package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestReopenUndoesInterruptedRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "locknote.db")
	db, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"restore-snapshots/123/notes/old.enc": "before", "notes/old.enc": "after", "notes/new.enc": "new"} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.db.Exec(`INSERT INTO restore_undo(path,snapshot) VALUES ('notes/old.enc','123'),('notes/new.enc','')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	reopened, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if data, err := os.ReadFile(filepath.Join(dir, "notes/old.enc")); err != nil || string(data) != "before" {
		t.Fatal(string(data), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes/new.enc")); !os.IsNotExist(err) {
		t.Fatal("uncommitted note survived")
	}
}

func TestReopenUndoesInterruptedWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "locknote.db")
	db, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old", "new"} {
		if err := os.WriteFile(filepath.Join(dir, "notes", name+".enc"), []byte("pending"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.db.Exec(`INSERT INTO file_undo(path,original) VALUES ('notes/old.enc', ?), ('notes/new.enc',NULL)`, []byte("original")); err != nil {
		t.Fatal(err)
	}
	db.Close()
	reopened, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if data, err := os.ReadFile(filepath.Join(dir, "notes", "old.enc")); err != nil || string(data) != "original" {
		t.Fatal(string(data), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "notes", "new.enc")); !os.IsNotExist(err) {
		t.Fatal("uncommitted file remained")
	}
}

func TestUpgradePreservesPreviousSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locknote.db")
	old, err := sql.Open(sqliteDriverName, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`CREATE TABLE legacy(value TEXT); INSERT INTO legacy VALUES('saved'); PRAGMA user_version=1`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	upgraded, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "migration-snapshots", "*.db"))
	if len(matches) != 1 {
		t.Fatalf("missing snapshot: %v", matches)
	}
	snapshot, err := sql.Open(sqliteDriverName, matches[0])
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	var value string
	if err := snapshot.QueryRow("SELECT value FROM legacy").Scan(&value); err != nil || value != "saved" {
		t.Fatal(value, err)
	}
}

func TestRejectFutureSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locknote.db")
	raw, err := sql.Open(sqliteDriverName, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("PRAGMA user_version=9999"); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	if opened, err := New(path); err == nil {
		opened.Close()
		t.Fatal("downgraded future schema")
	}
}

func TestMigrateIsIdempotentAndSetsSchemaVersion(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "locknote.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer db.Close()

	if err := db.migrate(); err != nil {
		t.Fatalf("first migration: %v", err)
	}
	if err := db.migrate(); err != nil {
		t.Fatalf("second migration: %v", err)
	}
	var version int
	if err := db.db.QueryRow(`PRAGMA user_version;`).Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != schemaVersion {
		t.Fatalf("user_version = %d, want %d", version, schemaVersion)
	}
}

func TestMasterPasswordInsertUpdateAndClosedDBErrors(t *testing.T) {
	db, err := New(filepath.Join(t.TempDir(), "locknote.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := db.InsertMasterPassword([]byte("salt"), []byte("verifier"), "hint", []byte("key")); err != nil {
		t.Fatalf("insert master password: %v", err)
	}
	if err := db.InsertMasterPassword([]byte("salt"), []byte("verifier"), "hint", []byte("key")); err == nil {
		t.Fatal("expected duplicate master password insert to fail")
	}
	if err := db.UpdateMasterPassword([]byte("salt2"), []byte("verifier2"), "hint2", []byte("key2")); err != nil {
		t.Fatalf("update master password: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	if _, err := db.HasMasterPassword(); err == nil {
		t.Fatal("expected HasMasterPassword to fail on closed database")
	}

	emptyDB, err := New(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatalf("open empty database: %v", err)
	}
	defer emptyDB.Close()
	if err := emptyDB.UpdateMasterPassword(nil, nil, "", nil); err == nil {
		t.Fatal("expected update without an existing password record to fail")
	}
}
