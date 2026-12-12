package database

import (
	"database/sql"
	"errors"
	"fmt"
	"locknote/internal/fsutil"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func commitFiles(tx *sql.Tx) error {
	if _, err := tx.Exec(`DELETE FROM file_undo`); err != nil {
		return err
	}
	return tx.Commit()
}

func (d *DB) filePath(name string) (string, error) {
	clean := filepath.Clean(name)
	kind, _, _ := strings.Cut(filepath.ToSlash(clean), "/")
	if !filepath.IsLocal(clean) || (kind != "notes" && kind != "history" && kind != "attachments") || filepath.Ext(clean) != ".enc" {
		return "", fmt.Errorf("无效的恢复路径: %s", name)
	}
	return filepath.Join(d.root, clean), nil
}

func (d *DB) RecoverFiles() error {
	if err := d.RecoverRestore(); err != nil {
		return err
	}
	rows, err := d.db.Query(`SELECT path,original FROM file_undo`)
	if err != nil {
		return err
	}
	defer rows.Close()
	pending := false
	for rows.Next() {
		pending = true
		var name string
		var original []byte
		if err := rows.Scan(&name, &original); err != nil {
			return err
		}
		path, err := d.filePath(name)
		if err != nil {
			return err
		}
		if original == nil {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		} else if err := fsutil.WriteFileAtomic(path, original, 0600); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if pending {
		_, err = d.db.Exec(`DELETE FROM file_undo`)
	}
	return err
}

func (d *DB) RecordRestore(path, snapshot string) error {
	if _, err := d.filePath(path); err != nil {
		return err
	}
	_, err := d.db.Exec(`INSERT INTO restore_undo(path,snapshot) VALUES(?,?)`, path, snapshot)
	return err
}

func (d *DB) RecoverRestore() error {
	rows, err := d.db.Query(`SELECT path,snapshot FROM restore_undo`)
	if err != nil {
		return err
	}
	defer rows.Close()
	pending := false
	for rows.Next() {
		pending = true
		var name, snapshot string
		if err := rows.Scan(&name, &snapshot); err != nil {
			return err
		}
		path, err := d.filePath(name)
		if err != nil {
			return err
		}
		if snapshot == "" {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		}
		if _, err := strconv.ParseInt(snapshot, 10, 64); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.Join(d.root, "restore-snapshots", snapshot, name))
		if err != nil {
			return err
		}
		if err := fsutil.WriteFileAtomic(path, data, 0600); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if pending {
		_, err = d.db.Exec(`DELETE FROM restore_undo`)
	}
	return err
}

func (d *DB) ChangeFiles(originals map[string][]byte, apply func() error) error {
	if err := d.RecoverFiles(); err != nil {
		return err
	}
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for path, original := range originals {
		if _, err := d.filePath(path); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO file_undo(path,original) VALUES(?,?)`, path, original); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := apply(); err != nil {
		return errors.Join(err, d.RecoverFiles())
	}
	return nil
}
